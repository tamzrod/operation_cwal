package v3

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestBootstrap_RepositoryRootResolution validates that bootstrap resolves the
// repository root once and uses it for all state, task, provenance and context
// paths, regardless of the current working directory.
func TestBootstrap_RepositoryRootResolution(t *testing.T) {
	// Create a temporary fixture repository structure
	tmpDir := t.TempDir()
	
	// Create workflow/v3 directory structure
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	if err := os.MkdirAll(workflowDir, 0755); err != nil {
		t.Fatalf("failed to create workflow directory: %v", err)
	}
	
	// Create state.md with valid content
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 135

## CURRENT
Task: V3-P001-TEST-TASK
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
Queue is not execution authority.
`
	statePath := filepath.Join(workflowDir, "state.md")
	if err := os.WriteFile(statePath, []byte(stateContent), 0644); err != nil {
		t.Fatalf("failed to write state file: %v", err)
	}
	
	// Create tasks directory and task record
	tasksDir := filepath.Join(workflowDir, "tasks")
	if err := os.MkdirAll(tasksDir, 0755); err != nil {
		t.Fatalf("failed to create tasks directory: %v", err)
	}
	
	taskContent := "# Test Task\nPackage: V3-P001\nStatus: IN_PROGRESS\n\nObjective: test repository root resolution.\n"
	taskPath := filepath.Join(tasksDir, "V3-P001-TEST-TASK.md")
	if err := os.WriteFile(taskPath, []byte(taskContent), 0644); err != nil {
		t.Fatalf("failed to write task file: %v", err)
	}
	
	// Create planning directory and roadmap
	planningDir := filepath.Join(tmpDir, "planning")
	if err := os.MkdirAll(planningDir, 0755); err != nil {
		t.Fatalf("failed to create planning directory: %v", err)
	}
	
	roadmapContent := "# V3 Runtime-First Roadmap\n\nActive roadmap.\n"
	roadmapPath := filepath.Join(planningDir, "V3-RUNTIME-FIRST-ROADMAP.md")
	if err := os.WriteFile(roadmapPath, []byte(roadmapContent), 0644); err != nil {
		t.Fatalf("failed to write roadmap file: %v", err)
	}
	
	// Create a nested subdirectory to test from
	nestedDir := filepath.Join(tmpDir, "runtime", "v3")
	if err := os.MkdirAll(nestedDir, 0755); err != nil {
		t.Fatalf("failed to create nested directory: %v", err)
	}
	
	// Save original working directory and restore after test
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current directory: %v", err)
	}
	defer func() {
		if err := os.Chdir(originalDir); err != nil {
			t.Fatalf("failed to restore working directory: %v", err)
		}
	}()
	
	// Change to nested directory
	if err := os.Chdir(nestedDir); err != nil {
		t.Fatalf("failed to change to nested directory: %v", err)
	}
	
	// Create a mock runner that resolves repository root from the fixture
	runner := newFixtureBootstrapRunner()
	runner.set(tmpDir+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/tamzrod/operation_cwal.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	
	// The state file should be read from the repository root, not current directory
	stateFilePath := filepath.Join(tmpDir, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", stateFilePath)
	runner.set("abc123def456\n", "git", "rev-parse", "HEAD")
	
	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "test-session",
		WriterID:        "test-writer",
		AttemptID:       "test-attempt",
	}
	
	ctx := context.Background()
	packet, err := bootstrapWithRunner(ctx, config, runner)
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	
	// Verify the packet was assembled successfully
	if packet.Status != "READY" {
		t.Fatalf("expected READY status, got %s: %s", packet.Status, packet.Reason)
	}
	
	if packet.CurrentTask != "V3-P001-TEST-TASK" {
		t.Fatalf("expected current task V3-P001-TEST-TASK, got %q", packet.CurrentTask)
	}
	
	// Verify context payload contains the expected references
	payload := packet.ContextPayload
	if _, ok := payload["state_file"]; !ok {
		t.Fatal("context payload missing state_file reference")
	}
	
	if _, ok := payload["task_record"]; !ok {
		t.Fatal("context payload missing task_record reference")
	}
	
	if _, ok := payload["roadmap"]; !ok {
		t.Fatal("context payload missing roadmap reference")
	}
}

// TestBootstrap_RepositoryRootFromNestedCwd validates that bootstrap works
// correctly when invoked from a nested directory within the repository.
func TestBootstrap_RepositoryRootFromNestedCwd(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create full repository structure
	workflowDir := filepath.Join(tmpDir, "workflow", "v3")
	tasksDir := filepath.Join(workflowDir, "tasks")
	planningDir := filepath.Join(tmpDir, "planning")
	
	for _, dir := range []string{workflowDir, tasksDir, planningDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("failed to create directory %s: %v", dir, err)
		}
	}
	
	// Create required files
	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 135

## CURRENT
Task: V3-P001-NESTED-TASK
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
Queue is not execution authority.
`
	os.WriteFile(filepath.Join(workflowDir, "state.md"), []byte(stateContent), 0644)
	os.WriteFile(filepath.Join(tasksDir, "V3-P001-NESTED-TASK.md"), []byte("# Nested Task\nPackage: V3-P001\nStatus: IN_PROGRESS\n"), 0644)
	os.WriteFile(filepath.Join(planningDir, "V3-RUNTIME-FIRST-ROADMAP.md"), []byte("# Roadmap\n"), 0644)
	
	// Create deeply nested directory
	deepNested := filepath.Join(tmpDir, "runtime", "v3", "internal")
	if err := os.MkdirAll(deepNested, 0755); err != nil {
		t.Fatalf("failed to create deep nested directory: %v", err)
	}
	
	// Save and restore working directory
	originalDir, _ := os.Getwd()
	defer os.Chdir(originalDir)
	
	// Change to deeply nested directory
	if err := os.Chdir(deepNested); err != nil {
		t.Fatalf("failed to change to deep nested directory: %v", err)
	}
	
	runner := newFixtureBootstrapRunner()
	runner.set(tmpDir+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/tamzrod/operation_cwal.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	
	statePath := filepath.Join(tmpDir, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", statePath)
	runner.set("def456abc789\n", "git", "rev-parse", "HEAD")
	
	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "test-session",
		WriterID:        "test-writer",
		AttemptID:       "test-attempt",
	}
	
	ctx := context.Background()
	packet, err := bootstrapWithRunner(ctx, config, runner)
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	
	if packet.Status != "READY" {
		t.Fatalf("expected READY status from nested cwd, got %s: %s", packet.Status, packet.Reason)
	}
	
	if packet.CurrentTask != "V3-P001-NESTED-TASK" {
		t.Fatalf("expected current task V3-P001-NESTED-TASK, got %q", packet.CurrentTask)
	}
}

// TestBootstrap_MissingStateFileFromNestedCwd validates that bootstrap fails
// with a clear error when state.md is missing, even from nested directories.
func TestBootstrap_MissingStateFileFromNestedCwd(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create only planning directory (missing workflow/v3/state.md)
	planningDir := filepath.Join(tmpDir, "planning")
	os.MkdirAll(planningDir, 0755)
	os.WriteFile(filepath.Join(planningDir, "V3-RUNTIME-FIRST-ROADMAP.md"), []byte("# Roadmap\n"), 0644)
	
	// Create nested directory
	nestedDir := filepath.Join(tmpDir, "runtime", "v3")
	os.MkdirAll(nestedDir, 0755)
	
	originalDir, _ := os.Getwd()
	defer os.Chdir(originalDir)
	
	if err := os.Chdir(nestedDir); err != nil {
		t.Fatalf("failed to change to nested directory: %v", err)
	}
	
	runner := newFixtureBootstrapRunner()
	runner.set(tmpDir+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/tamzrod/operation_cwal.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	
	// Simulate missing state file
	statePath := filepath.Join(tmpDir, "workflow", "v3", "state.md")
	runner.setErr(fmt.Errorf("cat %s: no such file or directory", statePath), "cat", statePath)
	
	config := &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		SessionID:       "test-session",
		WriterID:        "test-writer",
		AttemptID:       "test-attempt",
	}
	
	ctx := context.Background()
	packet, err := bootstrapWithRunner(ctx, config, runner)
	if err != nil {
		t.Fatalf("bootstrap returned error: %v", err)
	}
	
	// Should be BLOCKED with clear reason about missing state file
	if packet.Status != "BLOCKED" {
		t.Fatalf("expected BLOCKED status for missing state file, got %s", packet.Status)
	}
	
	if packet.Reason == "" {
		t.Fatal("expected non-empty reason for blocked status")
	}
}