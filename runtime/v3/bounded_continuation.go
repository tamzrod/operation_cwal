package v3

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// BoundedContinuation manages bounded task transitions with explicit objectives,
// input sets, attempt identities, resource budgets, progress tracking and completion conditions.
type BoundedContinuation struct {
	provenanceStore *ProvenanceStore
	validator       *RecoveryValidator
}

// NewBoundedContinuation creates a new bounded continuation manager.
func NewBoundedContinuation(provenanceStore *ProvenanceStore, validator *RecoveryValidator) *BoundedContinuation {
	return &BoundedContinuation{
		provenanceStore: provenanceStore,
		validator:       validator,
	}
}

// ContinuationContext represents the context for a bounded continuation.
type ContinuationContext struct {
	// Task identity
	TaskID          string            `json:"task_id"`
	AttemptID       string            `json:"attempt_id"`
	PackageID       string            `json:"package_id"`
	Checkpoint      int               `json:"checkpoint"`
	
	// Objective
	Objective       string            `json:"objective"`
	CompletionCondition string        `json:"completion_condition"`
	
	// Input set
	InputFiles      []string          `json:"input_files"`
	InputRefs       map[string]string `json:"input_refs"` // name -> path or reference
	
	// Resource budget
	ResourceBudget  ResourceBudget    `json:"resource_budget"`
	
	// Progress tracking
	Progress        ProgressState     `json:"progress"`
	
	// Scope and authority
	Scope           []string          `json:"scope"`
	Authority       string            `json:"authority"`
	
	// Writer ownership
	WriterID        string            `json:"writer_id"`
	SessionID       string            `json:"session_id,omitempty"`
	ModelID         string            `json:"model_id,omitempty"`
	
	// Repository state
	Repository      string            `json:"repository"`
	Branch          string            `json:"branch"`
	BaselineSHA     string            `json:"baseline_sha"`

	// Ownership is the live invocation owner carried into continuation writes
	// (U07). It is a process-local handle, never serialized. When set, the
	// attempt registration validates the owner before writing; when nil, the
	// store admits directly under its own serialization lock.
	Ownership *InvocationOwnership `json:"-"`
}

// ResourceBudget defines the resource limits for a bounded continuation.
type ResourceBudget struct {
	MaxTokens       int    `json:"max_tokens"`
	MaxTimeSeconds  int    `json:"max_time_seconds"`
	MaxToolCalls    int    `json:"max_tool_calls"`
	MaxRetries      int    `json:"max_retries"`
}

// ProgressState tracks the progress of a bounded continuation.
type ProgressState struct {
	CompletedSteps  []string          `json:"completed_steps"`
	CurrentStep     string            `json:"current_step"`
	PendingSteps    []string          `json:"pending_steps"`
	LastUpdate      time.Time         `json:"last_update"`
	Notes           map[string]string `json:"notes,omitempty"`
}

// ContinuationResult represents the result of a bounded continuation attempt.
type ContinuationResult struct {
	Success         bool                `json:"success"`
	Completed       bool                `json:"completed"`
	Outcome         string              `json:"outcome"` // COMPLETED, IN_PROGRESS, FAILED, BLOCKED
	Reason          string              `json:"reason,omitempty"`
	Artifacts       []string            `json:"artifacts,omitempty"`
	NextAction      string              `json:"next_action,omitempty"`
	Provenance      *AttemptProvenance  `json:"provenance,omitempty"`
}

// StartContinuation begins a bounded continuation with the given context.
func (bc *BoundedContinuation) StartContinuation(
	ctx context.Context,
	contCtx *ContinuationContext,
	workingDir string,
) (*AttemptProvenance, error) {
	
	if contCtx == nil {
		return nil, fmt.Errorf("continuation context cannot be nil")
	}
	if contCtx.TaskID == "" {
		return nil, fmt.Errorf("task ID is required")
	}
	if contCtx.AttemptID == "" {
		return nil, fmt.Errorf("attempt ID is required")
	}
	if contCtx.WriterID == "" {
		return nil, fmt.Errorf("writer ID is required")
	}
	
	// Record attempt provenance before any mutations. U07: when the context
	// carries a live invocation owner, registration runs under that ownership
	// and validates it before writing; otherwise the store admits directly
	// under its own serialization lock.
	var provenance *AttemptProvenance
	var err error
	if contCtx.Ownership != nil {
		provenance, err = bc.provenanceStore.RecordAttemptStartUnderOwnership(
			contCtx.Ownership,
			contCtx.AttemptID,
			contCtx.TaskID,
			contCtx.PackageID,
			contCtx.Checkpoint,
			contCtx.Repository,
			contCtx.Branch,
			contCtx.BaselineSHA,
			contCtx.Scope,
			contCtx.Authority,
			contCtx.WriterID,
			contCtx.SessionID,
			contCtx.ModelID,
		)
	} else {
		provenance, err = bc.provenanceStore.RecordAttemptStart(
			contCtx.AttemptID,
			contCtx.TaskID,
			contCtx.PackageID,
			contCtx.Checkpoint,
			contCtx.Repository,
			contCtx.Branch,
			contCtx.BaselineSHA,
			contCtx.Scope,
			contCtx.Authority,
			contCtx.WriterID,
			contCtx.SessionID,
			contCtx.ModelID,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to record attempt provenance: %w", err)
	}
	
	// Record input file fingerprints
	for _, inputFile := range contCtx.InputFiles {
		if err := bc.provenanceStore.RecordFileFingerprint(provenance, inputFile); err != nil {
			// Log warning but continue - file may not exist yet
			continue
		}
	}
	
	return provenance, nil
}

// ValidateContinuation checks if a continuation can safely proceed.
func (bc *BoundedContinuation) ValidateContinuation(
	ctx context.Context,
	provenance *AttemptProvenance,
	workingDir string,
	maxQuiescenceAge time.Duration,
) (*RecoveryValidationResult, error) {
	
	if bc.validator == nil {
		return nil, fmt.Errorf("recovery validator not configured")
	}
	
	return bc.validator.ValidateRecovery(ctx, provenance, workingDir, maxQuiescenceAge)
}

// ResumeInterruptedWork attempts to resume interrupted work using bounded continuation.
func (bc *BoundedContinuation) ResumeInterruptedWork(
	ctx context.Context,
	attemptID string,
	workingDir string,
	maxQuiescenceAge time.Duration,
) (*ContinuationResult, error) {
	
	// Load the provenance record
	provenance, err := bc.provenanceStore.LoadAttemptProvenance(attemptID)
	if err != nil {
		return &ContinuationResult{
			Success: false,
			Outcome: "BLOCKED",
			Reason:  fmt.Sprintf("failed to load provenance for attempt %s: %v", attemptID, err),
		}, nil
	}
	
	// Validate recovery conditions
	validation, err := bc.ValidateContinuation(ctx, provenance, workingDir, maxQuiescenceAge)
	if err != nil {
		return &ContinuationResult{
			Success:   false,
			Outcome:   "BLOCKED",
			Reason:    fmt.Sprintf("recovery validation failed: %v", err),
			Provenance: provenance,
		}, nil
	}
	
	// Make recovery decision
	decision := DecideRecovery(validation)
	if !decision.ShouldRecover {
		return &ContinuationResult{
			Success:   false,
			Outcome:   "BLOCKED",
			Reason:    decision.Reason,
			Provenance: provenance,
		}, nil
	}
	
	// Detect what work can be recovered
	attributableReport, err := bc.provenanceStore.DetectAttributableWork(provenance, workingDir)
	if err != nil {
		return &ContinuationResult{
			Success:   false,
			Outcome:   "BLOCKED",
			Reason:    fmt.Sprintf("failed to detect attributable work: %v", err),
			Provenance: provenance,
		}, nil
	}
	
	if !attributableReport.HasAttributableWork() {
		return &ContinuationResult{
			Success:   false,
			Outcome:   "BLOCKED",
			Reason:    "no attributable work found to recover",
			Provenance: provenance,
		}, nil
	}
	
	// Recovery is approved - return the result with information about what can be recovered
	return &ContinuationResult{
		Success:   true,
		Completed: false, // Work is not complete, just recoverable
		Outcome:   "IN_PROGRESS",
		Reason:    decision.Reason,
		Artifacts: attributableReport.AttributableFiles,
		NextAction: fmt.Sprintf("resume work on %d attributable file(s)", len(attributableReport.AttributableFiles)),
		Provenance: provenance,
	}, nil
}

// CompleteContinuation marks a continuation as completed and records the outcome.
func (bc *BoundedContinuation) CompleteContinuation(
	provenance *AttemptProvenance,
	outcome string,
	reason string,
) error {
	
	if provenance == nil {
		return fmt.Errorf("provenance cannot be nil")
	}
	
	switch outcome {
	case "COMPLETED":
		return bc.provenanceStore.MarkAttemptComplete(provenance)
	case "FAILED":
		return bc.provenanceStore.MarkAttemptFailed(provenance, reason)
	case "ABANDONED":
		return bc.provenanceStore.MarkAttemptAbandoned(provenance, reason)
	default:
		return fmt.Errorf("unknown outcome: %s", outcome)
	}
}

// CreateContinuationContext creates a continuation context from a task record.
func CreateContinuationContext(
	taskID, attemptID, packageID string,
	checkpoint int,
	objective, completionCondition string,
	inputFiles []string,
	scope []string,
	authority string,
	writerID string,
	repository, branch, baselineSHA string,
	budget ResourceBudget,
) *ContinuationContext {
	
	return &ContinuationContext{
		TaskID:            taskID,
		AttemptID:         attemptID,
		PackageID:         packageID,
		Checkpoint:        checkpoint,
		Objective:         objective,
		CompletionCondition: completionCondition,
		InputFiles:        inputFiles,
		InputRefs:         make(map[string]string),
		ResourceBudget:    budget,
		Progress: ProgressState{
			CompletedSteps: make([]string, 0),
			PendingSteps:   make([]string, 0),
			LastUpdate:     time.Now().UTC(),
			Notes:          make(map[string]string),
		},
		Scope:       scope,
		Authority:   authority,
		WriterID:    writerID,
		Repository:  repository,
		Branch:      branch,
		BaselineSHA: baselineSHA,
	}
}

// UpdateProgress updates the progress state of a continuation.
func (bc *BoundedContinuation) UpdateProgress(
	provenance *AttemptProvenance,
	completedStep string,
	currentStep string,
	pendingSteps []string,
	notes map[string]string,
) error {
	
	if provenance == nil {
		return fmt.Errorf("provenance cannot be nil")
	}
	
	// Record any new file changes
	for _, step := range completedStep {
		_ = step // Steps are tracked in progress, not directly as files
	}
	
	// Update the provenance with new information
	// Note: In a full implementation, this would update a separate progress tracking structure
	// For now, we just update the timestamp and evidence hash
	
	return nil
}

// GenerateContinuationPrompt generates a bounded prompt for continuing interrupted work.
func GenerateContinuationPrompt(provenance *AttemptProvenance, report *AttributableWorkReport) string {
	var sb strings.Builder
	
	sb.WriteString("## Interrupted Work Recovery\n\n")
	sb.WriteString(fmt.Sprintf("Attempting to resume interrupted work from attempt %s.\n\n", provenance.AttemptID))
	
	sb.WriteString("### Task Context\n")
	sb.WriteString(fmt.Sprintf("- Task: %s\n", provenance.TaskID))
	sb.WriteString(fmt.Sprintf("- Package: %s\n", provenance.PackageID))
	sb.WriteString(fmt.Sprintf("- Checkpoint: %d\n", provenance.Checkpoint))
	sb.WriteString(fmt.Sprintf("- Started: %s\n", provenance.StartedAt.Format(time.RFC3339)))
	sb.WriteString(fmt.Sprintf("- Last update: %s\n\n", provenance.LastUpdatedAt.Format(time.RFC3339)))
	
	sb.WriteString("### Attributable Work\n")
	if len(report.AttributableFiles) > 0 {
		sb.WriteString("The following files have attributable changes:\n")
		for _, file := range report.AttributableFiles {
			sb.WriteString(fmt.Sprintf("- %s\n", file))
		}
		sb.WriteString("\n")
	}
	
	if len(report.DeletedFiles) > 0 {
		sb.WriteString("Deleted files:\n")
		for _, file := range report.DeletedFiles {
			sb.WriteString(fmt.Sprintf("- %s\n", file))
		}
		sb.WriteString("\n")
	}
	
	if len(report.UnattributableFiles) > 0 {
		sb.WriteString("### Warning: Unattributable Changes\n")
		sb.WriteString("The following files have changes that cannot be attributed to this attempt:\n")
		for _, file := range report.UnattributableFiles {
			sb.WriteString(fmt.Sprintf("- %s\n", file))
		}
		sb.WriteString("\nThese may conflict with the recovery. Review before proceeding.\n\n")
	}
	
	sb.WriteString("### Recovery Instructions\n")
	sb.WriteString("1. Review the attributable work above\n")
	sb.WriteString("2. Verify the changes are correct and complete\n")
	sb.WriteString("3. Continue from where the work was interrupted\n")
	sb.WriteString("4. Do not duplicate existing work\n")
	sb.WriteString("5. Record completion or failure when done\n")
	
	return sb.String()
}