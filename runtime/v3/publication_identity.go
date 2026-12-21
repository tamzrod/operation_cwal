package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Publication and consumption identity persistence (MT08). The MT07
// publication identity — parent, local commit, trusted remote and the consumed
// action — is persisted in the existing .cwal store anchored at the repository
// root, alongside planning actions and attempt provenance: no second authority
// store. On restart the record is reconciled against actual Git facts so a
// clean local-ahead publication is distinguished from published and consumed,
// and only proven pending work is resumed. Unknown remotes and divergence are
// rejected without mutation or inferred success.

// Publication identity lifecycle statuses derived during reconciliation.
const (
	// PublicationStatusLocalAhead marks a clean local-ahead publication: the
	// recorded commit exists locally but the trusted remote does not carry it
	// yet. The only proven pending work is the push itself.
	PublicationStatusLocalAhead = "LOCAL_AHEAD"

	// PublicationStatusPublished marks a verified publication whose consumed
	// action has not been recorded yet: the successor may be resolved and
	// consumed exactly once.
	PublicationStatusPublished = "PUBLISHED"

	// PublicationStatusConsumed marks a publication whose successor action was
	// already consumed: any replay is a duplicate dispatch and is rejected
	// without mutation.
	PublicationStatusConsumed = "CONSUMED"
)

// Publication durability phases (MT20/S3-04): the record is persisted before
// the first mutation and advanced at every durability boundary, so an
// interrupted publisher leaves recoverable evidence at each one. An empty
// phase is a legacy full record: all commit identities are present and the
// record validates as published.
const (
	// PublicationPhasePending is persisted before any mutation: the parent
	// identity and manifest fingerprint are durable, no commit exists yet.
	PublicationPhasePending = "PENDING"

	// PublicationPhaseCommitted is persisted after the publication commit
	// exists locally and before the push: the only proven pending work is the
	// push itself.
	PublicationPhaseCommitted = "COMMITTED"

	// PublicationPhasePublished is persisted after the push and remote SHA
	// verification: the trusted remote carries the recorded commit.
	PublicationPhasePublished = "PUBLISHED"
)

// PublicationIdentityRecord persists the MT07 publication and consumption
// identity for one transition key (checkpoint + CURRENT task). It carries the
// state identity it was derived from (package, checkpoint, task), the parent
// commit before publication, the local publication commit, the trusted remote
// SHA verified at publication, the manifest fingerprint of the published
// successor and the consumed action recorded exactly once.
type PublicationIdentityRecord struct {
	// TransitionKey is the hydrated authoritative identity key
	// (for example "CP145/MT08-TASK").
	TransitionKey string `json:"transition_key"`

	// PackageID, CheckpointNumber and TaskID bind the record to the validated
	// state identity it was published under.
	PackageID        string `json:"package_id"`
	CheckpointNumber int    `json:"checkpoint_number"`
	TaskID           string `json:"task_id"`

	// ParentSHA is the HEAD before the publication commit; LocalCommitSHA is
	// the MT07 publication commit and RemoteSHA the trusted remote SHA verified
	// at publication time.
	ParentSHA      string `json:"parent_sha"`
	LocalCommitSHA string `json:"local_commit_sha"`
	RemoteSHA      string `json:"remote_sha"`

	// ManifestFingerprint is the deterministic fingerprint of the publication
	// manifest that gated the commit.
	ManifestFingerprint string `json:"manifest_fingerprint"`

	// Phase is the durability boundary this record has reached (MT20/S3-04):
	// PENDING before any mutation, COMMITTED after the local commit and before
	// the push, PUBLISHED after remote SHA verification. Empty is a legacy full
	// record carrying every commit identity.
	Phase string `json:"phase,omitempty"`

	// DispatchAction is the resolved successor action recorded at publication
	// time, before consumption (MT20/S3-05). Startup reconciliation consumes an
	// outstanding predecessor exactly once with this recorded action; a record
	// without one requires explicit reconciliation.
	DispatchAction string `json:"dispatch_action,omitempty"`

	// ConsumedAction is the successor action consumed exactly once; empty until
	// consumption. ConsumedAt is fixed at first consumption and reloads
	// preserve it unchanged.
	ConsumedAction string    `json:"consumed_action,omitempty"`
	ConsumedAt     time.Time `json:"consumed_at,omitempty"`

	// PublishedAt is fixed at first persistence; reloads preserve it unchanged.
	PublishedAt time.Time `json:"published_at"`
}

// publicationIdentityPath returns the durable record path anchored at the
// repository root inside the existing .cwal store. The transition key is
// sanitized: only letters, digits, dot, underscore, hyphen and single forward
// slashes are allowed, so a foreign or traversal key can never escape the
// publications directory.
func publicationIdentityPath(repoRoot, key string) (string, error) {
	if strings.TrimSpace(repoRoot) == "" {
		return "", fmt.Errorf("publication identity requires a resolved repository root")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", fmt.Errorf("publication identity requires a transition key")
	}
	if strings.Contains(key, "..") || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") || strings.Contains(key, "//") {
		return "", fmt.Errorf("invalid publication identity key %q: path traversal and empty segments rejected", key)
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		allowed := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '-' || c == '/'
		if !allowed {
			return "", fmt.Errorf("invalid publication identity key %q: unsupported character", key)
		}
	}
	fileName := strings.ReplaceAll(key, "/", "__") + ".json"
	return filepath.Join(repoRoot, ".cwal", "publications", fileName), nil
}

// validatePublicationIdentityRecord fails closed on incomplete identity: a
// missing transition key, state identity, parent, local commit or remote SHA
// is an error, never a default.
func validatePublicationIdentityRecord(record *PublicationIdentityRecord) error {
	if record == nil {
		return fmt.Errorf("publication identity record is nil")
	}
	if strings.TrimSpace(record.TransitionKey) == "" {
		return fmt.Errorf("publication identity record missing transition key")
	}
	if strings.TrimSpace(record.PackageID) == "" {
		return fmt.Errorf("publication identity record missing package identity")
	}
	if record.CheckpointNumber <= 0 {
		return fmt.Errorf("publication identity record carries no valid checkpoint; default substitution rejected")
	}
	if strings.TrimSpace(record.TaskID) == "" {
		return fmt.Errorf("publication identity record missing CURRENT task identity")
	}
	// MT20/S3-04: phase-aware commit identity validation. A pending record
	// carries only the parent; a committed record adds the local commit; a
	// published (or legacy full) record carries every identity. Each phase
	// rejects identities that belong to a later boundary, so a record can never
	// claim more durability than it reached.
	switch strings.TrimSpace(record.Phase) {
	case "", PublicationPhasePublished:
		if !validEvidenceHex(record.ParentSHA) || !validEvidenceHex(record.LocalCommitSHA) || !validEvidenceHex(record.RemoteSHA) {
			return fmt.Errorf("publication identity record carries blank or malformed commit identity (parent %q, local %q, remote %q)",
				record.ParentSHA, record.LocalCommitSHA, record.RemoteSHA)
		}
	case PublicationPhasePending:
		if !validEvidenceHex(record.ParentSHA) {
			return fmt.Errorf("pending publication identity record carries blank or malformed parent identity (parent %q)", record.ParentSHA)
		}
		if strings.TrimSpace(record.LocalCommitSHA) != "" || strings.TrimSpace(record.RemoteSHA) != "" {
			return fmt.Errorf("pending publication identity record must not carry commit identity (local %q, remote %q)",
				record.LocalCommitSHA, record.RemoteSHA)
		}
	case PublicationPhaseCommitted:
		if !validEvidenceHex(record.ParentSHA) || !validEvidenceHex(record.LocalCommitSHA) {
			return fmt.Errorf("committed publication identity record carries blank or malformed commit identity (parent %q, local %q)",
				record.ParentSHA, record.LocalCommitSHA)
		}
		if strings.TrimSpace(record.RemoteSHA) != "" {
			return fmt.Errorf("committed publication identity record must not carry remote identity (remote %q)", record.RemoteSHA)
		}
	default:
		return fmt.Errorf("unknown publication identity phase %q", record.Phase)
	}
	return nil
}

// PersistPublicationIdentity atomically writes the publication identity record
// into the existing .cwal store anchored at the repository root. The temporary
// file is renamed into place so a crash cannot leave a partially written
// record behind. Incomplete identity fails closed before any write.
func PersistPublicationIdentity(repoRoot string, record *PublicationIdentityRecord) error {
	if err := validatePublicationIdentityRecord(record); err != nil {
		return err
	}
	path, err := publicationIdentityPath(repoRoot, record.TransitionKey)
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create publication identity store %s: %w", dir, err)
	}

	content, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode publication identity record: %w", err)
	}
	content = append(content, '\n')

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, content, 0o644); err != nil {
		return fmt.Errorf("failed to write temporary publication identity record %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("failed to commit publication identity record %s: %w", path, err)
	}
	return nil
}

// publicationPhaseRank orders the durability phases for forward-edge
// enforcement (U09). An empty phase is a legacy full record carrying every
// commit identity and validates as published, so it ranks with PUBLISHED.
func publicationPhaseRank(phase string) (int, bool) {
	switch strings.TrimSpace(phase) {
	case "":
		return 2, true
	case PublicationPhasePending:
		return 0, true
	case PublicationPhaseCommitted:
		return 1, true
	case PublicationPhasePublished:
		return 2, true
	default:
		return 0, false
	}
}

// PublicationIdentityExpectation binds one permitted publication transition to
// the exact durable record it may advance (U09). ExpectedPhase is the phase
// the durable record must carry before the transition; an empty expectation
// matches a legacy full record. The immutable identity fields — package,
// checkpoint, task, parent and manifest fingerprint — must match the durable
// record exactly: a stale regression, a changed tuple or a missing record
// blocks with no mutation.
type PublicationIdentityExpectation struct {
	ExpectedPhase       string
	PackageID           string
	CheckpointNumber    int
	TaskID              string
	ParentSHA           string
	ManifestFingerprint string
}

// TransitionPublicationIdentity performs one owned read/compare/replace of a
// publication identity record (U09). Under a live invocation owner it reads
// the latest durable record from disk — never from a caller's in-memory copy —
// validates the expected prior phase and immutable identity, applies exactly
// one permitted change along a legal forward durability edge, validates the
// resulting record and durably replaces it through a unique same-directory
// temporary sibling with flush, atomic rename and directory fsync. Missing,
// malformed, stale or changed records preserve the earlier proof without
// mutation; persistence failures stop explicitly. The legacy read path
// (LoadPublicationIdentity) is preserved unchanged and no new claim path is
// introduced: consumption remains ConsumePublicationIdentity's exclusive job.
func TransitionPublicationIdentity(
	owner *InvocationOwnership,
	repoRoot, key string,
	expected PublicationIdentityExpectation,
	change func(*PublicationIdentityRecord) error,
) (*PublicationIdentityRecord, error) {
	if !owner.Held() {
		return nil, fmt.Errorf("publication transition requires a live invocation owner: ownership is nil or already released — no write without verified ownership")
	}
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("publication transition key cannot be blank")
	}
	if change == nil {
		return nil, fmt.Errorf("publication transition requires one permitted change")
	}

	// Fresh read from disk: never update from an old in-memory copy. A missing
	// record is an explicit blocker; malformed or invalid durable data fails
	// closed with no mutation.
	durable, err := LoadPublicationIdentity(repoRoot, key)
	if err != nil {
		return nil, err
	}
	if durable == nil {
		return nil, fmt.Errorf("no publication identity recorded for %s: transition requires an existing durable record", key)
	}
	if err := validatePublicationIdentityRecord(durable); err != nil {
		return nil, fmt.Errorf("durable publication identity record is invalid: %w", err)
	}
	if strings.TrimSpace(durable.TransitionKey) != strings.TrimSpace(key) {
		return nil, fmt.Errorf("publication record %s carries transition key %q: record identity mismatch preserved without mutation",
			key, durable.TransitionKey)
	}

	// Compare the expected prior phase and immutable identity against the
	// durable record. Any mismatch is a stale or divergent record: preserve it
	// without mutation.
	durablePhase := strings.TrimSpace(durable.Phase)
	expectedPhase := strings.TrimSpace(expected.ExpectedPhase)
	if durablePhase != expectedPhase {
		return nil, fmt.Errorf("publication %s phase mismatch: durable record carries %q but transition expects %q — stale or divergent record preserved without mutation",
			key, durablePhase, expectedPhase)
	}
	if durable.PackageID != expected.PackageID ||
		durable.CheckpointNumber != expected.CheckpointNumber ||
		durable.TaskID != expected.TaskID ||
		durable.ParentSHA != expected.ParentSHA ||
		durable.ManifestFingerprint != expected.ManifestFingerprint {
		return nil, fmt.Errorf("publication %s immutable identity mismatch: durable record (package %q, checkpoint %d, task %q, parent %q, manifest %q) does not match the expected tuple — changed record preserved without mutation",
			key, durable.PackageID, durable.CheckpointNumber, durable.TaskID, durable.ParentSHA, durable.ManifestFingerprint)
	}

	durableRank, ok := publicationPhaseRank(durablePhase)
	if !ok {
		return nil, fmt.Errorf("publication %s carries unknown phase %q: explicit reconciliation required", key, durable.Phase)
	}

	// Apply exactly one permitted change to the fresh durable copy.
	next := *durable
	if err := change(&next); err != nil {
		return nil, fmt.Errorf("permitted transition change rejected for %s: %w", key, err)
	}

	// The change must advance along a legal forward durability edge and must
	// not alter the immutable identity or the fixed publication time.
	newRank, ok := publicationPhaseRank(next.Phase)
	if !ok {
		return nil, fmt.Errorf("transition would leave %s with unknown phase %q: rejected without mutation", key, next.Phase)
	}
	if newRank <= durableRank {
		return nil, fmt.Errorf("publication %s transition %q -> %q is not a legal forward edge: stale regression preserved without mutation",
			key, durablePhase, strings.TrimSpace(next.Phase))
	}
	if next.PackageID != durable.PackageID ||
		next.CheckpointNumber != durable.CheckpointNumber ||
		next.TaskID != durable.TaskID ||
		next.ParentSHA != durable.ParentSHA ||
		next.ManifestFingerprint != durable.ManifestFingerprint ||
		!next.PublishedAt.Equal(durable.PublishedAt) {
		return nil, fmt.Errorf("transition would alter immutable identity or fixed publication time of %s: rejected without mutation", key)
	}
	if err := validatePublicationIdentityRecord(&next); err != nil {
		return nil, fmt.Errorf("resulting publication identity record is invalid: %w", err)
	}

	content, err := json.MarshalIndent(&next, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode publication identity record: %w", err)
	}
	content = append(content, '\n')

	path, err := publicationIdentityPath(repoRoot, key)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	handle, err := OpenCommonDirHandle(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to open publication identity store directory %s: %w", dir, err)
	}
	defer handle.Close()

	// Durable replace through the U05 primitive: unique same-directory
	// temporary sibling, flushed before commit, atomic rename plus directory
	// fsync. A failed commit preserves the last valid record.
	replacement, err := PrepareReplacement(handle, filepath.Base(path), content)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare publication identity replacement for %s: %w", path, err)
	}
	if err := replacement.Commit(); err != nil {
		replacement.Abort()
		return nil, fmt.Errorf("failed to durably replace publication identity record %s: %w", path, err)
	}
	return &next, nil
}

// LoadPublicationIdentity reloads the persisted publication identity record
// for the transition key unchanged. A missing record is (nil, nil): no
// publication has been recorded yet. Malformed records are explicit errors,
// never silently ignored.
func LoadPublicationIdentity(repoRoot, key string) (*PublicationIdentityRecord, error) {
	path, err := publicationIdentityPath(repoRoot, key)
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read publication identity record %s: %w", path, err)
	}

	var record PublicationIdentityRecord
	if err := json.Unmarshal(content, &record); err != nil {
		return nil, fmt.Errorf("malformed publication identity record %s: %w", path, err)
	}
	return &record, nil
}

// PublicationClaimOutcome distinguishes the result of one conditional owned
// consumption claim (U18): winning the claim versus observing an identical
// completed claim. Only the writer that completes the conditional transition
// receives a fresh success; a same-identity, same-action replay is an
// idempotent observation with no new dispatch and no write.
type PublicationClaimOutcome int

const (
	// PublicationClaimFresh marks the single writer that completed the
	// conditional transition: the consumed action and time are now durable.
	PublicationClaimFresh PublicationClaimOutcome = iota

	// PublicationClaimAlreadyConsumed marks an idempotent observation of a
	// record already consumed with this same action: no new dispatch, no write.
	PublicationClaimAlreadyConsumed
)

// publicationStoreLockName is the stable serialization lock file for the
// publication store (U18). It is created once inside the publications
// directory and never unlinked or replaced, so contention is detected by the
// kernel rather than by stale PID files. This lock serializes the conditional
// claim transition across concurrent callers; it is distinct from the
// invocation lock: holding invocation ownership never recursively locks the
// publication store.
const publicationStoreLockName = "cwal-publication-store.lock"

// acquirePublicationStoreLock takes the publication store's nonblocking
// exclusive serialization lock and returns its release function. A busy lock
// is an explicit BLOCKED outcome wrapping ErrLockBusy with no mutation, and
// the kernel releases it when the owning process dies. No descriptor leaks on
// any failure path.
func acquirePublicationStoreLock(repoRoot string) (func(), error) {
	dir := filepath.Join(repoRoot, ".cwal", "publications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create publication identity store %s: %w", dir, err)
	}
	handle, err := OpenCommonDirHandle(dir)
	if err != nil {
		return nil, fmt.Errorf("publication store lock: %w", err)
	}
	lock, err := AcquireCoordinationLock(handle, publicationStoreLockName)
	if err != nil {
		_ = handle.Close()
		return nil, fmt.Errorf("publication store lock: %w", err)
	}
	return func() {
		_ = lock.Release()
		_ = handle.Close()
	}, nil
}

// ConsumePublicationIdentity performs one conditional owned claim of the
// consumed successor action for a persisted publication (U18). Under a live
// invocation owner it serializes the conditional transition with the
// publication store lock, reloads the latest durable record from disk — never
// a caller's in-memory copy — and admits exactly one winner: only a proven
// published identity (phase PUBLISHED or a legacy full record) whose recorded
// dispatch action matches the claimed action may win. A pending or committed
// record is never accepted for consumption; an identical completed claim is
// returned as a distinct already-consumed observation with no new dispatch and
// no write; a conflicting action blocks without mutation. The winning claim
// durably replaces the record through a unique same-directory temporary
// sibling with flush, atomic rename and directory fsync, so concurrent
// consumers never share a temporary filename and prior bytes stay stable
// across every rejection. U19: when the durable record carries no dispatch
// action yet, the winning claim binds it atomically with consumption in that
// same replacement — the claim is the only writer of the dispatch action on
// the production path, so normal, resume and startup all route through this
// one shared claim.
func ConsumePublicationIdentity(owner *InvocationOwnership, repoRoot, key, action string) (*PublicationIdentityRecord, PublicationClaimOutcome, error) {
	if !owner.Held() {
		return nil, PublicationClaimFresh, fmt.Errorf("publication claim requires a live invocation owner: ownership is nil or already released — no claim without verified ownership")
	}
	action = strings.TrimSpace(action)
	if action == "" {
		return nil, PublicationClaimFresh, fmt.Errorf("consumed action cannot be blank: an empty action is not a successor")
	}

	release, err := acquirePublicationStoreLock(repoRoot)
	if err != nil {
		return nil, PublicationClaimFresh, err
	}
	defer release()

	durable, err := LoadPublicationIdentity(repoRoot, key)
	if err != nil {
		return nil, PublicationClaimFresh, err
	}
	if durable == nil {
		return nil, PublicationClaimFresh, fmt.Errorf("no publication identity recorded for %s: consumption requires a verified publication", key)
	}
	if err := validatePublicationIdentityRecord(durable); err != nil {
		return nil, PublicationClaimFresh, err
	}

	// Only a proven published identity may win: PUBLISHED or a legacy full
	// record (empty phase ranks as published and is preserved without
	// migration). A pending or committed record is never accepted for
	// consumption; an unknown phase requires explicit reconciliation.
	switch strings.TrimSpace(durable.Phase) {
	case "", PublicationPhasePublished:
	case PublicationPhasePending:
		return nil, PublicationClaimFresh, fmt.Errorf("publication %s is pending: pending/unverified consumption rejected without mutation — resume never commits and consumption requires a verified publication", key)
	case PublicationPhaseCommitted:
		return nil, PublicationClaimFresh, fmt.Errorf("publication %s is committed but not proven published: consumption rejected without mutation — the remote proof must be recorded first", key)
	default:
		return nil, PublicationClaimFresh, fmt.Errorf("publication %s carries unknown phase %q: explicit reconciliation required", key, durable.Phase)
	}

	// An identical completed claim is an idempotent observation: no new
	// dispatch, no write. A conflicting action blocks without mutation.
	if consumed := strings.TrimSpace(durable.ConsumedAction); consumed != "" {
		if consumed == action {
			return durable, PublicationClaimAlreadyConsumed, nil
		}
		return nil, PublicationClaimFresh, fmt.Errorf("publication %s already consumed (action %q); conflicting claim %q rejected without mutation",
			key, consumed, action)
	}

	// The claimed action must match the recorded dispatch action when one was
	// bound at publication time; a legacy record without one admits its first
	// non-blank action exactly once.
	if recorded := strings.TrimSpace(durable.DispatchAction); recorded != "" && recorded != action {
		return nil, PublicationClaimFresh, fmt.Errorf("publication %s claim action %q does not match recorded dispatch action %q: rejected without mutation",
			key, action, recorded)
	}

	next := *durable
	// U19: when the durable record carries no dispatch action yet, the winning
	// claim binds it atomically with consumption under the store lock. A record
	// that already carries one was matched above and is never rewritten. The
	// action and the consumption therefore land in one durable replacement:
	// there is no separate post-publication write window for a stale copy to
	// race, and an interruption before the claim reconciles from the published
	// state instead of a half-bound record.
	if strings.TrimSpace(next.DispatchAction) == "" {
		next.DispatchAction = action
	}
	next.ConsumedAction = action
	next.ConsumedAt = time.Now().UTC()
	if err := validatePublicationIdentityRecord(&next); err != nil {
		return nil, PublicationClaimFresh, fmt.Errorf("resulting publication identity record is invalid: %w", err)
	}

	content, err := json.MarshalIndent(&next, "", "  ")
	if err != nil {
		return nil, PublicationClaimFresh, fmt.Errorf("failed to encode publication identity record: %w", err)
	}
	content = append(content, '\n')

	path, err := publicationIdentityPath(repoRoot, key)
	if err != nil {
		return nil, PublicationClaimFresh, err
	}
	handle, err := OpenCommonDirHandle(filepath.Dir(path))
	if err != nil {
		return nil, PublicationClaimFresh, fmt.Errorf("failed to open publication identity store directory: %w", err)
	}
	defer handle.Close()

	// Durable replace through the U05 primitive: unique same-directory
	// temporary sibling, flushed before commit, atomic rename plus directory
	// fsync. A failed commit preserves the last valid record.
	replacement, err := PrepareReplacement(handle, filepath.Base(path), content)
	if err != nil {
		return nil, PublicationClaimFresh, fmt.Errorf("failed to prepare publication identity replacement for %s: %w", path, err)
	}
	if err := replacement.Commit(); err != nil {
		replacement.Abort()
		return nil, PublicationClaimFresh, fmt.Errorf("failed to durably replace publication identity record %s: %w", path, err)
	}
	return &next, PublicationClaimFresh, nil
}

// PublicationReconciliation is the restart reconciliation outcome (MT08): the
// derived lifecycle status plus the actual local HEAD and trusted remote SHA
// observed during reconciliation.
type PublicationReconciliation struct {
	// Status is one of PublicationStatusLocalAhead, PublicationStatusPublished
	// or PublicationStatusConsumed.
	Status string `json:"status"`

	// LocalHEAD is the current local HEAD observed during reconciliation.
	LocalHEAD string `json:"local_head"`

	// RemoteSHA is the trusted remote SHA observed during reconciliation.
	RemoteSHA string `json:"remote_sha"`
}

// Fingerprint returns a deterministic fingerprint of the manifest identity:
// checkpoint, task and the sorted path/fingerprint pairs. Two manifests with
// the same fingerprint gate identical successor content.
func (m *PublicationManifest) Fingerprint() string {
	if m == nil {
		return ""
	}
	parts := []string{
		fmt.Sprintf("cp=%d", m.CheckpointNumber),
		"task=" + m.TaskID,
	}
	paths := append([]string(nil), m.Paths...)
	sort.Strings(paths)
	for _, p := range paths {
		parts = append(parts, fmt.Sprintf("%s=%s", p, m.Fingerprints[p]))
	}
	hash := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(hash[:])
}

// runGitAncestorCheck runs the ancestor check and classifies a non-zero exit
// as a factual "not an ancestor" versus an operational failure.
func (ac *AtomicCheckpoint) runGitAncestorCheck(ancestorSHA, descendantSHA string) (bool, error) {
	cmd := ac.gitCommand("git", "merge-base", "--is-ancestor", ancestorSHA, descendantSHA)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil
	}
	return false, fmt.Errorf("failed to compare %s and %s: %w", ancestorSHA, descendantSHA, err)
}

// ReconcilePublicationIdentity reconciles a persisted publication identity
// against actual Git facts on restart (MT08): the recorded commit must exist
// with its parent as ancestor, and the trusted remote is compared against it.
// A clean local-ahead publication (remote strictly behind the recorded commit)
// is distinguished from published and consumed. An unknown remote or a
// divergence is rejected explicitly without mutation: no inferred success.
func (ac *AtomicCheckpoint) ReconcilePublicationIdentity(record *PublicationIdentityRecord) (*PublicationReconciliation, error) {
	if err := validatePublicationIdentityRecord(record); err != nil {
		return nil, err
	}

	// MT20/S3-04: a pending record was interrupted before any commit. Resume
	// never commits: the only safe outcome is an explicit reconciliation
	// requirement, never an inferred publication.
	if strings.TrimSpace(record.Phase) == PublicationPhasePending || strings.TrimSpace(record.LocalCommitSHA) == "" {
		return nil, fmt.Errorf("interrupted publication %s before commit: resume never commits; explicit reconciliation required", record.TransitionKey)
	}

	// Local integrity first: the recorded publication commit must exist and
	// carry its recorded parent as ancestor.
	verify := ac.gitCommand("git", "cat-file", "-e", record.LocalCommitSHA+"^{commit}")
	if err := verify.Run(); err != nil {
		return nil, fmt.Errorf("recorded publication commit %s not found in repository history: %w", record.LocalCommitSHA, err)
	}
	parentIsAncestor, err := ac.runGitAncestorCheck(record.ParentSHA, record.LocalCommitSHA)
	if err != nil {
		return nil, err
	}
	if !parentIsAncestor {
		return nil, fmt.Errorf("publication identity does not match repository history: parent %s is not an ancestor of recorded commit %s",
			record.ParentSHA, record.LocalCommitSHA)
	}

	localHEAD, err := ac.getCurrentGitSHA()
	if err != nil {
		return nil, err
	}

	// Trusted remote: a missing or unreachable remote branch is an unknown
	// remote and never dispatches.
	remoteSHA, err := ac.getRemoteGitSHA()
	if err != nil {
		return nil, fmt.Errorf("unknown trusted remote for publication %s: %w", record.TransitionKey, err)
	}

	headContainsLocal, err := ac.runGitAncestorCheck(record.LocalCommitSHA, localHEAD)
	if err != nil {
		return nil, err
	}
	if !headContainsLocal {
		return nil, fmt.Errorf("recorded publication commit %s is unreachable from local HEAD %s and not published: divergence requires reconciliation without mutation",
			record.LocalCommitSHA, localHEAD)
	}

	remoteHasLocal, err := ac.runGitAncestorCheck(record.LocalCommitSHA, remoteSHA)
	if err != nil {
		return nil, err
	}

	rec := &PublicationReconciliation{
		LocalHEAD: localHEAD,
		RemoteSHA: remoteSHA,
	}

	switch {
	case remoteHasLocal:
		// The trusted remote carries the recorded publication commit.
		if strings.TrimSpace(record.ConsumedAction) != "" {
			rec.Status = PublicationStatusConsumed
		} else {
			rec.Status = PublicationStatusPublished
		}
	default:
		// Remote strictly behind the recorded commit is a clean local-ahead;
		// anything else is divergence and blocks without mutation.
		remoteBehindLocal, err := ac.runGitAncestorCheck(remoteSHA, record.LocalCommitSHA)
		if err != nil {
			return nil, err
		}
		if !remoteBehindLocal {
			return nil, fmt.Errorf("trusted remote %s and local publication %s diverged: reconciliation required without mutation",
				remoteSHA, record.LocalCommitSHA)
		}
		rec.Status = PublicationStatusLocalAhead
	}

	return rec, nil
}

// ResumePendingPublication resumes only proven pending work for a reconciled
// publication (MT08). A clean local-ahead publication resumes with the pinned
// push of the recorded commit and remote SHA verification; a published or
// consumed publication has nothing left to publish. Unknown remotes and
// divergence are rejected by reconciliation before any mutation, and a resume
// never commits: the local HEAD must still be exactly the recorded publication
// commit. U17: the remote proof is the single unified routine shared with
// startup reconciliation (remote equality skips the push; unknown or divergent
// proof blocks); the durable record is reloaded under ownership and advanced
// to PUBLISHED with the verified remote SHA before any consumption, so a
// consumed legacy record is preserved unchanged and a stale caller copy can
// never rewrite a newer transition.
func (ac *AtomicCheckpoint) ResumePendingPublication(owner *InvocationOwnership, record *PublicationIdentityRecord) (*PublicationReconciliation, error) {
	rec, err := ac.ReconcilePublicationIdentity(record)
	if err != nil {
		return nil, err
	}

	if rec.Status == PublicationStatusConsumed {
		// Consumed legacy evidence is preserved: no mutation, no replay.
		return rec, nil
	}

	// U17: one unified remote proof for both recovery paths, built from this
	// path's own primitives so the existing Git fault points are preserved.
	gw := remoteProofGateway{
		queryRemote: ac.getRemoteGitSHA,
		pushPinned:  ac.pushPinnedCommit,
		isAncestor:  ac.runGitAncestorCheck,
	}
	verifiedSHA, _, err := completeRemotePublicationProof(gw, record, rec.LocalHEAD)
	if err != nil {
		return nil, err
	}
	rec.RemoteSHA = verifiedSHA

	// U17: record the PUBLISHED boundary durably under ownership before any
	// consumption can observe this publication.
	if err := persistPublishedBoundary(owner, ac.repoRoot, record, verifiedSHA); err != nil {
		return nil, err
	}

	if strings.TrimSpace(record.ConsumedAction) != "" {
		rec.Status = PublicationStatusConsumed
	} else {
		rec.Status = PublicationStatusPublished
	}
	return rec, nil
}

// ---------------------------------------------------------------------------
// U17: one unified remote proof for both recovery paths. Startup predecessor
// reconciliation and ResumePendingPublication share the same algorithm, so
// remote equality skips the push, only a clean local-ahead with HEAD exactly
// at the recorded commit resumes with the pinned push itself, and unknown or
// divergent proof blocks without mutation or inferred success.
// ---------------------------------------------------------------------------

// remoteProofGateway supplies the Git facts and the pinned-push primitive to
// the unified remote proof. Each recovery path constructs it from its own
// primitives so existing fault-injection wrappers are preserved.
type remoteProofGateway struct {
	queryRemote func() (string, error)
	pushPinned  func(pinnedSHA string) error
	isAncestor  func(ancestor, descendant string) (bool, error)
}

// completeRemotePublicationProof is the single remote proof shared by startup
// reconciliation and ResumePendingPublication. It returns the verified remote
// SHA and whether a push happened. Remote equality — or a trusted remote that
// already carries the recorded commit — skips the push; a clean local-ahead
// with HEAD exactly at the recorded commit resumes with the pinned push of the
// recorded object and re-queries until the exact ref matches; anything else —
// unknown remote, divergence or a moved HEAD — blocks without mutation.
func completeRemotePublicationProof(gw remoteProofGateway, record *PublicationIdentityRecord, headSHA string) (verifiedSHA string, pushed bool, err error) {
	remoteSHA, err := gw.queryRemote()
	if err != nil {
		return "", false, fmt.Errorf("unknown trusted remote for publication %s: %w", record.TransitionKey, err)
	}

	// Remote equality skips the push.
	if remoteSHA == record.LocalCommitSHA {
		return remoteSHA, false, nil
	}

	remoteHasLocal, err := gw.isAncestor(record.LocalCommitSHA, remoteSHA)
	if err != nil {
		return "", false, err
	}
	if remoteHasLocal {
		// The trusted remote already carries the recorded commit: proof
		// without any push.
		return remoteSHA, false, nil
	}

	remoteBehindLocal, err := gw.isAncestor(remoteSHA, record.LocalCommitSHA)
	if err != nil {
		return "", false, err
	}
	if !remoteBehindLocal {
		return "", false, fmt.Errorf("trusted remote %s and local publication %s diverged (HEAD %s): reconciliation required without mutation",
			remoteSHA, record.LocalCommitSHA, headSHA)
	}

	// Only a clean local-ahead with HEAD exactly at the recorded commit has
	// proven pending work: the pinned push itself. A moved HEAD blocks.
	if headSHA != record.LocalCommitSHA {
		return "", false, fmt.Errorf("local HEAD %s differs from recorded publication commit %s: resume requires reconciliation without mutation",
			headSHA, record.LocalCommitSHA)
	}

	if err := gw.pushPinned(record.LocalCommitSHA); err != nil {
		return "", false, fmt.Errorf("failed to push pinned publication commit %s: %w", record.LocalCommitSHA, err)
	}
	verifiedSHA, err = gw.queryRemote()
	if err != nil {
		return "", false, fmt.Errorf("resumed publication failed remote SHA verification: %w", err)
	}
	if verifiedSHA != record.LocalCommitSHA {
		return "", false, fmt.Errorf("resumed publication remote SHA %s does not match recorded commit %s", verifiedSHA, record.LocalCommitSHA)
	}
	return verifiedSHA, true, nil
}

// persistPublishedBoundary records the PUBLISHED boundary durably under
// ownership before any consumption can observe this publication (U17). It
// reloads the latest durable record from disk — never a caller's in-memory
// copy — and advances a COMMITTED record along the single forward edge to
// PUBLISHED with the verified remote SHA through the owned transition. A
// record already at PUBLISHED is an idempotent no-op; a legacy full record is
// preserved unchanged (no silent migration); a missing record or a changed
// immutable identity blocks without mutation, so a stale caller copy can never
// rewrite a newer transition and consumed evidence is never touched.
func persistPublishedBoundary(owner *InvocationOwnership, repoRoot string, record *PublicationIdentityRecord, verifiedSHA string) error {
	durable, err := LoadPublicationIdentity(repoRoot, record.TransitionKey)
	if err != nil {
		return err
	}
	if durable == nil {
		return fmt.Errorf("no durable publication identity recorded for %s: the published boundary requires a persisted record", record.TransitionKey)
	}
	if err := validatePublicationIdentityRecord(durable); err != nil {
		return fmt.Errorf("durable publication identity record is invalid: %w", err)
	}
	if durable.PackageID != record.PackageID ||
		durable.CheckpointNumber != record.CheckpointNumber ||
		durable.TaskID != record.TaskID ||
		durable.ParentSHA != record.ParentSHA ||
		durable.LocalCommitSHA != record.LocalCommitSHA ||
		durable.ManifestFingerprint != record.ManifestFingerprint {
		return fmt.Errorf("publication %s immutable identity mismatch: durable record does not match the reconciled record — changed record preserved without mutation", record.TransitionKey)
	}

	switch strings.TrimSpace(durable.Phase) {
	case PublicationPhaseCommitted:
		_, err := TransitionPublicationIdentity(owner, repoRoot, record.TransitionKey,
			PublicationIdentityExpectation{
				ExpectedPhase:       PublicationPhaseCommitted,
				PackageID:           durable.PackageID,
				CheckpointNumber:    durable.CheckpointNumber,
				TaskID:              durable.TaskID,
				ParentSHA:           durable.ParentSHA,
				ManifestFingerprint: durable.ManifestFingerprint,
			},
			func(next *PublicationIdentityRecord) error {
				next.Phase = PublicationPhasePublished
				next.RemoteSHA = verifiedSHA
				return nil
			})
		if err != nil {
			return fmt.Errorf("failed to record published boundary for %s: %w", record.TransitionKey, err)
		}
		return nil
	case PublicationPhasePublished, "":
		// Already at the published boundary (or a legacy full record): the
		// proof stands on the verified remote facts and the durable evidence
		// is preserved unchanged.
		return nil
	default:
		return fmt.Errorf("publication %s carries unknown phase %q: explicit reconciliation required", record.TransitionKey, durable.Phase)
	}
}

// ---------------------------------------------------------------------------
// MT20/S3-05: startup predecessor reconciliation. Before any successor is
// authorized (READY/dispatch), outstanding unconsumed publication records are
// reconciled against actual Git facts: a clean local-ahead publication resumes
// its proven pending push, a published publication consumes its recorded
// dispatch action exactly once, and an interrupted pre-commit publication or
// an uncertain remote blocks with an explicit diagnostic. Consumed records are
// idempotent no-ops; with no outstanding records this is a directory scan
// without any Git operation.
// ---------------------------------------------------------------------------

// ReconcileOutstandingPublications reconciles every persisted publication
// record whose successor action has not been consumed yet. The upstream is the
// trusted tracking ref (for example "origin/v3-preparation") used for remote
// facts and the resumed push. Any outstanding record that cannot be reconciled
// without mutation or inference blocks the whole reconciliation: no successor
// is authorized under uncertainty. U17: the owner carries the live invocation
// ownership under which the published boundary is reloaded and recorded before
// consumption; consumed records are preserved unchanged.
func ReconcileOutstandingPublications(owner *InvocationOwnership, repoRoot, upstream string) ([]*PublicationReconciliation, error) {
	records, err := loadAllPublicationIdentities(repoRoot)
	if err != nil {
		return nil, err
	}
	var reconciliations []*PublicationReconciliation
	for _, record := range records {
		if strings.TrimSpace(record.ConsumedAction) != "" {
			// Consumed: repeated restarts are idempotent no-ops and the
			// consumed legacy evidence is preserved unchanged.
			continue
		}
		rec, err := reconcileOutstandingPublication(owner, repoRoot, upstream, record)
		if err != nil {
			return nil, err
		}
		reconciliations = append(reconciliations, rec)
	}
	return reconciliations, nil
}

// reconcileOutstandingPublication reconciles one unconsumed record against
// actual Git facts and completes only proven pending work.
func reconcileOutstandingPublication(owner *InvocationOwnership, repoRoot, upstream string, record *PublicationIdentityRecord) (*PublicationReconciliation, error) {
	if err := validatePublicationIdentityRecord(record); err != nil {
		return nil, err
	}

	headSHA, err := publicationGitOutput(repoRoot, "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("failed to resolve local HEAD during predecessor reconciliation: %w", err)
	}

	// MT20/S3-04: a pending record was interrupted before any commit. Resume
	// never commits; the interruption is reported explicitly with its durable
	// evidence instead of being silently ignored or re-published.
	if strings.TrimSpace(record.Phase) == PublicationPhasePending || strings.TrimSpace(record.LocalCommitSHA) == "" {
		if headSHA == record.ParentSHA {
			return nil, fmt.Errorf("interrupted publication %s before commit (parent %s, manifest fingerprint %s): staged and working changes preserved; resume never commits — explicit reconciliation required",
				record.TransitionKey, record.ParentSHA, record.ManifestFingerprint)
		}
		return nil, fmt.Errorf("interrupted publication %s record does not match repository history: HEAD %s, recorded parent %s — explicit reconciliation required",
			record.TransitionKey, headSHA, record.ParentSHA)
	}

	// Local integrity: the recorded publication commit must exist and carry its
	// recorded parent as ancestor.
	if err := publicationGitRun(repoRoot, "cat-file", "-e", record.LocalCommitSHA+"^{commit}"); err != nil {
		return nil, fmt.Errorf("recorded publication commit %s not found in repository history: %w", record.LocalCommitSHA, err)
	}
	isAncestor, err := publicationGitIsAncestor(repoRoot, record.ParentSHA, record.LocalCommitSHA)
	if err != nil {
		return nil, err
	}
	if !isAncestor {
		return nil, fmt.Errorf("publication identity does not match repository history: parent %s is not an ancestor of recorded commit %s",
			record.ParentSHA, record.LocalCommitSHA)
	}
	headContainsLocal, err := publicationGitIsAncestor(repoRoot, record.LocalCommitSHA, headSHA)
	if err != nil {
		return nil, err
	}
	if !headContainsLocal {
		return nil, fmt.Errorf("recorded publication commit %s is unreachable from local HEAD %s: divergence requires reconciliation without mutation",
			record.LocalCommitSHA, headSHA)
	}

	// U17: one unified remote proof shared with ResumePendingPublication,
	// built from this path's own primitives. Remote equality skips the push;
	// only a clean local-ahead with HEAD exactly at the recorded commit
	// resumes with the pinned push of the recorded object itself; unknown or
	// divergent proof blocks without mutation or inferred success.
	gw := remoteProofGateway{
		queryRemote: func() (string, error) { return publicationRemoteSHA(repoRoot, upstream) },
		pushPinned: func(pinnedSHA string) error {
			if !validEvidenceHex(pinnedSHA) {
				return fmt.Errorf("pinned publication commit %q is blank or malformed", pinnedSHA)
			}
			return publicationGitRun(repoRoot, "push", upstreamRemote(upstream), pinnedSHA+":refs/heads/"+upstreamBranch(upstream))
		},
		isAncestor: func(ancestor, descendant string) (bool, error) {
			return publicationGitIsAncestor(repoRoot, ancestor, descendant)
		},
	}
	verifiedSHA, _, err := completeRemotePublicationProof(gw, record, headSHA)
	if err != nil {
		return nil, err
	}

	rec := &PublicationReconciliation{LocalHEAD: headSHA, RemoteSHA: verifiedSHA}

	// U17: record the PUBLISHED boundary durably under ownership before the
	// existing consumption, so a durable published proof precedes any claim.
	if err := persistPublishedBoundary(owner, repoRoot, record, verifiedSHA); err != nil {
		return nil, err
	}

	// The trusted remote carries the recorded publication commit: consume the
	// recorded dispatch action exactly once under the same owner.
	if err := consumeOutstandingPublication(owner, repoRoot, record); err != nil {
		return nil, err
	}
	rec.Status = PublicationStatusConsumed

	return rec, nil
}

// consumeOutstandingPublication consumes the recorded dispatch action of an
// outstanding predecessor exactly once under the same invocation owner (U18).
// An identical completed claim is observed as reconciled without emitting
// another dispatch. When no action was recorded (an interruption in the
// publication window), it is derived only from the published state's advanced
// CURRENT task; anything else requires explicit reconciliation instead of an
// inferred dispatch. U19: the outcome is authoritative — a fresh success and
// an already-consumed recovery observation both reconcile without error, and
// any other failure blocks explicitly. The reload-on-error fallback is gone:
// an identical completed claim returns no error with the distinct
// already-consumed outcome, so a matching prior claim is treated as a recovery
// observation only and never re-dispatches or rewrites the record.
func consumeOutstandingPublication(owner *InvocationOwnership, repoRoot string, record *PublicationIdentityRecord) error {
	action := strings.TrimSpace(record.DispatchAction)
	if action == "" {
		derived, err := deriveDispatchActionFromPublishedState(repoRoot, record)
		if err != nil {
			return fmt.Errorf("unconsumed predecessor %s lacks a recorded dispatch action: %w", record.TransitionKey, err)
		}
		action = derived
	}
	_, outcome, err := ConsumePublicationIdentity(owner, repoRoot, record.TransitionKey, action)
	if err != nil {
		return err
	}
	if outcome == PublicationClaimAlreadyConsumed {
		// Recovery observation only: a prior or concurrent identical claim
		// already completed this transition. No new dispatch is emitted and the
		// durable record is preserved unchanged.
		return nil
	}
	return nil
}

// deriveDispatchActionFromPublishedState derives the dispatch action of an
// interrupted predecessor from the published state itself: the state carried
// by the recorded publication commit must name a CURRENT task that advanced
// past the record's own task. Only that single proven fact yields an action;
// anything else requires explicit reconciliation instead of an inferred
// dispatch.
func deriveDispatchActionFromPublishedState(repoRoot string, record *PublicationIdentityRecord) (string, error) {
	if strings.TrimSpace(record.LocalCommitSHA) == "" {
		return "", fmt.Errorf("recorded publication commit is empty: explicit reconciliation required")
	}
	content, err := publicationGitOutput(repoRoot, "show", record.LocalCommitSHA+":workflow/v3/state.md")
	if err != nil {
		return "", fmt.Errorf("published state at %s unreadable: explicit reconciliation required", record.LocalCommitSHA)
	}
	currentTask := extractCurrentTaskFromState(content)
	if currentTask == "" || currentTask == strings.TrimSpace(record.TaskID) {
		return "", fmt.Errorf("published state does not name an advanced CURRENT task: explicit reconciliation required")
	}
	return "next-task:" + currentTask, nil
}

// loadAllPublicationIdentities reads every durable publication record in the
// existing .cwal store. A missing store is (nil, nil); a malformed or
// incoherent record is an explicit error, never silently ignored.
func loadAllPublicationIdentities(repoRoot string) ([]*PublicationIdentityRecord, error) {
	dir := filepath.Join(repoRoot, ".cwal", "publications")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read publication identity store %s: %w", dir, err)
	}
	var records []*PublicationIdentityRecord
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("failed to read publication identity record %s: %w", entry.Name(), err)
		}
		var record PublicationIdentityRecord
		if err := json.Unmarshal(content, &record); err != nil {
			return nil, fmt.Errorf("malformed publication identity record %s: %w", entry.Name(), err)
		}
		if err := validatePublicationIdentityRecord(&record); err != nil {
			return nil, fmt.Errorf("incoherent publication identity record %s: %w", entry.Name(), err)
		}
		records = append(records, &record)
	}
	return records, nil
}

// publicationGitOutput runs a Git command at the repository root and returns
// its trimmed output.
func publicationGitOutput(repoRoot string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repoRoot
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// publicationGitRun runs a Git command at the repository root.
func publicationGitRun(repoRoot string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = repoRoot
	return cmd.Run()
}

// publicationGitIsAncestor reports whether ancestorSHA is an ancestor of
// descendantSHA, classifying a non-zero exit as a factual "not an ancestor".
func publicationGitIsAncestor(repoRoot, ancestorSHA, descendantSHA string) (bool, error) {
	err := publicationGitRun(repoRoot, "merge-base", "--is-ancestor", ancestorSHA, descendantSHA)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil
	}
	return false, fmt.Errorf("failed to compare %s and %s: %w", ancestorSHA, descendantSHA, err)
}

// publicationRemoteSHA returns the exact trusted remote branch SHA for the
// upstream tracking ref (U17: unified with the pinned-push proof). ls-remote
// output is parsed strictly: exactly one refs/heads/<branch> line with a
// well-formed SHA is required. A missing, ambiguous or malformed ref is an
// error, never a positional guess over unrelated matching refs. An unreachable
// remote is an error, never an empty success.
func publicationRemoteSHA(repoRoot, upstream string) (string, error) {
	output, err := publicationGitOutput(repoRoot, "ls-remote", upstreamRemote(upstream), "refs/heads/"+upstreamBranch(upstream))
	if err != nil {
		return "", err
	}
	trustedRef := "refs/heads/" + upstreamBranch(upstream)
	var found string
	matches := 0
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != trustedRef {
			continue
		}
		matches++
		found = fields[0]
	}
	switch matches {
	case 0:
		return "", fmt.Errorf("no remote SHA found for %s", upstream)
	case 1:
		if !validEvidenceHex(found) {
			return "", fmt.Errorf("invalid remote SHA format for %s: %q", upstream, found)
		}
		return found, nil
	default:
		return "", fmt.Errorf("ambiguous remote refs for %s: %d matches", upstream, matches)
	}
}

// upstreamRemote splits a tracking ref into its remote name.
func upstreamRemote(upstream string) string {
	if i := strings.Index(upstream, "/"); i > 0 {
		return upstream[:i]
	}
	return upstream
}

// upstreamBranch splits a tracking ref into its branch name.
func upstreamBranch(upstream string) string {
	if i := strings.Index(upstream, "/"); i > 0 && i+1 < len(upstream) {
		return upstream[i+1:]
	}
	return ""
}