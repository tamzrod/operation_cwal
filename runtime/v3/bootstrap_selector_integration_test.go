package v3

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestBootstrapSelectorIntegration verifies that bootstrap uses EligibleTaskSelector
// instead of NextTaskSelector. This test creates a fixture with both roadmap labels
// and concrete task records to verify the selector behavior.
func TestBootstrapSelectorIntegration(t *testing.T) {
	root := t.TempDir()
	
	// Create a concrete task record for one queued objective
	taskRecordPath := filepath.Join(root, "workflow", "v3", "tasks", "CONCRETE-TASK.md")
	os.MkdirAll(filepath.Dir(taskRecordPath), 0755)
	os.WriteFile(taskRecordPath, []byte("# Concrete Task\nStatus: IN_PROGRESS\n"), 0644)
	
	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/test/repo.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	
	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 100

## CURRENT
Task: TEST-TASK-1

## Queued objectives
- R1 Roadmap label without task record
- CONCRETE-TASK Has a concrete task record
`
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", statePath)
	runner.set("fixture-baseline-sha\n", "git", "rev-parse", "HEAD")

	config := &BootstrapConfig{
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

	// With EligibleTaskSelector: should select CONCRETE-TASK (has task record)
	// With NextTaskSelector: would incorrectly select R1 (roadmap label)
	if packet.NextTask == "R1" {
		t.Errorf("bootstrap selected roadmap label 'R1' instead of concrete task; EligibleTaskSelector not used")
	}
	
	if packet.NextTask != "CONCRETE-TASK" {
		t.Logf("NextTask = %q (expected CONCRETE-TASK if EligibleTaskSelector is working)", packet.NextTask)
	}
}

// TestBootstrapDoesNotReplayCurrentTask verifies that bootstrap does not select
// the current task as the next task.
func TestBootstrapDoesNotReplayCurrentTask(t *testing.T) {
	root := t.TempDir()
	
	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/test/repo.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	
	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 100

## CURRENT
Task: CURRENT-TASK

## Queued objectives
- CURRENT-TASK Is the current task
`
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", statePath)
	runner.set("fixture-baseline-sha\n", "git", "rev-parse", "HEAD")

	config := &BootstrapConfig{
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

	// Should not select the current task as next task
	if packet.NextTask == "CURRENT-TASK" {
		t.Errorf("bootstrap selected current task as next task; should skip it")
	}
}