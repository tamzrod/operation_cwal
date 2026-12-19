package v3

// L02 matched controls for the CURRENT status vocabulary defect (L01-F2,
// reproduced at CP197 baseline c50aafa and re-confirmed at 3152df6):
// governance declared Status: TASK_IN_PROGRESS in the CURRENT section while
// the runtime executable vocabulary is {PROMOTED, IN_PROGRESS}
// (eligible_task_selector.go). The frozen selector test
// TestEligibleTaskSelector_UnpromotedExcluded deliberately pins
// TASK_IN_PROGRESS as non-executable at record level, so the defect was
// corrected on the governance side: CURRENT declares IN_PROGRESS while the
// package-level status keeps TASK_IN_PROGRESS (V2 vocabulary; MT10 fixture
// pattern). These controls assert the exact bootstrap outcome for each
// vocabulary instead of accepting READY or BLOCKED unconditionally
// (L01-F1 weakness in TestBootstrapCleanSynchronizedState).

import (
	"context"
	"os"
	"strings"
	"testing"
)

func l02StatusState(currentStatus string) string {
	return `# CWAL V3 State
Version: 3
Package ID: V3-P001
Status: TASK_IN_PROGRESS
Execution: ARMED_AUTONOMOUS
Checkpoint: 200
Target repository: tamzrod/operation_cwal
Branch: v3-preparation
Trusted upstream: origin/v3-preparation
Authority: CP59 owner clarification
## CURRENT
Task: L02-TASK
Status: ` + currentStatus + `
Task record: workflow/v3/tasks/L02-TASK.md
Next action: execute registered L02 attempt 1
## Queued objectives
- L02-SUCCESSOR bounded successor
`
}

// l02StatusFixtureRepo builds a clean repository on v3-preparation with an
// up-to-date bare origin whose URL resolves to tamzrod/operation_cwal, so the
// trusted-target check passes without touching the host checkout.
func l02StatusFixtureRepo(t *testing.T, currentStatus string) string {
	t.Helper()
	base := t.TempDir()
	root := base + "/repo"
	remote := base + "/tamzrod/operation_cwal.git"

	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	mt10RunGit(t, base, "init", "--bare", remote)
	mt10RunGit(t, base, "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/v3-preparation")
	mt10RunGit(t, root, "init")
	mt10RunGit(t, root, "checkout", "-b", "v3-preparation")
	mt10RunGit(t, root, "config", "user.email", "l02@example.com")
	mt10RunGit(t, root, "config", "user.name", "L02")
	mt10RunGit(t, root, "remote", "add", "origin", remote)

	mt10WriteFile(t, root, ".gitignore", ".cwal/\n")
	mt10WriteFile(t, root, "workflow/v3/state.md", l02StatusState(currentStatus))
	mt10WriteFile(t, root, "workflow/v3/tasks/L02-TASK.md", "# L02 task record\nPackage: V3-P001\n")
	mt10WriteFile(t, root, "planning/V3-RUNTIME-FIRST-ROADMAP.md", "# runtime-first roadmap\n")
	mt10WriteFile(t, root, "runtime/v3/impl.go", "package v3\n")
	mt10RunGit(t, root, "add", "-A")
	mt10RunGit(t, root, "commit", "-m", "l02 fixture baseline")
	mt10RunGit(t, root, "push", "-u", "origin", "v3-preparation")
	return root
}

func l02BootstrapConfig() *BootstrapConfig {
	return &BootstrapConfig{
		PackageID:         "V3-P001",
		Branch:            "v3-preparation",
		TrustedRepository: "tamzrod/operation_cwal",
		TrustedUpstream:   "origin/v3-preparation",
		TargetTokens:      20000,
		WarningTokens:     16000,
		SessionID:         "l02-status-vocabulary",
		WriterID:          "l02-writer",
		AttemptID:         "V3-ROAD-002-L02-FIXTURE",
	}
}

// TestBootstrapCurrentStatusVocabulary_MatchedControls reproduces L01-F2 with
// a single-variable control pair: identical otherwise-valid fixtures differing
// only in the CURRENT status declaration. TASK_IN_PROGRESS blocks CURRENT as
// ineligible; IN_PROGRESS resolves READY with the correct CURRENT task.
func TestBootstrapCurrentStatusVocabulary_MatchedControls(t *testing.T) {
	// Control A: governance vocabulary TASK_IN_PROGRESS is not executable.
	rootA := l02StatusFixtureRepo(t, "TASK_IN_PROGRESS")
	t.Chdir(rootA)
	packetA, err := Bootstrap(context.Background(), l02BootstrapConfig())
	if err != nil {
		t.Fatalf("Bootstrap control A failed: %v", err)
	}
	if packetA.Status != "BLOCKED" {
		t.Fatalf("control A: expected BLOCKED for CURRENT status TASK_IN_PROGRESS, got %q (reason %q)", packetA.Status, packetA.Reason)
	}
	if !strings.Contains(packetA.Reason, "ineligible CURRENT L02-TASK") || !strings.Contains(packetA.Reason, "TASK_IN_PROGRESS") {
		t.Fatalf("control A: unexpected blocker reason %q", packetA.Reason)
	}

	// Control B: matched control, only the CURRENT status differs.
	rootB := l02StatusFixtureRepo(t, "IN_PROGRESS")
	t.Chdir(rootB)
	packetB, err := Bootstrap(context.Background(), l02BootstrapConfig())
	if err != nil {
		t.Fatalf("Bootstrap control B failed: %v", err)
	}
	if packetB.Status != "READY" {
		t.Fatalf("control B: expected READY for CURRENT status IN_PROGRESS, got %q (reason %q)", packetB.Status, packetB.Reason)
	}
	if packetB.CurrentTask != "L02-TASK" {
		t.Fatalf("control B: expected CURRENT L02-TASK, got %q", packetB.CurrentTask)
	}
	if packetB.Checkpoint != 200 {
		t.Fatalf("control B: expected checkpoint 200, got %d", packetB.Checkpoint)
	}
}

// TestBootstrapCurrentStatusVocabulary_NextTaskTransition verifies the
// next-task transition on the corrected CURRENT path: with an executable
// concrete successor record queued, bootstrap resolves it as NextTask.
func TestBootstrapCurrentStatusVocabulary_NextTaskTransition(t *testing.T) {
	root := l02StatusFixtureRepo(t, "IN_PROGRESS")
	mt10WriteFile(t, root, "workflow/v3/tasks/L02-SUCCESSOR.md", "# L02 successor\nPackage: V3-P001\nStatus: IN_PROGRESS\n")
	mt10RunGit(t, root, "add", "-A")
	mt10RunGit(t, root, "commit", "-m", "l02 successor record")
	mt10RunGit(t, root, "push", "origin", "v3-preparation")

	t.Chdir(root)
	packet, err := Bootstrap(context.Background(), l02BootstrapConfig())
	if err != nil {
		t.Fatalf("Bootstrap transition failed: %v", err)
	}
	if packet.Status != "READY" {
		t.Fatalf("expected READY, got %q (reason %q)", packet.Status, packet.Reason)
	}
	if packet.NextTask != "L02-SUCCESSOR" {
		t.Fatalf("expected next task L02-SUCCESSOR, got %q", packet.NextTask)
	}
}