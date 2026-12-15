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
	if !validEvidenceHex(record.ParentSHA) || !validEvidenceHex(record.LocalCommitSHA) || !validEvidenceHex(record.RemoteSHA) {
		return fmt.Errorf("publication identity record carries blank or malformed commit identity (parent %q, local %q, remote %q)",
			record.ParentSHA, record.LocalCommitSHA, record.RemoteSHA)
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

// ConsumePublicationIdentity records the consumed successor action exactly
// once for a persisted publication. Consumption requires a complete recorded
// publication identity; a replay against an already-consumed record is
// rejected explicitly without mutation, so duplicate dispatch can never be
// inferred as success.
func ConsumePublicationIdentity(repoRoot, key, action string) (*PublicationIdentityRecord, error) {
	if strings.TrimSpace(action) == "" {
		return nil, fmt.Errorf("consumed action cannot be blank: an empty action is not a successor")
	}
	record, err := LoadPublicationIdentity(repoRoot, key)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, fmt.Errorf("no publication identity recorded for %s: consumption requires a verified publication", key)
	}
	if err := validatePublicationIdentityRecord(record); err != nil {
		return nil, err
	}
	if strings.TrimSpace(record.ConsumedAction) != "" {
		return nil, fmt.Errorf("publication %s already consumed (action %q); duplicate dispatch rejected without mutation",
			key, record.ConsumedAction)
	}

	record.ConsumedAction = action
	record.ConsumedAt = time.Now().UTC()
	if err := PersistPublicationIdentity(repoRoot, record); err != nil {
		return nil, err
	}
	return record, nil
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
// publication (MT08). A clean local-ahead publication resumes with the push of
// the recorded commit and remote SHA verification; a published or consumed
// publication has nothing left to publish. Unknown remotes and divergence are
// rejected by reconciliation before any mutation, and a resume never commits:
// the local HEAD must still be exactly the recorded publication commit.
func (ac *AtomicCheckpoint) ResumePendingPublication(record *PublicationIdentityRecord) (*PublicationReconciliation, error) {
	rec, err := ac.ReconcilePublicationIdentity(record)
	if err != nil {
		return nil, err
	}

	if rec.Status == PublicationStatusLocalAhead {
		if rec.LocalHEAD != record.LocalCommitSHA {
			return nil, fmt.Errorf("local HEAD %s differs from recorded publication commit %s: resume requires reconciliation without mutation",
				rec.LocalHEAD, record.LocalCommitSHA)
		}
		if err := ac.pushToRemote(); err != nil {
			return nil, fmt.Errorf("failed to resume pending publication push: %w", err)
		}
		remoteSHA, err := ac.getRemoteGitSHA()
		if err != nil {
			return nil, fmt.Errorf("resumed publication failed remote SHA verification: %w", err)
		}
		if remoteSHA != record.LocalCommitSHA {
			return nil, fmt.Errorf("resumed publication remote SHA %s does not match recorded commit %s", remoteSHA, record.LocalCommitSHA)
		}
		rec.RemoteSHA = remoteSHA
		if strings.TrimSpace(record.ConsumedAction) != "" {
			rec.Status = PublicationStatusConsumed
		} else {
			rec.Status = PublicationStatusPublished
		}
	}

	return rec, nil
}