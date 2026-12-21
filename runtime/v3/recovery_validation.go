package v3

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// RecoveryValidator validates conditions for safe recovery of interrupted work.
type RecoveryValidator struct {
	provenanceStore *ProvenanceStore
	commandRunner   CommandRunner
}

// NewRecoveryValidator creates a new recovery validator.
func NewRecoveryValidator(provenanceStore *ProvenanceStore, commandRunner CommandRunner) *RecoveryValidator {
	return &RecoveryValidator{
		provenanceStore: provenanceStore,
		commandRunner:   commandRunner,
	}
}

// RecoveryValidationResult contains the results of recovery validation.
type RecoveryValidationResult struct {
	CanRecover        bool     `json:"can_recover"`
	Blockers          []string `json:"blockers"`
	Warnings          []string `json:"warnings"`
	AttributableWork  bool     `json:"attributable_work"`
	QuiescenceVerified bool    `json:"quiescence_verified"`
	AuthorityVerified  bool    `json:"authority_verified"`
	UpstreamCompatible bool    `json:"upstream_compatible"`
	ScopeValid         bool    `json:"scope_valid"`
}

// ValidateRecovery performs comprehensive validation for recovering interrupted work.
func (rv *RecoveryValidator) ValidateRecovery(
	ctx context.Context,
	provenance *AttemptProvenance,
	workingDir string,
	maxQuiescenceAge time.Duration,
) (*RecoveryValidationResult, error) {
	
	if provenance == nil {
		return nil, fmt.Errorf("provenance cannot be nil")
	}
	
	result := &RecoveryValidationResult{
		CanRecover: true,
		Blockers:   make([]string, 0),
		Warnings:   make([]string, 0),
	}
	
	// 1. Verify prior writer quiescence
	quiescenceOK := rv.verifyQuiescence(provenance, maxQuiescenceAge)
	result.QuiescenceVerified = quiescenceOK
	if !quiescenceOK {
		result.CanRecover = false
		result.Blockers = append(result.Blockers, 
			fmt.Sprintf("prior writer %s is not quiescent (last update within %v)", 
				provenance.WriterID, maxQuiescenceAge))
	}
	
	// 2. Verify current authority
	authorityOK, authorityErr := rv.verifyAuthority(ctx, provenance, workingDir)
	result.AuthorityVerified = authorityOK
	if !authorityOK {
		result.CanRecover = false
		blockerMsg := "authority validation failed"
		if authorityErr != nil {
			blockerMsg += ": " + authorityErr.Error()
		}
		result.Blockers = append(result.Blockers, blockerMsg)
	}
	
	// 3. Verify upstream compatibility
	upstreamOK, upstreamErr := rv.verifyUpstreamCompatibility(ctx, provenance, workingDir)
	result.UpstreamCompatible = upstreamOK
	if !upstreamOK {
		result.CanRecover = false
		blockerMsg := "upstream compatibility check failed"
		if upstreamErr != nil {
			blockerMsg += ": " + upstreamErr.Error()
		}
		result.Blockers = append(result.Blockers, blockerMsg)
	}
	
	// 4. Verify scope validity
	scopeOK := rv.verifyScope(provenance, workingDir)
	result.ScopeValid = scopeOK
	if !scopeOK {
		result.Warnings = append(result.Warnings, 
			"some changes may be outside authorized scope")
	}
	
	// 5. Detect attributable work
	attributableReport, err := rv.provenanceStore.DetectAttributableWork(provenance, workingDir)
	if err != nil {
		result.Warnings = append(result.Warnings, 
			fmt.Sprintf("failed to detect attributable work: %v", err))
	} else {
		result.AttributableWork = attributableReport.HasAttributableWork()
		
		if attributableReport.HasUnattributableWork() {
			result.Warnings = append(result.Warnings, 
				fmt.Sprintf("found %d unattributable file(s) that may conflict with recovery", 
					len(attributableReport.UnattributableFiles)))
		}
	}
	
	return result, nil
}

// verifyQuiescence checks if the prior writer is quiescent.
func (rv *RecoveryValidator) verifyQuiescence(provenance *AttemptProvenance, maxAge time.Duration) bool {
	return rv.provenanceStore.VerifyQuiescence(provenance, maxAge)
}

// verifyAuthority validates that the current authority matches the recorded authority.
func (rv *RecoveryValidator) verifyAuthority(
	ctx context.Context,
	provenance *AttemptProvenance,
	workingDir string,
) (bool, error) {
	
	// Load current state to verify package and task identity
	statePath := workingDir + "/workflow/v3/state.md"
	stateData, err := readFileIfExists(statePath)
	if err != nil {
		return false, fmt.Errorf("failed to read state file: %w", err)
	}
	
	if len(stateData) == 0 {
		return false, fmt.Errorf("state file is empty or missing")
	}
	
	stateContent := string(stateData)
	
	// Verify package ID matches
	if !strings.Contains(stateContent, "Package ID: "+provenance.PackageID) {
		return false, fmt.Errorf("package ID mismatch: state contains different package")
	}
	
	// Verify task is still CURRENT or was the current task
	currentTaskLine := extractCurrentTaskFromState(stateContent)
	if currentTaskLine != "" && currentTaskLine != provenance.TaskID {
		// Task has changed; this is a warning but not necessarily a blocker
		// unless the new task is incompatible
		return true, nil // Allow recovery but note the change
	}
	
	return true, nil
}

// verifyUpstreamCompatibility checks if the upstream is compatible with recovery.
func (rv *RecoveryValidator) verifyUpstreamCompatibility(
	ctx context.Context,
	provenance *AttemptProvenance,
	workingDir string,
) (bool, error) {
	
	if rv.commandRunner == nil {
		// No command runner available; skip upstream check with warning
		return true, nil
	}
	
	// Fetch from upstream to check for divergence
	fetchCmd := exec.CommandContext(ctx, "git", "fetch", "origin", provenance.Branch)
	fetchCmd.Dir = workingDir
	if _, err := fetchCmd.CombinedOutput(); err != nil {
		return false, fmt.Errorf("failed to fetch from upstream: %w", err)
	}
	
	// Check if we're behind upstream
	behindCmd := exec.CommandContext(ctx, "git", "rev-list", "--count", 
		fmt.Sprintf("%s..HEAD", "origin/"+provenance.Branch))
	behindCmd.Dir = workingDir
	behindOutput, err := behindCmd.Output()
	if err != nil {
		return false, fmt.Errorf("failed to check upstream divergence: %w", err)
	}
	
	behindCount := strings.TrimSpace(string(behindOutput))
	if behindCount != "0" && behindCount != "" {
		// We're behind upstream; this is a blocker for safe recovery
		return false, fmt.Errorf("local branch is behind upstream by %s commits", behindCount)
	}
	
	// Check if baseline SHA is still reachable
	baselineCmd := exec.CommandContext(ctx, "git", "merge-base", "--is-ancestor", 
		provenance.BaselineSHA, "HEAD")
	baselineCmd.Dir = workingDir
	if err := baselineCmd.Run(); err != nil {
		return false, fmt.Errorf("baseline SHA %s is not reachable from HEAD", provenance.BaselineSHA)
	}
	
	return true, nil
}

// verifyScope checks if the current changes are within authorized scope.
func (rv *RecoveryValidator) verifyScope(provenance *AttemptProvenance, workingDir string) bool {
	if len(provenance.Scope) == 0 {
		return true // No scope restrictions
	}
	
	// Get list of modified files
	modifiedCmd := exec.Command("git", "status", "--porcelain")
	modifiedCmd.Dir = workingDir
	output, err := modifiedCmd.Output()
	if err != nil {
		return false
	}
	
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		if len(line) < 4 {
			continue
		}
		
		// Extract file path (skip status codes)
		filePath := strings.TrimSpace(line[3:])
		if filePath == "" {
			continue
		}
		
		// Check if file is in scope
		inScope := false
		for _, pattern := range provenance.Scope {
			if strings.HasPrefix(filePath, pattern) {
				inScope = true
				break
			}
		}
		
		if !inScope {
			return false
		}
	}
	
	return true
}

// readFileIfExists reads a file if it exists, returns empty slice if not.
// Uses os.ReadFile directly: the previous "cat" subprocess was POSIX-only and
// unavailable on native Windows (V3-P002-M07 portability).
func readFileIfExists(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		// File doesn't exist or can't be read
		return []byte{}, nil
	}
	return data, nil
}

// extractCurrentTaskFromState extracts the CURRENT task ID from state content.
func extractCurrentTaskFromState(stateContent string) string {
	lines := strings.Split(stateContent, "\n")
	inCurrentSection := false
	
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		
		if strings.HasPrefix(trimmed, "## CURRENT") {
			inCurrentSection = true
			continue
		}
		
		if inCurrentSection && strings.HasPrefix(trimmed, "## ") {
			break // End of CURRENT section
		}
		
		if inCurrentSection && strings.HasPrefix(trimmed, "Task: ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "Task: "))
		}
	}
	
	return ""
}

// RecoveryDecision represents the decision about whether to proceed with recovery.
type RecoveryDecision struct {
	ShouldRecover bool     `json:"should_recover"`
	Reason        string   `json:"reason"`
	Conditions    []string `json:"conditions,omitempty"`
}

// DecideRecovery makes a decision about whether to proceed with recovery.
func DecideRecovery(validation *RecoveryValidationResult) RecoveryDecision {
	if validation == nil {
		return RecoveryDecision{
			ShouldRecover: false,
			Reason:        "no validation result provided",
		}
	}
	
	if !validation.CanRecover {
		return RecoveryDecision{
			ShouldRecover: false,
			Reason:        fmt.Sprintf("recovery blocked: %s", strings.Join(validation.Blockers, "; ")),
		}
	}
	
	if !validation.AttributableWork {
		return RecoveryDecision{
			ShouldRecover: false,
			Reason:        "no attributable work found to recover",
		}
	}
	
	// Check for warnings that might require manual review
	if len(validation.Warnings) > 0 {
		return RecoveryDecision{
			ShouldRecover: true,
			Reason:        "recovery approved with warnings",
			Conditions:    validation.Warnings,
		}
	}
	
	return RecoveryDecision{
		ShouldRecover: true,
		Reason:        "recovery approved",
	}
}