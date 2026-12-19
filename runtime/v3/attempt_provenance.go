package v3

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// AttemptProvenance records bounded attempt provenance before mutations.
// This enables recovery of interrupted work by distinguishing attributable
// unfinished work from unrelated or unknown edits.
type AttemptProvenance struct {
	// Attempt identity
	AttemptID     string    `json:"attempt_id"`
	TaskID        string    `json:"task_id"`
	PackageID     string    `json:"package_id"`
	Checkpoint    int       `json:"checkpoint"`
	
	// Repository state at attempt start
	Repository    string    `json:"repository"`
	Branch        string    `json:"branch"`
	BaselineSHA   string    `json:"baseline_sha"`
	
	// Authorized scope
	Scope         []string  `json:"scope"`
	Authority     string    `json:"authority"`
	
	// Writer/session ownership
	WriterID      string    `json:"writer_id"`
	SessionID     string    `json:"session_id,omitempty"`
	ModelID       string    `json:"model_id,omitempty"`
	
	// Durable change/evidence fingerprints
	FileFingerprints map[string]string `json:"file_fingerprints"`
	EvidenceHash     string            `json:"evidence_hash"`
	
	// Timestamps
	StartedAt       time.Time `json:"started_at"`
	LastUpdatedAt   time.Time `json:"last_updated_at"`
	
	// Status tracking
	Status          string    `json:"status"` // IN_PROGRESS, COMPLETED, FAILED, ABANDONED
	FailureReason   string    `json:"failure_reason,omitempty"`
	
	// Explicit reconciliation of an interrupted attempt (MT16). Reconciliation
	// is never silent: it records the reconciled baseline and the reason so a
	// resumed same-attempt identity matches the current HEAD.
	ReconciledAt       time.Time `json:"reconciled_at,omitempty"`
	ReconciliationNote string    `json:"reconciliation_note,omitempty"`

	// U08 execution claim and worker result evidence (write-ahead markers).
	// ExecutionClaimedAt is persisted after identity validation and before any
	// worker effect; WorkerOutcome/WorkerCompletedAt are persisted after the
	// worker step and before verification. A crash after the claim can mean
	// zero worker edits: the outcome is unknown, never inferred as failed.
	ExecutionClaimedAt time.Time `json:"execution_claimed_at,omitempty"`
	WorkerOutcome      string    `json:"worker_outcome,omitempty"`
	WorkerCompletedAt  time.Time `json:"worker_completed_at,omitempty"`
}

// ProvenanceStore manages persistence of attempt provenance records.
type ProvenanceStore struct {
	basePath string
}

// NewProvenanceStore creates a provenance store at the given base path.
func NewProvenanceStore(basePath string) *ProvenanceStore {
	return &ProvenanceStore{basePath: basePath}
}

// RecordAttemptStart persists bounded attempt provenance before mutations begin.
// Returns the provenance record and any error encountered.
// If an attempt with the same ID already exists, this method is idempotent:
// it returns the existing record if the identity matches (including the
// baseline SHA), or fails if there's a conflict. A stale baseline after a
// synchronized HEAD change requires explicit reconciliation (ReconcileAttempt)
// and never silently resumes as READY (MT16/S1-03).
//
// Package-wide writer exclusion (MT16/S1-02): while an active attempt exists
// for the same package and CURRENT task, a second distinct attempt is blocked
// without mutation. Distinct attempt IDs cannot bypass the exclusion, and the
// check reads the durable store, so it holds across processes.
//
// U07: this direct-admission entry delegates to the single serialized core
// recordAttemptStart; the check-then-write sequence runs under the store's
// nonblocking serialization lock, so concurrent admissions cannot both pass
// identity validation and writer exclusion before either persists.
func (ps *ProvenanceStore) RecordAttemptStart(
	attemptID, taskID, packageID string,
	checkpoint int,
	repository, branch, baselineSHA string,
	scope []string,
	authority string,
	writerID string,
	sessionID, modelID string,
) (*AttemptProvenance, error) {
	return ps.recordAttemptStart(attemptID, taskID, packageID, checkpoint, repository, branch, baselineSHA, scope, authority, writerID, sessionID, modelID)
}

// RecordAttemptStartUnderOwnership records attempt provenance under a held
// invocation owner (U07). The owner must be live — acquired and not yet
// released — and that identity is validated before any write. A nil or
// released owner is rejected with no mutation: writes never happen without
// verified ownership. The serialized core then applies the same identity
// validation, stale-baseline rejection and writer exclusion as direct
// admission.
func (ps *ProvenanceStore) RecordAttemptStartUnderOwnership(
	owner *InvocationOwnership,
	attemptID, taskID, packageID string,
	checkpoint int,
	repository, branch, baselineSHA string,
	scope []string,
	authority string,
	writerID string,
	sessionID, modelID string,
) (*AttemptProvenance, error) {
	if !owner.Held() {
		return nil, fmt.Errorf("attempt registration requires a live invocation owner: ownership is nil or already released — no write without verified ownership")
	}
	return ps.recordAttemptStart(attemptID, taskID, packageID, checkpoint, repository, branch, baselineSHA, scope, authority, writerID, sessionID, modelID)
}

// recordAttemptStart is the single serialized core for attempt registration.
// Input validation happens first; the check-then-write sequence (existing
// identity match, stale-baseline rejection, package-wide writer exclusion and
// persistence) runs atomically under the store serialization lock so parallel
// direct admissions produce exactly one registered attempt and explicit
// blocked outcomes for the losers, with no loser mutation.
func (ps *ProvenanceStore) recordAttemptStart(
	attemptID, taskID, packageID string,
	checkpoint int,
	repository, branch, baselineSHA string,
	scope []string,
	authority string,
	writerID string,
	sessionID, modelID string,
) (*AttemptProvenance, error) {
	
	if attemptID == "" {
		return nil, fmt.Errorf("attempt ID cannot be empty")
	}
	if taskID == "" {
		return nil, fmt.Errorf("task ID cannot be empty")
	}
	if writerID == "" {
		return nil, fmt.Errorf("writer ID cannot be empty")
	}
	if strings.TrimSpace(baselineSHA) == "" {
		return nil, fmt.Errorf("baseline SHA cannot be empty: an attempt without a baseline can never be reconciled against a changed HEAD")
	}

	// U07: serialize the check-then-write sequence under the store lock. A
	// busy lock is an explicit BLOCKED outcome wrapping ErrLockBusy with no
	// mutation; the kernel releases it on process death, so no stale PID or
	// timeout takeover exists.
	releaseStoreLock, err := ps.acquireStoreLock()
	if err != nil {
		return nil, fmt.Errorf("attempt store serialization failed: %w", err)
	}
	defer releaseStoreLock()

	// Check if attempt already exists
	existing, err := ps.LoadAttemptProvenance(attemptID)
	if err == nil {
		// Attempt exists - verify identity matches (idempotent replay)
		if existing.TaskID != taskID || existing.PackageID != packageID || 
		   existing.Checkpoint != checkpoint || existing.WriterID != writerID {
			return nil, fmt.Errorf("conflicting identity for attempt %s: existing task=%q package=%q checkpoint=%d writer=%q",
				attemptID, existing.TaskID, existing.PackageID, existing.Checkpoint, existing.WriterID)
		}
		// The baseline is part of the resume identity (MT16/S1-03): a HEAD
		// change since registration invalidates silent reuse. Explicit
		// reconciliation is required instead of READY.
		if existing.BaselineSHA != baselineSHA {
			return nil, fmt.Errorf("stale baseline for attempt %s: registered baseline %q, current baseline %q; HEAD changed since registration — explicit reconciliation required (ReconcileAttempt), not silent READY",
				attemptID, existing.BaselineSHA, baselineSHA)
		}
		// Identity matches - return existing record (idempotent)
		return existing, nil
	}
	
	// Package-wide writer exclusion (MT16/S1-02): a distinct attempt cannot
	// register while an active attempt holds the same package/CURRENT. The
	// scan reads the durable store before any mutation, so a blocked attempt
	// leaves no record and never touches the active one. Unreadable records
	// fail closed: exclusion evidence cannot be silently skipped.
	active, err := ps.activeAttemptForPackageTask(packageID, taskID)
	if err != nil {
		return nil, fmt.Errorf("writer exclusion check failed: %w", err)
	}
	if active != nil {
		return nil, fmt.Errorf("writer exclusion: active attempt %s (writer %q) already holds package %q CURRENT %q; a distinct attempt cannot register while an active attempt exists — explicit reconciliation required",
			active.AttemptID, active.WriterID, packageID, taskID)
	}
	
	now := time.Now().UTC()
	
	provenance := &AttemptProvenance{
		AttemptID:        attemptID,
		TaskID:           taskID,
		PackageID:        packageID,
		Checkpoint:       checkpoint,
		Repository:       repository,
		Branch:           branch,
		BaselineSHA:      baselineSHA,
		Scope:            scope,
		Authority:        authority,
		WriterID:         writerID,
		SessionID:        sessionID,
		ModelID:          modelID,
		FileFingerprints: make(map[string]string),
		StartedAt:        now,
		LastUpdatedAt:    now,
		Status:           "IN_PROGRESS",
	}
	
	// Compute initial evidence hash from provenance fields
	provenance.EvidenceHash = computeEvidenceHash(provenance)
	
	if err := ps.persistProvenance(provenance); err != nil {
		return nil, fmt.Errorf("failed to persist attempt provenance: %w", err)
	}
	
	return provenance, nil
}

// RecordExecutionClaim persists the execution claim (U08 write-ahead marker)
// for a registered attempt. The claim is written after identity validation and
// before any worker effect: only an IN_PROGRESS record without a prior claim is
// eligible for first entry. A second claim on an already-claimed record is an
// explicit conflict with no mutation — replay of a claimed execution is never
// silent. The check-then-write sequence runs under the store serialization
// lock, so concurrent claims produce exactly one winner and explicit blocked
// losers.
func (ps *ProvenanceStore) RecordExecutionClaim(provenance *AttemptProvenance) error {
	if provenance == nil {
		return fmt.Errorf("provenance cannot be nil")
	}

	releaseStoreLock, err := ps.acquireStoreLock()
	if err != nil {
		return fmt.Errorf("execution claim serialization failed: %w", err)
	}
	defer releaseStoreLock()

	durable, err := ps.LoadAttemptProvenance(provenance.AttemptID)
	if err != nil {
		return fmt.Errorf("execution claim requires a registered attempt: %w", err)
	}
	if durable.Status != "IN_PROGRESS" {
		return fmt.Errorf("execution claim rejected for attempt %s: status %q is not IN_PROGRESS — no mutation", durable.AttemptID, durable.Status)
	}
	if !durable.ExecutionClaimedAt.IsZero() {
		return fmt.Errorf("execution claim conflict for attempt %s: already claimed at %s — no replay and no mutation; an unknown outcome requires explicit reconciliation",
			durable.AttemptID, durable.ExecutionClaimedAt.UTC().Format(time.RFC3339))
	}

	now := time.Now().UTC()
	durable.ExecutionClaimedAt = now
	durable.LastUpdatedAt = now
	durable.EvidenceHash = computeEvidenceHash(durable)

	if err := ps.persistProvenance(durable); err != nil {
		return fmt.Errorf("failed to persist execution claim: %w", err)
	}

	// Mirror the durable state onto the caller's record so in-memory evidence
	// matches what was persisted.
	*provenance = *durable
	return nil
}

// RecordWorkerResult persists the worker step result before verification (U08).
// A prior execution claim is required: the result is evidence about a claimed
// execution, never an independent admission. The outcome is recorded durably so
// a later restart can distinguish a proven worker step from an unknown outcome;
// it never infers completion of the whole attempt and never increments failure
// counters. A second result for the same claim is an explicit conflict with no
// mutation.
func (ps *ProvenanceStore) RecordWorkerResult(provenance *AttemptProvenance, outcome string) error {
	if provenance == nil {
		return fmt.Errorf("provenance cannot be nil")
	}
	if strings.TrimSpace(outcome) == "" {
		return fmt.Errorf("worker outcome cannot be empty")
	}

	releaseStoreLock, err := ps.acquireStoreLock()
	if err != nil {
		return fmt.Errorf("worker result serialization failed: %w", err)
	}
	defer releaseStoreLock()

	durable, err := ps.LoadAttemptProvenance(provenance.AttemptID)
	if err != nil {
		return fmt.Errorf("worker result requires a registered attempt: %w", err)
	}
	if durable.ExecutionClaimedAt.IsZero() {
		return fmt.Errorf("worker result rejected for attempt %s: no execution claim was persisted before the worker step — no mutation", durable.AttemptID)
	}
	if !durable.WorkerCompletedAt.IsZero() {
		return fmt.Errorf("worker result conflict for attempt %s: already recorded at %s — no mutation",
			durable.AttemptID, durable.WorkerCompletedAt.UTC().Format(time.RFC3339))
	}

	now := time.Now().UTC()
	durable.WorkerOutcome = strings.TrimSpace(outcome)
	durable.WorkerCompletedAt = now
	durable.LastUpdatedAt = now
	durable.EvidenceHash = computeEvidenceHash(durable)

	if err := ps.persistProvenance(durable); err != nil {
		return fmt.Errorf("failed to persist worker result: %w", err)
	}

	// Mirror the durable state onto the caller's record so in-memory evidence
	// matches what was persisted.
	*provenance = *durable
	return nil
}

// RecordFileFingerprint records a file's content fingerprint for change detection.
func (ps *ProvenanceStore) RecordFileFingerprint(provenance *AttemptProvenance, filePath string) error {
	if provenance == nil {
		return fmt.Errorf("provenance cannot be nil")
	}
	
	fingerprint, err := computeFileFingerprint(filePath)
	if err != nil {
		return fmt.Errorf("failed to compute fingerprint for %s: %w", filePath, err)
	}
	
	provenance.FileFingerprints[filePath] = fingerprint
	provenance.LastUpdatedAt = time.Now().UTC()
	provenance.EvidenceHash = computeEvidenceHash(provenance)
	
	return ps.persistProvenance(provenance)
}

// RecordFileChange records that a file was modified during the attempt.
func (ps *ProvenanceStore) RecordFileChange(provenance *AttemptProvenance, filePath string) error {
	if provenance == nil {
		return fmt.Errorf("provenance cannot be nil")
	}
	
	fingerprint, err := computeFileFingerprint(filePath)
	if err != nil {
		// File may have been deleted; record as DELETED
		provenance.FileFingerprints[filePath] = "DELETED"
	} else {
		provenance.FileFingerprints[filePath] = fingerprint
	}
	
	provenance.LastUpdatedAt = time.Now().UTC()
	provenance.EvidenceHash = computeEvidenceHash(provenance)
	
	return ps.persistProvenance(provenance)
}

// transitionAttemptStatus applies a terminal status transition to an attempt
// under the store serialization lock (L05). The durable record is reloaded
// before the transition so finalization never persists a stale caller snapshot
// over evidence persisted after the caller loaded its copy (execution claim,
// worker result): a lost update would weaken verification. Terminal statuses
// are immutable: only an IN_PROGRESS attempt can transition, and any other
// status is an explicit blocked outcome with no mutation — replay of a
// completed, failed or abandoned attempt and overwrite of failure history are
// prohibited. The durable state is mirrored onto the caller's record so
// in-memory evidence matches what was persisted.
func (ps *ProvenanceStore) transitionAttemptStatus(provenance *AttemptProvenance, targetStatus, reason string) error {
	if provenance == nil {
		return fmt.Errorf("provenance cannot be nil")
	}

	releaseStoreLock, err := ps.acquireStoreLock()
	if err != nil {
		return fmt.Errorf("attempt finalization serialization failed: %w", err)
	}
	defer releaseStoreLock()

	durable, err := ps.LoadAttemptProvenance(provenance.AttemptID)
	if err != nil {
		return fmt.Errorf("attempt finalization requires a registered attempt: %w", err)
	}
	if durable.Status != "IN_PROGRESS" {
		return fmt.Errorf("attempt finalization rejected for attempt %s: status %q is not IN_PROGRESS — terminal statuses are immutable, no mutation; replay of a completed, failed or abandoned attempt is prohibited",
			durable.AttemptID, durable.Status)
	}

	now := time.Now().UTC()
	durable.Status = targetStatus
	if targetStatus != "COMPLETED" {
		durable.FailureReason = strings.TrimSpace(reason)
	}
	durable.LastUpdatedAt = now
	durable.EvidenceHash = computeEvidenceHash(durable)

	if err := ps.persistProvenance(durable); err != nil {
		return fmt.Errorf("failed to persist attempt finalization: %w", err)
	}

	// Mirror the durable state onto the caller's record so in-memory evidence
	// matches what was persisted.
	*provenance = *durable
	return nil
}

// MarkAttemptComplete marks an active attempt as successfully completed.
// Only an IN_PROGRESS attempt can transition; a terminal record is immutable.
func (ps *ProvenanceStore) MarkAttemptComplete(provenance *AttemptProvenance) error {
	return ps.transitionAttemptStatus(provenance, "COMPLETED", "")
}

// MarkAttemptFailed marks an active attempt as failed with a reason. Only an
// IN_PROGRESS attempt can transition; failure history is never overwritten.
func (ps *ProvenanceStore) MarkAttemptFailed(provenance *AttemptProvenance, reason string) error {
	return ps.transitionAttemptStatus(provenance, "FAILED", reason)
}

// MarkAttemptAbandoned marks an active attempt as abandoned. Only an
// IN_PROGRESS attempt can transition; terminal records are immutable.
func (ps *ProvenanceStore) MarkAttemptAbandoned(provenance *AttemptProvenance, reason string) error {
	return ps.transitionAttemptStatus(provenance, "ABANDONED", reason)
}

// LoadAttemptProvenance loads a provenance record by attempt ID.
func (ps *ProvenanceStore) LoadAttemptProvenance(attemptID string) (*AttemptProvenance, error) {
	if attemptID == "" {
		return nil, fmt.Errorf("attempt ID cannot be empty")
	}
	
	path := ps.provenancePath(attemptID)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("provenance record not found for attempt %s", attemptID)
		}
		return nil, fmt.Errorf("failed to read provenance record: %w", err)
	}
	
	var provenance AttemptProvenance
	if err := json.Unmarshal(data, &provenance); err != nil {
		return nil, fmt.Errorf("failed to unmarshal provenance record: %w", err)
	}
	
	return &provenance, nil
}

// ListActiveAttempts returns all attempts with IN_PROGRESS status.
func (ps *ProvenanceStore) ListActiveAttempts() ([]*AttemptProvenance, error) {
	attemptsDir := filepath.Join(ps.basePath, "attempts")
	
	entries, err := os.ReadDir(attemptsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // No attempts directory means no active attempts
		}
		return nil, fmt.Errorf("failed to read attempts directory: %w", err)
	}
	
	var activeAttempts []*AttemptProvenance
	
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		
		attemptID := strings.TrimSuffix(entry.Name(), ".json")
		provenance, err := ps.LoadAttemptProvenance(attemptID)
		if err != nil {
			// Fail closed on corrupted records (L05-F3). Silently skipping would
			// hide evidence of an active attempt and contradict the authoritative
			// writer-exclusion scan (activeAttemptForPackageTask), which fails
			// closed with a specific error. Entries come from ReadDir, so any load
			// error here is genuine corruption, not a missing record.
			return nil, fmt.Errorf("cannot load attempt record %s for active listing: %w", attemptID, err)
		}
		
		if provenance.Status == "IN_PROGRESS" {
			activeAttempts = append(activeAttempts, provenance)
		}
	}
	
	// Sort by started time for deterministic ordering
	sort.Slice(activeAttempts, func(i, j int) bool {
		return activeAttempts[i].StartedAt.Before(activeAttempts[j].StartedAt)
	})
	
	return activeAttempts, nil
}

// activeAttemptForPackageTask returns the IN_PROGRESS attempt record holding
// writer exclusion for the given package and CURRENT task, or nil when none
// exists. The scan reads the durable attempts directory, so exclusion holds
// across processes (MT16/S1-02). Unreadable or unparseable records fail closed
// with a specific error: exclusion evidence can never be silently skipped.
func (ps *ProvenanceStore) activeAttemptForPackageTask(packageID, taskID string) (*AttemptProvenance, error) {
	attemptsDir := filepath.Join(ps.basePath, "attempts")

	entries, err := os.ReadDir(attemptsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // No attempts directory means no active attempts
		}
		return nil, fmt.Errorf("failed to read attempts directory: %w", err)
	}

	var match *AttemptProvenance
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		attemptID := strings.TrimSuffix(entry.Name(), ".json")
		path := ps.provenancePath(attemptID)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("cannot read attempt record %s for writer exclusion: %w", attemptID, err)
		}

		var provenance AttemptProvenance
		if err := json.Unmarshal(data, &provenance); err != nil {
			return nil, fmt.Errorf("cannot parse attempt record %s for writer exclusion: %w", attemptID, err)
		}

		if provenance.Status != "IN_PROGRESS" {
			continue
		}
		if provenance.PackageID != packageID || provenance.TaskID != taskID {
			continue
		}
		// Deterministic selection: earliest started attempt wins the tie.
		if match == nil || provenance.StartedAt.Before(match.StartedAt) {
			match = &provenance
		}
	}

	return match, nil
}

// ReconcileAttempt explicitly reconciles an interrupted attempt record after
// owner authorization (MT16). It updates the recorded baseline to the current
// HEAD and durably records the reconciliation reason, so a subsequent
// same-attempt resume matches identity instead of silently reusing a stale
// baseline. Reconciliation is explicit and bounded: it requires a non-empty
// baseline and reason, applies only to an active (IN_PROGRESS) attempt, and
// never happens silently during registration or READY assembly.
func (ps *ProvenanceStore) ReconcileAttempt(attemptID, newBaselineSHA, reason string) (*AttemptProvenance, error) {
	if strings.TrimSpace(attemptID) == "" {
		return nil, fmt.Errorf("attempt ID cannot be empty")
	}
	if strings.TrimSpace(newBaselineSHA) == "" {
		return nil, fmt.Errorf("reconciliation requires the current HEAD baseline SHA")
	}
	if strings.TrimSpace(reason) == "" {
		return nil, fmt.Errorf("reconciliation requires an explicit reason")
	}

	// U07: reconciliation identity validation and the record write run under
	// the same store serialization lock as registration, so a concurrent
	// admission or second reconciliation cannot interleave with the validated
	// identity. A busy lock blocks explicitly with no mutation.
	releaseStoreLock, err := ps.acquireStoreLock()
	if err != nil {
		return nil, fmt.Errorf("reconciliation store serialization failed: %w", err)
	}
	defer releaseStoreLock()

	provenance, err := ps.LoadAttemptProvenance(attemptID)
	if err != nil {
		return nil, fmt.Errorf("failed to load attempt for reconciliation: %w", err)
	}
	if provenance.Status != "IN_PROGRESS" {
		return nil, fmt.Errorf("attempt %s is not active (status %s): only an active interrupted attempt can be reconciled", attemptID, provenance.Status)
	}

	provenance.BaselineSHA = strings.TrimSpace(newBaselineSHA)
	provenance.ReconciledAt = time.Now().UTC()
	provenance.ReconciliationNote = strings.TrimSpace(reason)
	provenance.LastUpdatedAt = time.Now().UTC()
	provenance.EvidenceHash = computeEvidenceHash(provenance)

	if err := ps.persistProvenance(provenance); err != nil {
		return nil, fmt.Errorf("failed to persist reconciliation: %w", err)
	}

	return provenance, nil
}

// VerifyQuiescence checks if a prior writer is still active.
// Returns true if the writer appears to be quiescent (no recent updates).
func (ps *ProvenanceStore) VerifyQuiescence(provenance *AttemptProvenance, maxAge time.Duration) bool {
	if provenance == nil {
		return false
	}
	
	// If attempt is not in progress, it's quiescent
	if provenance.Status != "IN_PROGRESS" {
		return true
	}
	
	// Check if the last update is within the max age
	age := time.Since(provenance.LastUpdatedAt)
	return age > maxAge
}

// DetectAttributableWork compares current file state against recorded fingerprints
// to determine which changes are attributable to this attempt.
func (ps *ProvenanceStore) DetectAttributableWork(provenance *AttemptProvenance, workingDir string) (*AttributableWorkReport, error) {
	if provenance == nil {
		return nil, fmt.Errorf("provenance cannot be nil")
	}
	
	report := &AttributableWorkReport{
		AttemptID:          provenance.AttemptID,
		AttributableFiles:  make([]string, 0),
		UnattributableFiles: make([]string, 0),
		DeletedFiles:       make([]string, 0),
		NewFiles:           make([]string, 0),
	}
	
	// Check each recorded file for changes
	for filePath, recordedFingerprint := range provenance.FileFingerprints {
		// Resolve the recorded key against workingDir unless it is already an
		// absolute path (L03-F2). RecordFileFingerprint stores keys verbatim and
		// bounded_continuation.go may record absolute InputFiles paths; joining an
		// absolute key onto workingDir misresolves it, so an unchanged file would
		// be reported as deleted. Absolute keys are used directly; relative keys
		// keep the existing workingDir-relative convention.
		fullPath := filePath
		if !filepath.IsAbs(filePath) {
			fullPath = filepath.Join(workingDir, filePath)
		}

		currentFingerprint, err := computeFileFingerprint(fullPath)
		if err != nil {
			// File was deleted or is inaccessible
			if recordedFingerprint != "DELETED" {
				report.DeletedFiles = append(report.DeletedFiles, filePath)
			}
			continue
		}
		
		if currentFingerprint == recordedFingerprint {
			// File unchanged since last recording - attributable but no new changes
			report.AttributableFiles = append(report.AttributableFiles, filePath)
		} else {
			// File changed - need to determine if attributable
			// For now, mark as attributable if it was in our scope
			if ps.isInScope(filePath, provenance.Scope) {
				report.AttributableFiles = append(report.AttributableFiles, filePath)
			} else {
				report.UnattributableFiles = append(report.UnattributableFiles, filePath)
			}
		}
	}
	
	// Sort for deterministic output
	sort.Strings(report.AttributableFiles)
	sort.Strings(report.UnattributableFiles)
	sort.Strings(report.DeletedFiles)
	sort.Strings(report.NewFiles)
	
	return report, nil
}

// AttributableWorkReport contains the results of attributable work detection.
type AttributableWorkReport struct {
	AttemptID          string   `json:"attempt_id"`
	AttributableFiles  []string `json:"attributable_files"`
	UnattributableFiles []string `json:"unattributable_files"`
	DeletedFiles       []string `json:"deleted_files"`
	NewFiles           []string `json:"new_files"`
}

// HasAttributableWork returns true if there is attributable work to recover.
func (r *AttributableWorkReport) HasAttributableWork() bool {
	return len(r.AttributableFiles) > 0 || len(r.DeletedFiles) > 0 || len(r.NewFiles) > 0
}

// HasUnattributableWork returns true if there is unattributable work (potential conflict).
func (r *AttributableWorkReport) HasUnattributableWork() bool {
	return len(r.UnattributableFiles) > 0
}

// isInScope checks if a file path is within the authorized scope.
func (ps *ProvenanceStore) isInScope(filePath string, scope []string) bool {
	for _, pattern := range scope {
		if strings.HasPrefix(filePath, pattern) {
			return true
		}
		// Handle glob-like patterns
		if strings.Contains(pattern, "*") {
			if matched, _ := filepath.Match(pattern, filePath); matched {
				return true
			}
		}
	}
	return false
}

// attemptStoreLockName is the stable serialization lock file for the attempt
// store (U07). It is created once inside the store base path and never
// unlinked or replaced, so contention is detected by the kernel rather than
// by stale PID files.
const attemptStoreLockName = "cwal-attempt-store.lock"

// acquireStoreLock takes the store's nonblocking exclusive serialization lock
// and returns its release function. The lock serializes the RecordAttemptStart
// and ReconcileAttempt check-then-write sequences across processes; a busy
// lock is an explicit BLOCKED outcome wrapping ErrLockBusy with no mutation,
// and the kernel releases it when the owning process dies. No descriptor
// leaks on any failure path. This lock is distinct from the invocation lock:
// holding invocation ownership never recursively locks the store.
func (ps *ProvenanceStore) acquireStoreLock() (func(), error) {
	if err := os.MkdirAll(ps.basePath, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create attempt store directory %s: %w", ps.basePath, err)
	}
	dir, err := OpenCommonDirHandle(ps.basePath)
	if err != nil {
		return nil, fmt.Errorf("attempt store lock: %w", err)
	}
	lock, err := AcquireCoordinationLock(dir, attemptStoreLockName)
	if err != nil {
		_ = dir.Close()
		return nil, fmt.Errorf("attempt store lock: %w", err)
	}
	return func() {
		_ = lock.Release()
		_ = dir.Close()
	}, nil
}

// persistProvenance writes the provenance record to disk.
func (ps *ProvenanceStore) persistProvenance(provenance *AttemptProvenance) error {
	attemptsDir := filepath.Join(ps.basePath, "attempts")
	
	if err := os.MkdirAll(attemptsDir, 0755); err != nil {
		return fmt.Errorf("failed to create attempts directory: %w", err)
	}
	
	path := ps.provenancePath(provenance.AttemptID)
	data, err := json.MarshalIndent(provenance, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal provenance: %w", err)
	}

	// Atomic replacement (torn-write correction): write a unique same-directory
	// sibling, flush it, then rename over the target so concurrent readers and
	// restarts never observe a truncated record. A failed persistence leaves
	// the last valid record untouched and removes the sibling.
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("failed to create provenance temporary sibling: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to write provenance record: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to flush provenance record: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to close provenance record: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to replace provenance record: %w", err)
	}
	if dir, dirErr := os.Open(filepath.Dir(path)); dirErr == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}

	return nil
}

// provenancePath returns the file path for a provenance record.
func (ps *ProvenanceStore) provenancePath(attemptID string) string {
	return filepath.Join(ps.basePath, "attempts", attemptID+".json")
}

// computeFileFingerprint computes a SHA256 hash of a file's contents.
func computeFileFingerprint(filePath string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

// computeEvidenceHash computes a hash of the provenance record's key fields.
func computeEvidenceHash(provenance *AttemptProvenance) string {
	// Create a deterministic representation for hashing
	fields := []string{
		provenance.AttemptID,
		provenance.TaskID,
		provenance.PackageID,
		fmt.Sprintf("%d", provenance.Checkpoint),
		provenance.Repository,
		provenance.Branch,
		provenance.BaselineSHA,
		provenance.WriterID,
		provenance.Status,
	}
	
	// Add sorted file fingerprints for determinism
	var fingerprintKeys []string
	for k := range provenance.FileFingerprints {
		fingerprintKeys = append(fingerprintKeys, k)
	}
	sort.Strings(fingerprintKeys)
	
	for _, k := range fingerprintKeys {
		fields = append(fields, k+":"+provenance.FileFingerprints[k])
	}
	
	combined := strings.Join(fields, "|")
	hash := sha256.Sum256([]byte(combined))
	return hex.EncodeToString(hash[:])
}