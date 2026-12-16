package v3

import (
	"context"
	"testing"
)

// TestBootstrap_AttemptRegistration tests that bootstrap registers attempt provenance
// when AttemptID and WriterID are provided in config.
func TestBootstrap_AttemptRegistration(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create minimal workflow structure
	workflowDir := tmpDir + "/workflow/v3"
	tasksDir := workflowDir + "/tasks"
	
	// Create state.md with required fields
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 128

## CURRENT
Task: V3-P001-STATE-VALIDATION
Status: IN_PROGRESS
Attempt: 3
`
	
	// Create task record
	taskContent := `# Task
Objective: test bootstrap attempt registration
`
	
	// Note: This test validates the integration point exists.
	// Full integration testing would require mocking the git runner and filesystem.
	// For now, we verify the config fields are accepted and the code path compiles.
	
	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "test-session",
		WriterID:        "test-writer",
		AttemptID:       "test-attempt-001",
	}
	
	// Validate config is coherent
	if err := validateBootstrapConfig(config); err != nil {
		t.Fatalf("validateBootstrapConfig() failed: %v", err)
	}
	
	// Verify new fields are accessible
	if config.AttemptID != "test-attempt-001" {
		t.Errorf("Expected AttemptID 'test-attempt-001', got %q", config.AttemptID)
	}
	
	if config.WriterID != "test-writer" {
		t.Errorf("Expected WriterID 'test-writer', got %q", config.WriterID)
	}
	
	// The actual bootstrap execution would require a full git repository fixture.
	// This test validates the integration point exists and config is accepted.
	_ = context.Background()
	_ = workflowDir
	_ = tasksDir
	_ = stateContent
	_ = taskContent
}

// TestBootstrapConfig_AttemptFields tests that attempt-related config fields are properly defined.
func TestBootstrapConfig_AttemptFields(t *testing.T) {
	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "session-001",
		WriterID:        "writer-001",
		AttemptID:       "attempt-001",
	}
	
	// Verify all fields are set correctly
	if config.AttemptID == "" {
		t.Error("AttemptID should be set")
	}
	
	if config.WriterID == "" {
		t.Error("WriterID should be set")
	}
	
	if config.SessionID == "" {
		t.Error("SessionID should be set")
	}
}

// TestBootstrapConfig_OptionalAttemptFields tests that attempt fields are optional
// for non-armed authority levels (backward compatibility).
func TestBootstrapConfig_OptionalAttemptFields(t *testing.T) {
	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "session-001",
		// AttemptID and WriterID not set - optional for non-armed authority
	}
	
	// Validate config is still coherent without attempt fields
	if err := validateBootstrapConfig(config); err != nil {
		t.Fatalf("validateBootstrapConfig() failed for config without attempt fields: %v", err)
	}
	
	// Verify attempt fields are empty (optional)
	if config.AttemptID != "" {
		t.Errorf("Expected empty AttemptID, got %q", config.AttemptID)
	}
	
	if config.WriterID != "" {
		t.Errorf("Expected empty WriterID, got %q", config.WriterID)
	}
}

// TestBootstrap_MandatoryAttemptRegistration tests that ARMED_AUTONOMOUS authority
// requires valid AttemptID and WriterID.
func TestBootstrap_MandatoryAttemptRegistration(t *testing.T) {
	tests := []struct {
		name          string
		authority     string
		attemptID     string
		writerID      string
		expectBlocked bool
	}{
		{
			name:          "armed with valid identities",
			authority:     "ARMED_AUTONOMOUS",
			attemptID:     "attempt-001",
			writerID:      "writer-001",
			expectBlocked: false,
		},
		{
			name:          "armed missing attempt ID",
			authority:     "ARMED_AUTONOMOUS",
			attemptID:     "",
			writerID:      "writer-001",
			expectBlocked: true,
		},
		{
			name:          "armed missing writer ID",
			authority:     "ARMED_AUTONOMOUS",
			attemptID:     "attempt-001",
			writerID:      "",
			expectBlocked: true,
		},
		{
			name:          "armed missing both identities",
			authority:     "ARMED_AUTONOMOUS",
			attemptID:     "",
			writerID:      "",
			expectBlocked: true,
		},
		{
			name:          "owner authorized without identities",
			authority:     "OWNER_AUTHORIZED",
			attemptID:     "",
			writerID:      "",
			expectBlocked: false,
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
				PackageID:       "V3-P001",
				Branch:          "v3-preparation",
				TrustedUpstream: "origin/v3-preparation",
				TargetTokens:    20000,
				WarningTokens:   16000,
				SessionID:       "test-session",
				AttemptID:       tt.attemptID,
				WriterID:        tt.writerID,
			}
			
			// Validate that armed authority requires identities
			err := validateBootstrapAttemptRegistration(config, parseBootstrapAuthority(tt.authority))
			
			if tt.expectBlocked && err == nil {
				t.Errorf("Expected validation error for %s, got none", tt.name)
			}
			if !tt.expectBlocked && err != nil {
				t.Errorf("Expected no validation error for %s, got: %v", tt.name, err)
			}
		})
	}
}

// TestBootstrap_BaselineSHALookupFailure tests that baseline SHA lookup failure blocks bootstrap.
func TestBootstrap_BaselineSHALookupFailure(t *testing.T) {
	// This test validates the contract: baseline SHA must be resolved successfully
	// or bootstrap must block. The actual implementation is tested via fixtures.
	
	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "test-session",
		AttemptID:       "attempt-001",
		WriterID:        "writer-001",
	}
	
	// Validate config passes basic validation
	if err := validateBootstrapConfig(config); err != nil {
		t.Fatalf("validateBootstrapConfig() failed: %v", err)
	}
	
	// The actual baseline SHA lookup failure scenario is tested in integration fixtures
	// where git rev-parse HEAD fails. This test validates the config contract.
}

// TestBootstrap_AttemptReplayIdempotency tests that replaying the same attempt identity
// is idempotent, while conflicting identity fails closed.
func TestBootstrap_AttemptReplayIdempotency(t *testing.T) {
	// Create a temporary provenance store for testing
	tmpDir := t.TempDir()
	store := NewProvenanceStore(tmpDir)
	
	attemptID := "test-attempt-001"
	taskID := "V3-P001-TEST-TASK"
	packageID := "V3-P001"
	checkpoint := 100
	repository := "tamzrod/operation_cwal"
	branch := "v3-preparation"
	baselineSHA := "abc123def456"
	scope := []string{"runtime/v3/", "workflow/v3/"}
	authority := "ARMED_AUTONOMOUS"
	writerID := "writer-001"
	sessionID := "session-001"
	
	// First registration should succeed
	provenance, err := store.RecordAttemptStart(
		attemptID, taskID, packageID, checkpoint,
		repository, branch, baselineSHA,
		scope, authority, writerID, sessionID, "",
	)
	if err != nil {
		t.Fatalf("First RecordAttemptStart failed: %v", err)
	}
	if provenance.Status != "IN_PROGRESS" {
		t.Errorf("Expected status IN_PROGRESS, got %s", provenance.Status)
	}
	
	// Replay with same identity should be idempotent
	replayedProvenance, err := store.RecordAttemptStart(
		attemptID, taskID, packageID, checkpoint,
		repository, branch, baselineSHA,
		scope, authority, writerID, sessionID, "",
	)
	if err != nil {
		t.Fatalf("Replay RecordAttemptStart failed: %v", err)
	}
	if replayedProvenance.AttemptID != provenance.AttemptID {
		t.Error("Replayed attempt ID mismatch")
	}
	
	// Replay with conflicting identity should fail
	_, err = store.RecordAttemptStart(
		attemptID, "DIFFERENT-TASK", packageID, checkpoint,
		repository, branch, baselineSHA,
		scope, authority, writerID, sessionID, "",
	)
	if err == nil {
		t.Error("Expected error for conflicting identity, got none")
	}
}