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

	// Create required on-disk context references (bootstrap validates these from root).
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
	writeContextFixture(t, root, "TEST-TASK-1")
	t.Chdir(root)
	// Override state on disk with queued objectives for this test.
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	if err := os.WriteFile(statePath, []byte(stateContent), 0644); err != nil {
		t.Fatalf("write state: %v", err)
	}
	// Concrete eligible task record.
	taskRecordPath := filepath.Join(root, "workflow", "v3", "tasks", "CONCRETE-TASK.md")
	if err := os.WriteFile(taskRecordPath, []byte("# Concrete Task\nStatus: IN_PROGRESS\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatalf("write task record: %v", err)
	}

	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/tamzrod/operation_cwal.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	runner.set(stateContent, "cat", statePath)
	runner.set("fixture-baseline-sha\n", "git", "rev-parse", "HEAD")

	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		WriterID:        "test-writer",
		AttemptID:       "test-attempt-selector-1",
	}

	packet, err := bootstrapWithRunner(context.Background(), config, runner)
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	if packet.Status != "READY" {
		t.Fatalf("status=%q reason=%q", packet.Status, packet.Reason)
	}

	// With EligibleTaskSelector: should select CONCRETE-TASK (has task record)
	// With NextTaskSelector: would incorrectly select R1 (roadmap label)
	if packet.NextTask == "R1" {
		t.Errorf("bootstrap selected roadmap label 'R1' instead of concrete task; EligibleTaskSelector not used")
	}
	if packet.NextTask != "CONCRETE-TASK" {
		t.Fatalf("NextTask = %q, want CONCRETE-TASK", packet.NextTask)
	}
}

// TestBootstrapDoesNotReplayCurrentTask verifies that bootstrap does not select
// the current task as the next task.
func TestBootstrapDoesNotReplayCurrentTask(t *testing.T) {
	root := t.TempDir()

	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 100

## CURRENT
Task: CURRENT-TASK

## Queued objectives
- CURRENT-TASK Is the current task
`
	writeContextFixture(t, root, "CURRENT-TASK")
	t.Chdir(root)
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	if err := os.WriteFile(statePath, []byte(stateContent), 0644); err != nil {
		t.Fatalf("write state: %v", err)
	}
	// A task record exists for the current task, but it must not be selected as next.
	taskRecordPath := filepath.Join(root, "workflow", "v3", "tasks", "CURRENT-TASK.md")
	if err := os.WriteFile(taskRecordPath, []byte("# Current Task\nStatus: IN_PROGRESS\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatalf("write task record: %v", err)
	}

	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/tamzrod/operation_cwal.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	runner.set(stateContent, "cat", statePath)
	runner.set("fixture-baseline-sha\n", "git", "rev-parse", "HEAD")

	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		WriterID:        "test-writer",
		AttemptID:       "test-attempt-current-1",
	}

	packet, err := bootstrapWithRunner(context.Background(), config, runner)
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	if packet.Status != "READY" {
		t.Fatalf("status=%q reason=%q", packet.Status, packet.Reason)
	}

	// Should not select the current task as next task
	if packet.NextTask == "CURRENT-TASK" {
		t.Errorf("bootstrap selected current task as next task; should skip it")
	}
}
// TestBootstrapSkipsCompletedTaskSelectsNextEligible exercises completion-to-next-task
// selection in a disposable fixture: a completed concrete task is skipped and the next
// eligible concrete task is selected.
func TestBootstrapSkipsCompletedTaskSelectsNextEligible(t *testing.T) {
	root := t.TempDir()

	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 100

## CURRENT
Task: CURRENT-TASK

## Queued objectives
- DONE-TASK Completed task
- NEXT-TASK Eligible next task
`
	writeContextFixture(t, root, "CURRENT-TASK")
	t.Chdir(root)
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	if err := os.WriteFile(statePath, []byte(stateContent), 0644); err != nil {
		t.Fatalf("write state: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "workflow", "v3", "tasks", "CURRENT-TASK.md"), []byte("# Current Task\nStatus: IN_PROGRESS\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatalf("write current task: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "workflow", "v3", "tasks", "DONE-TASK.md"), []byte("# Done\nStatus: COMPLETED\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatalf("write done task: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "workflow", "v3", "tasks", "NEXT-TASK.md"), []byte("# Next\nStatus: IN_PROGRESS\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatalf("write next task: %v", err)
	}

	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/tamzrod/operation_cwal.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	runner.set(stateContent, "cat", statePath)
	runner.set("fixture-baseline-sha\n", "git", "rev-parse", "HEAD")

	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		WriterID:        "test-writer",
		AttemptID:       "test-attempt-completion-1",
	}

	packet, err := bootstrapWithRunner(context.Background(), config, runner)
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	if packet.Status != "READY" {
		t.Fatalf("status=%q reason=%q", packet.Status, packet.Reason)
	}
	if packet.NextTask != "NEXT-TASK" {
		t.Fatalf("NextTask=%q, want NEXT-TASK (completed task must be skipped)", packet.NextTask)
	}
}
