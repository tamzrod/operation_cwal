package v3

import (
	"os"
	"context"
	"path/filepath"
	"testing"
)

// TestBootstrap_NextTaskInPacket validates that the READY packet includes the
// next authorized objective from queued objectives.
func TestBootstrap_NextTaskInPacket(t *testing.T) {
	root := t.TempDir()
	writeContextFixture(t, root, "R1")
	t.Chdir(root)

	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: R1
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- R2 OpenCode API adapter
- R3 Independent watchdog and loop detection
`
	// Eligible selector requires a concrete promoted task record on disk.
	if err := os.WriteFile(filepath.Join(root, "workflow", "v3", "tasks", "R2.md"), []byte("# R2\nStatus: IN_PROGRESS\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatalf("write R2 task: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "workflow", "v3", "tasks", "R3.md"), []byte("# R3\nStatus: IN_PROGRESS\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatalf("write R3 task: %v", err)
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
	
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", statePath)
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

	// Debug output
	t.Logf("Packet Status: %s", packet.Status)
	t.Logf("Packet Reason: %s", packet.Reason)
	t.Logf("Packet CurrentTask: %s", packet.CurrentTask)
	t.Logf("Packet NextTask: %s", packet.NextTask)

	// Verify the packet includes next task
	if packet.NextTask == "" {
		t.Fatal("expected READY packet to include next task")
	}

	if packet.NextTask != "R2" {
		t.Fatalf("expected R2 as next task, got %q", packet.NextTask)
	}
}

// TestBootstrap_NextTaskEmptyWhenNoQueue validates that the READY packet has
// empty NextTask when no queued objectives exist.
func TestBootstrap_NextTaskEmptyWhenNoQueue(t *testing.T) {
	root := t.TempDir()
	writeContextFixture(t, root, "R1")
	t.Chdir(root)

	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: R1
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
Queue is not execution authority.
`

	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/tamzrod/operation_cwal.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", statePath)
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

	// Verify the packet has empty next task
	if packet.NextTask != "" {
		t.Fatalf("expected empty next task when no queue, got %q", packet.NextTask)
	}
}

// TestBootstrap_NextTaskCurrentExcluded validates that CURRENT task is excluded
// from next-task selection in the READY packet.
func TestBootstrap_NextTaskCurrentExcluded(t *testing.T) {
	root := t.TempDir()
	writeContextFixture(t, root, "R2")
	t.Chdir(root)

	stateContent := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 134

## CURRENT
Task: R2
Status: IN_PROGRESS
Package: V3-P001

## Queued objectives
- R3 Independent watchdog and loop detection
- R4 Context budget and fresh-session recovery
`
	if err := os.WriteFile(filepath.Join(root, "workflow", "v3", "tasks", "R3.md"), []byte("# R3\nStatus: IN_PROGRESS\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatalf("write R3 task: %v", err)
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
	
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	runner.set(stateContent, "cat", statePath)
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

	// Verify CURRENT task (R2) is excluded; should return R3
	if packet.NextTask != "R3" {
		t.Fatalf("expected R3 (excluding current R2), got %q", packet.NextTask)
	}
}