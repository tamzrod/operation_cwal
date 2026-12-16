package v3

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureBootstrapTask = "V3-P001-R6-FIXTURE"

// fixtureBootstrapRunner is a deterministic command source for the production
// bootstrap path. Commands are keyed by name followed by arguments.
type fixtureBootstrapRunner struct {
	results map[string]fixtureBootstrapResult
}

type fixtureBootstrapResult struct {
	output string
	err    error
}

func newFixtureBootstrapRunner() *fixtureBootstrapRunner {
	return &fixtureBootstrapRunner{results: make(map[string]fixtureBootstrapResult)}
}

func (r *fixtureBootstrapRunner) set(output string, name string, args ...string) {
	r.results[name+" "+strings.Join(args, " ")] = fixtureBootstrapResult{output: output}
}

func (r *fixtureBootstrapRunner) setErr(err error, name string, args ...string) {
	r.results[name+" "+strings.Join(args, " ")] = fixtureBootstrapResult{err: err}
}

func (r *fixtureBootstrapRunner) Run(name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	result, ok := r.results[key]
	if !ok {
		return nil, fmt.Errorf("unexpected command: %s", key)
	}
	return []byte(result.output), result.err
}

func fixtureBootstrapState(packageID, authority, task string) string {
	return fmt.Sprintf(`# CWAL V2 State
Version: 2
Package ID: %s
Execution: %s
Checkpoint: 96
## CURRENT
Task: %s
Status: IN_PROGRESS
Package: V3-P001
`, packageID, authority, task)
}

func fixtureBootstrapConfig() *BootstrapConfig {
	return &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal", 
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		// Empty session keeps telemetry unavailable deterministically; the
		// budget path must remain non-blocking and explicit UNKNOWN.
		SessionID: "",
		// ARMED_AUTONOMOUS requires attempt registration fields
		AttemptID: "fixture-attempt-001",
		WriterID:  "fixture-writer-001",
	}
}

// newReadyBootstrapFixture builds a clean synchronized fixture rooted in a
// temporary directory containing the bounded context references.
func newReadyBootstrapFixture(t *testing.T) (*fixtureBootstrapRunner, string) {
	t.Helper()

	root := t.TempDir()
	writeContextFixture(t, root, fixtureBootstrapTask)
	t.Chdir(root)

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
	runner.set(fixtureBootstrapState("V3-P001", "ARMED_AUTONOMOUS", fixtureBootstrapTask), "cat", statePath)
	// Baseline SHA for attempt registration
	runner.set("fixture-baseline-sha-12345\n", "git", "rev-parse", "HEAD")

	return runner, root
}

func TestBootstrapFixtureProductionReady(t *testing.T) {
	runner, _ := newReadyBootstrapFixture(t)

	packet, err := bootstrapWithRunner(context.Background(), fixtureBootstrapConfig(), runner)
	if err != nil {
		t.Fatalf("bootstrapWithRunner failed: %v", err)
	}
	if packet.Status != "READY" {
		t.Fatalf("status = %q, reason = %q", packet.Status, packet.Reason)
	}
	if packet.Repository != "tamzrod/operation_cwal" {
		t.Errorf("repository = %q", packet.Repository)
	}
	if packet.Branch != "v3-preparation" {
		t.Errorf("branch = %q", packet.Branch)
	}
	if packet.Upstream != "origin/v3-preparation" {
		t.Errorf("upstream = %q", packet.Upstream)
	}
	if packet.Checkpoint != 96 {
		t.Errorf("checkpoint = %d", packet.Checkpoint)
	}
	if packet.CurrentTask != fixtureBootstrapTask {
		t.Errorf("current task = %q", packet.CurrentTask)
	}
	if packet.Authority != "ARMED_AUTONOMOUS" {
		t.Errorf("authority = %q", packet.Authority)
	}
	if len(packet.ContextPayload) == 0 {
		t.Error("context payload is empty")
	}
	if packet.ProjectBudget.TargetTokens != 20000 || packet.ProjectBudget.WarningTokens != 16000 {
		t.Errorf("project budget targets not carried from config: %+v", packet.ProjectBudget)
	}
	if packet.ProjectBudget.Status != "UNKNOWN" || packet.ProjectBudget.CurrentUsage != UnknownUsage {
		t.Errorf("unavailable telemetry must be explicit UNKNOWN: %+v", packet.ProjectBudget)
	}
	if packet.PhysicalCapacity.Status != "UNKNOWN" || packet.PhysicalCapacity.AvailableForUse != UnknownUsage {
		t.Errorf("unverified capacity must be explicit UNKNOWN: %+v", packet.PhysicalCapacity)
	}
}

func TestBootstrapFixtureProductionBlocked(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(*fixtureBootstrapRunner, string)
		wantReason string
	}{
		{
			name: "dirty working tree",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				r.set(" M runtime/v3/bootstrap.go\n", "git", "status", "--short")
			},
			wantReason: "working tree is dirty",
		},
		{
			name: "diverged upstream",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				r.set("1\t2\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
			},
			wantReason: "branch has diverged",
		},
		{
			name: "reconciliation unavailable",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				r.setErr(fmt.Errorf("bad revision"), "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
			},
			wantReason: "failed to compare with upstream",
		},
		{
			name: "missing repository",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				r.setErr(fmt.Errorf("not a git repository"), "git", "config", "--get", "remote.origin.url")
			},
			wantReason: "failed to resolve repository identity",
		},
		{
			name: "unresolvable configured upstream",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				r.setErr(fmt.Errorf("no upstream"), "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
			},
			wantReason: "failed to resolve configured upstream",
		},
		{
			name: "branch mismatch",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				r.set("main\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
			},
			wantReason: "unexpected branch",
		},
		{
			name: "missing state file",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				statePath := filepath.Join(root, "workflow", "v3", "state.md")
				r.setErr(fmt.Errorf("no such file"), "cat", statePath)
			},
			wantReason: "failed to read state file",
		},
		{
			name: "package mismatch",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				statePath := filepath.Join(root, "workflow", "v3", "state.md")
				r.set(fixtureBootstrapState("V3-OTHER", "ARMED_AUTONOMOUS", fixtureBootstrapTask), "cat", statePath)
			},
			wantReason: "unexpected state package ID",
		},
		{
			name: "missing current task",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				statePath := filepath.Join(root, "workflow", "v3", "state.md")
				r.set("# CWAL V3 State\nPackage ID: V3-P001\nExecution: ARMED_AUTONOMOUS\n", "cat", statePath)
			},
			wantReason: "no CURRENT task found",
		},
		{
			name: "unknown authority",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				statePath := filepath.Join(root, "workflow", "v3", "state.md")
				r.set(fixtureBootstrapState("V3-P001", "INVALID", fixtureBootstrapTask), "cat", statePath)
			},
			wantReason: "authority unknown or invalid",
		},
		{
			name: "insufficient authority",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				statePath := filepath.Join(root, "workflow", "v3", "state.md")
				r.set(fixtureBootstrapState("V3-P001", "READ_ONLY", fixtureBootstrapTask), "cat", statePath)
			},
			wantReason: "insufficient authority",
		},
		{
			name: "missing context reference",
			mutate: func(r *fixtureBootstrapRunner, root string) {
				statePath := filepath.Join(root, "workflow", "v3", "state.md")
				r.set(fixtureBootstrapState("V3-P001", "ARMED_AUTONOMOUS", "V3-P001-MISSING-TASK"), "cat", statePath)
			},
			wantReason: "missing required context reference",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner, root := newReadyBootstrapFixture(t)
			tt.mutate(runner, root)

			packet, err := bootstrapWithRunner(context.Background(), fixtureBootstrapConfig(), runner)
			if err != nil {
				t.Fatalf("bootstrapWithRunner failed: %v", err)
			}
			if packet.Status != "BLOCKED" {
				t.Fatalf("status = %q, want BLOCKED", packet.Status)
			}
			if !strings.Contains(packet.Reason, tt.wantReason) {
				t.Errorf("reason %q does not contain %q", packet.Reason, tt.wantReason)
			}
		})
	}
}
