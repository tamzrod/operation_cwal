package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT06 — CLI wiring tests: the controller is hydrated from authoritative state,
// non-default checkpoint/package/CURRENT/attempt are carried through verify,
// dispatch happens only on verified publication, and mismatched attempt, stale
// state, failed command or quiescence alone can never advance.

const mt06CLIState = `# CWAL V3 State
Package ID: test-package
Execution: ARMED_AUTONOMOUS
Checkpoint: 144

## CURRENT
Task: MT06-CLI-TASK
Status: IN_PROGRESS

## Queued objectives
- MT06-SUCCESSOR Higher priority queued objective
`

// mt06CLIRuntime returns a Runtime whose repository root resolves to root and
// whose controller is hydrated from the MT06 fixture state.
func mt06CLIRuntime(t *testing.T, root string) *Runtime {
	t.Helper()

	controller := v3.NewController("test-package")
	// Set authority to allow the LoadCurrent lifecycle transition, consistent
	// with the production flow's armed execution context.
	controller.SetAuthority(v3.AuthorityArmedAutonomous)
	runtime := &Runtime{
		config: &RuntimeConfig{
			PackageID:     "test-package",
			TargetTokens:  20000,
			WarningTokens: 16000,
		},
		controller:   controller,
		rootResolver: func() (string, error) { return root, nil },
	}

	if err := runtime.loadCurrentTask(); err != nil {
		t.Fatalf("loadCurrentTask: %v", err)
	}
	return runtime
}

// mt06CompleteBinding returns complete, well-formed, fresh and successful
// verification evidence for CLI wiring tests.
func mt06CompleteBinding() *v3.VerificationBinding {
	return &v3.VerificationBinding{
		CommandIdentity:     "go test ./...",
		SourceFingerprint:   "9604c5374d0212ca413c4c175a674a4f529d730e",
		PublicationIdentity: "", // Filled only by the verified publication.
		InputFingerprints: map[string]string{
			"workflow/v3/state.md": "a89a770123456789abcdef0123456789abcdef0123456789abcdef01234567",
		},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        0,
		ExitRecorded:      true,
		VerifiedAt:        time.Now().UnixMilli(), // Fresh within the bounded evidence window.
	}
}

// TestMT06CLILoadCurrentTaskCarriesIdentity proves loadCurrentTask hydrates the
// controller from authoritative state: the non-default checkpoint and CURRENT
// are carried, and the transition key derives from them.
func TestMT06CLILoadCurrentTaskCarriesIdentity(t *testing.T) {
	root := t.TempDir()
	writeMT06StateFixture(t, root)

	runtime := mt06CLIRuntime(t, root)

	if runtime.controller.State().Checkpoint != 144 {
		t.Fatalf("checkpoint not carried: got %d, want 144", runtime.controller.State().Checkpoint)
	}
	if runtime.controller.State().CurrentTask != "MT06-CLI-TASK" {
		t.Fatalf("CURRENT not carried: got %q", runtime.controller.State().CurrentTask)
	}
	key, err := runtime.controller.TransitionKey()
	if err != nil {
		t.Fatalf("transition key: %v", err)
	}
	if key != "CP144/MT06-CLI-TASK" {
		t.Fatalf("transition key = %q, want CP144/MT06-CLI-TASK", key)
	}
}

// TestMT06CLIDefaultCheckpointSubstitutionRejected proves the default
// checkpoint substitution control: a never-hydrated controller cannot resolve a
// verified successor and cannot publish.
func TestMT06CLIDefaultCheckpointSubstitutionRejected(t *testing.T) {
	runtime := &Runtime{
		config: &RuntimeConfig{PackageID: "test-package", TargetTokens: 20000, WarningTokens: 16000},
		controller: v3.NewController("test-package"),
	}
	runtime.controller.SetAuthority(v3.AuthorityArmedAutonomous)
	if err := runtime.controller.LoadCurrent("MT06-CLI-TASK"); err != nil {
		t.Fatalf("load current: %v", err)
	}

	_, err := runtime.resolveVerifiedSuccessor("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if err == nil || !strings.Contains(err.Error(), "default checkpoint substitution rejected") {
		t.Fatalf("never-hydrated controller must reject default checkpoint substitution, got %v", err)
	}

	// Publication fails closed before any state transition.
	stateBefore := runtime.controller.State().State
	err = runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "default checkpoint substitution rejected") {
		t.Fatalf("checkpointAndPublish must fail closed on default substitution, got %v", err)
	}
	if runtime.controller.State().State != stateBefore {
		t.Fatalf("failed publication must not transition state: %s -> %s", stateBefore, runtime.controller.State().State)
	}
}

// TestMT06CLIQuiescenceAloneCannotAdvance is the core negative control: even
// with quiescence passing, incomplete captured evidence fails closed and never
// reaches dispatch.
func TestMT06CLIQuiescenceAloneCannotAdvance(t *testing.T) {
	runtime := mt06VerifyFixture(t)

	// Quiescence passes; evidence is incomplete (implicit zero exit).
	runtime.checkQuiescence = func(ctx context.Context, sessionID string) error { return nil }
	incomplete := mt06CompleteBinding()
	incomplete.ExitRecorded = false
	runtime.captureEvidence = func(r *Runtime) (*v3.VerificationBinding, error) { return incomplete, nil }

	err := runtime.verify()
	if err == nil || !strings.Contains(err.Error(), "quiescence alone cannot advance") {
		t.Fatalf("quiescence alone must not advance, got %v", err)
	}
	if runtime.pendingVerification != nil {
		t.Fatal("incomplete evidence must not be retained for dispatch")
	}

	// Failed command evidence also fails closed with the actual exit surfaced.
	failed := mt06CompleteBinding()
	failed.ExitStatus = 2
	runtime.captureEvidence = func(r *Runtime) (*v3.VerificationBinding, error) { return failed, nil }
	err = runtime.verify()
	if err == nil || !strings.Contains(err.Error(), "exit status 2") {
		t.Fatalf("failed command evidence must surface the actual exit, got %v", err)
	}
}

// TestMT06CLIVerifyCapturesCompleteEvidence proves the positive wiring: complete
// captured evidence passes verify and is retained for verified publication.
func TestMT06CLIVerifyCapturesCompleteEvidence(t *testing.T) {
	runtime := mt06VerifyFixture(t)

	runtime.checkQuiescence = func(ctx context.Context, sessionID string) error { return nil }
	complete := mt06CompleteBinding()
	runtime.captureEvidence = func(r *Runtime) (*v3.VerificationBinding, error) { return complete, nil }

	if err := runtime.verify(); err != nil {
		t.Fatalf("verify with complete evidence: %v", err)
	}
	if runtime.pendingVerification == nil {
		t.Fatal("complete evidence must be retained for verified publication")
	}
}

// TestMT06CLIMismatchedAttemptBlocks proves the mismatched-attempt control: an
// attempt whose provenance record does not match the hydrated package, CURRENT
// task and checkpoint can never advance; a matching record passes.
func TestMT06CLIMismatchedAttemptBlocks(t *testing.T) {
	root := t.TempDir()
	writeMT06StateFixture(t, root)

	runtime := mt06CLIRuntime(t, root)
	runtime.config.AttemptID = "mt06-attempt-1"
	runtime.config.WriterID = "test-writer"
	// The fixture root is not a Git repository; inject the HEAD resolution so
	// attempt baseline validation (MT16/S1-03) exercises identity matching
	// against the registered baseline.
	runtime.headResolver = func(string) (string, error) { return "baseline-sha", nil }

	store := v3.NewProvenanceStore(filepath.Join(root, ".cwal"))

	// Mismatched checkpoint: the attempt was registered under a different
	// checkpoint than the hydrated authoritative state.
	if _, err := store.RecordAttemptStart(
		"mt06-attempt-1", "MT06-CLI-TASK", "test-package", 999,
		"test/repo", "v3-preparation", "baseline-sha",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "test-writer", "", "",
	); err != nil {
		t.Fatalf("record attempt: %v", err)
	}
	err := runtime.validateAttemptIdentity()
	if err == nil || !strings.Contains(err.Error(), "mismatched attempt identity") {
		t.Fatalf("mismatched attempt must block, got %v", err)
	}

	// Mismatched task: same checkpoint, different CURRENT task.
	if _, err := store.RecordAttemptStart(
		"mt06-attempt-2", "OTHER-TASK", "test-package", 144,
		"test/repo", "v3-preparation", "baseline-sha",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "test-writer", "", "",
	); err != nil {
		t.Fatalf("record attempt: %v", err)
	}
	runtime.config.AttemptID = "mt06-attempt-2"
	err = runtime.validateAttemptIdentity()
	if err == nil || !strings.Contains(err.Error(), "mismatched attempt identity") {
		t.Fatalf("mismatched task attempt must block, got %v", err)
	}

	// Matching record passes. The earlier mismatched attempt for the same
	// CURRENT is closed first: MT16 writer exclusion holds until an active
	// attempt is explicitly completed, failed or abandoned.
	firstRecord, err := store.LoadAttemptProvenance("mt06-attempt-1")
	if err != nil {
		t.Fatalf("load first attempt: %v", err)
	}
	if err := store.MarkAttemptComplete(firstRecord); err != nil {
		t.Fatalf("close first attempt: %v", err)
	}
	if _, err := store.RecordAttemptStart(
		"mt06-attempt-3", "MT06-CLI-TASK", "test-package", 144,
		"test/repo", "v3-preparation", "baseline-sha",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "test-writer", "", "",
	); err != nil {
		t.Fatalf("record attempt: %v", err)
	}
	runtime.config.AttemptID = "mt06-attempt-3"
	if err := runtime.validateAttemptIdentity(); err != nil {
		t.Fatalf("matching attempt must pass, got %v", err)
	}

	// Writer mismatch blocks (MT16/S1-03): the registered writer is not the
	// configured writer.
	runtime.config.WriterID = "other-writer"
	err = runtime.validateAttemptIdentity()
	if err == nil || !strings.Contains(err.Error(), "mismatched attempt identity") || !strings.Contains(err.Error(), "writer") {
		t.Fatalf("mismatched writer must block, got %v", err)
	}
	runtime.config.WriterID = "test-writer"

	// Stale baseline blocks (MT16/S1-03): HEAD moved since registration, so
	// silent advancement requires explicit reconciliation.
	runtime.headResolver = func(string) (string, error) { return "new-head-sha", nil }
	err = runtime.validateAttemptIdentity()
	if err == nil || !strings.Contains(err.Error(), "stale attempt baseline") || !strings.Contains(err.Error(), "reconciliation") {
		t.Fatalf("stale baseline must block with reconciliation requirement, got %v", err)
	}

	// Unregistered attempt fails closed.
	runtime.config.AttemptID = "mt06-attempt-unknown"
	if err := runtime.validateAttemptIdentity(); err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("unregistered attempt must block, got %v", err)
	}

	// Missing attempt identity fails closed for execution.
	runtime.config.AttemptID = ""
	if err := runtime.validateAttemptIdentity(); err == nil || !strings.Contains(err.Error(), "registered attempt identity") {
		t.Fatalf("missing attempt identity must block, got %v", err)
	}
}

// TestMT06CLIDispatchOnlyOnVerifiedPublication proves the publication wiring:
// the verified publication identity is bound to the captured evidence and
// exactly one coherent successor is prepared; replay stops explicitly.
func TestMT06CLIDispatchOnlyOnVerifiedPublication(t *testing.T) {
	root := t.TempDir()
	writeMT06StateFixture(t, root)

	// Concrete successor record for MT04 advancement.
	taskDir := filepath.Join(root, "workflow", "v3", "tasks")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatalf("mkdir task dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, "MT06-CLI-TASK.md"), []byte("# Current\nStatus: IN_PROGRESS\nPackage: test-package\n"), 0o644); err != nil {
		t.Fatalf("write current record: %v", err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, "MT06-SUCCESSOR.md"), []byte("# Successor\nStatus: PROMOTED\nPackage: test-package\nPriority: 1\n"), 0o644); err != nil {
		t.Fatalf("write successor record: %v", err)
	}

	runtime := mt06CLIRuntime(t, root)
	runtime.controller.SetRepositoryRoot(root)
	runtime.controller.SetQueuedObjectives([]string{"MT06-SUCCESSOR"})
	runtime.pendingVerification = mt06CompleteBinding()

	publicationSHA := "3f931e284194c7fa85d5757b51d84930fd81a7e7"
	successor, err := runtime.resolveVerifiedSuccessor(publicationSHA)
	if err != nil {
		t.Fatalf("resolve verified successor: %v", err)
	}
	if !successor.Decision.Advance || successor.Decision.Stop {
		t.Fatalf("verified publication must dispatch exactly once, got %+v", successor.Decision)
	}
	if successor.NextTask != "MT06-SUCCESSOR" {
		t.Fatalf("successor = %q, want MT06-SUCCESSOR", successor.NextTask)
	}

	// Replay with the same publication stops explicitly.
	replay, err := runtime.resolveVerifiedSuccessor(publicationSHA)
	if err != nil {
		t.Fatalf("replay resolve: %v", err)
	}
	if replay.Decision.Advance {
		t.Fatalf("replay must not re-dispatch, got %+v", replay.Decision)
	}

	// Without captured evidence, dispatch fails closed.
	runtime.pendingVerification = nil
	if _, err := runtime.resolveVerifiedSuccessor(publicationSHA); err == nil || !strings.Contains(err.Error(), "no captured verification evidence") {
		t.Fatalf("missing evidence must fail closed, got %v", err)
	}
}

// writeMT06StateFixture writes the MT06 fixture state under root.
func writeMT06StateFixture(t *testing.T, root string) {
	t.Helper()
	statePath := filepath.Join(root, "workflow", "v3", "state.md")
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		t.Fatalf("mkdir state dir: %v", err)
	}
	if err := os.WriteFile(statePath, []byte(mt06CLIState), 0o644); err != nil {
		t.Fatalf("write state file: %v", err)
	}
}

// mt06VerifyFixture returns a Runtime whose controller is advanced to
// EXECUTE_MICROTASK with a registered session, ready for verify wiring tests.
func mt06VerifyFixture(t *testing.T) *Runtime {
	t.Helper()

	controller := v3.NewController("test-package")
	if err := controller.Reconcile(); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	controller.SetAuthority(v3.AuthorityArmedAutonomous)
	if err := controller.LoadCurrent("MT06-CLI-TASK"); err != nil {
		t.Fatalf("load current: %v", err)
	}
	if err := controller.CheckAuthority(v3.AuthorityArmedAutonomous); err != nil {
		t.Fatalf("check authority: %v", err)
	}
	if err := controller.ExecuteMicrotask(); err != nil {
		t.Fatalf("execute microtask: %v", err)
	}
	controller.State().CurrentSession = "mt06-test-session"

	return &Runtime{
		config:     &RuntimeConfig{PackageID: "test-package", TargetTokens: 20000, WarningTokens: 16000},
		controller: controller,
		adapter:    v3.NewOpenCodeAdapter(controller),
	}
}