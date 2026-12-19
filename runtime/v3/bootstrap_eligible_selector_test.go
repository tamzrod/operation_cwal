package v3

import (
	"context"
	"path/filepath"
	"testing"
)

// TestBootstrapUsesEligibleTaskSelector reproduces defect #1: Bootstrap still uses
// NextTaskSelector instead of EligibleTaskSelector. The eligible selector requires
// concrete promoted task records, not just roadmap labels.
func TestBootstrapUsesEligibleTaskSelector(t *testing.T) {
	// Create a fixture with queued objectives that are roadmap labels without
	// concrete task records. The eligible selector should reject these; the
	// current NextTaskSelector would incorrectly select them.
	root := t.TempDir()
	
	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/test/repo.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	
	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 100

## CURRENT
Task: TEST-TASK-1

## Queued objectives
- R1 Deterministic task state and authority
- R2 OpenCode API adapter
`
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", statePath)
	runner.set("fixture-baseline-sha\n", "git", "rev-parse", "HEAD")

	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		WriterID:        "test-writer",
		AttemptID:       "test-attempt-1",
	}

	packet, err := bootstrapWithRunner(context.Background(), config, runner)
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}

	// The eligible selector should reject roadmap labels without task records.
	// If NextTaskSelector is used, it would incorrectly select "R1" or "R2".
	// Expected: NextTask should be empty because no concrete task records exist.
	if packet.NextTask != "" {
		t.Errorf("expected empty NextTask for roadmap labels without task records, got %q", packet.NextTask)
	}
}

// TestBootstrapEligibleSelectorRejectsCompletedTasks reproduces defect #1:
// Bootstrap should not replay completed tasks.
func TestBootstrapEligibleSelectorRejectsCompletedTasks(t *testing.T) {
	root := t.TempDir()
	
	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/test/repo.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	
	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 100

## CURRENT
Task: TEST-TASK-1

## Queued objectives
- COMPLETED-TASK
`
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", statePath)
	runner.set("fixture-baseline-sha\n", "git", "rev-parse", "HEAD")

	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		WriterID:        "test-writer",
		AttemptID:       "test-attempt-1",
	}

	packet, err := bootstrapWithRunner(context.Background(), config, runner)
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}

	// Completed tasks should not be selected.
	if packet.NextTask == "COMPLETED-TASK" {
		t.Errorf("completed task should not be selected as next task")
	}
}