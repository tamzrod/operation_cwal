package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT18 — Production verification evidence (S3-01, S3-02): the default
// production collector produces validation-passing evidence from actual
// command execution (identity, explicit exit, timestamp, source/environment/
// policy fingerprints), and verification binds the immutable implementation
// scope so post-verification drift — a mutated implementation or changed
// staged scope under runtime/v3 — blocks publication before any mutation.

// mt18ScopeKey is the input-fingerprint name under which verification binds
// the immutable implementation scope (MT18/S3-02).
const mt18ScopeKey = "impl-scope"

// mt18VerifyRuntime returns a Runtime anchored at root whose controller is
// advanced to EXECUTE_MICROTASK with a registered session, ready for verify
// wiring tests. The capture seam is injectable; nil selects the default
// production collector.
func mt18VerifyRuntime(t *testing.T, root string, capture func(r *Runtime) (*v3.VerificationBinding, error)) *Runtime {
	t.Helper()

	controller := v3.NewController("test-package")
	runtime := &Runtime{
		config: &RuntimeConfig{
			PackageID:     "test-package",
			TargetTokens:  20000,
			WarningTokens: 16000,
		},
		controller:   controller,
		rootResolver: func() (string, error) { return root, nil },
	}
	runtime.checkpoint = v3.NewAtomicCheckpoint(controller, nil, nil, nil)
	if err := runtime.checkpoint.SetPublicationTarget("origin", "v3-preparation"); err != nil {
		panic(err)
	}

	// U18: publication claims are owned — mirror the production bootstrap,
	// which retains invocation ownership through publication (U06).
	owner, err := v3.AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	runtime.ownership = owner
	t.Cleanup(runtime.releaseOwnership)

	// Hydration path following the real state machine: RECONCILE ->
	// LOAD_CURRENT -> CHECK_AUTHORITY -> EXECUTE_MICROTASK.
	controller.SetAuthority(v3.AuthorityReadOnly)
	if err := controller.Reconcile(); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if err := runtime.loadCurrentTask(); err != nil {
		t.Fatalf("loadCurrentTask: %v", err)
	}
	if err := controller.CheckAuthority(v3.AuthorityArmedAutonomous); err != nil {
		t.Fatalf("check authority: %v", err)
	}
	if err := controller.ExecuteMicrotask(); err != nil {
		t.Fatalf("execute microtask: %v", err)
	}

	controller.SetRepositoryRoot(root)
	controller.SetQueuedObjectives([]string{"MT07-SUCCESSOR"})
	controller.State().CurrentSession = "mt18-test-session"
	runtime.checkQuiescence = func(ctx context.Context, sessionID string) error { return nil }
	runtime.captureEvidence = capture
	return runtime
}

// TestMT18DefaultCollectorProducesValidationPassingEvidence is the S3-01
// positive control and reproduction: the default production collector (no
// injected seam) drives verify() and produces complete, validation-passing
// evidence from actual command execution — captured command identity, an
// explicitly recorded successful exit, a verification timestamp, the immutable
// source fingerprint and the environment/policy context. Against the unmodified
// implementation this fails closed with "command identity missing".
func TestMT18DefaultCollectorProducesValidationPassingEvidence(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	runtime := mt18VerifyRuntime(t, root, nil) // default production collector
	if err := runtime.verify(); err != nil {
		t.Fatalf("verify with default collector must produce validation-passing evidence: %v", err)
	}

	binding := runtime.pendingVerification
	if binding == nil {
		t.Fatal("default collector produced no pending verification evidence")
	}
	if err := binding.ValidateCapturedEvidence(); err != nil {
		t.Fatalf("default collector evidence must pass captured-evidence validation: %v", err)
	}
	if !strings.Contains(binding.CommandIdentity, "git rev-parse HEAD") {
		t.Fatalf("command identity must capture the executed verification command, got %q", binding.CommandIdentity)
	}
	if !binding.ExitRecorded || binding.ExitStatus != 0 {
		t.Fatalf("verification exit must be explicitly recorded and successful, got recorded=%v exit=%d",
			binding.ExitRecorded, binding.ExitStatus)
	}
	if binding.VerifiedAt <= 0 {
		t.Fatal("verification timestamp missing")
	}
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	if binding.SourceFingerprint != head {
		t.Fatalf("source fingerprint = %q, want HEAD %q", binding.SourceFingerprint, head)
	}
	if strings.TrimSpace(binding.EnvironmentPolicy) == "" {
		t.Fatal("environment policy missing")
	}
	if _, ok := binding.InputFingerprints["workflow/v3/state.md"]; !ok {
		t.Fatal("state fingerprint missing from captured evidence")
	}
	if scope := binding.InputFingerprints[mt18ScopeKey]; len(scope) < 8 {
		t.Fatalf("immutable implementation scope fingerprint missing from captured evidence, got %q", scope)
	}
}

// TestMT18DefaultCollectorRecordsFailedCommandExit is the S3-01 negative
// control: when an authorized verification command actually fails, the default
// collector records the explicit non-zero exit instead of failing to capture
// any exit at all, and the evidence fails closed. Against the unmodified
// implementation no exit is captured (the collector errors out without
// recording the actual exit status).
func TestMT18DefaultCollectorRecordsFailedCommandExit(t *testing.T) {
	base := t.TempDir()
	notRepo := filepath.Join(base, "not-a-repo")
	if err := os.MkdirAll(notRepo, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	runtime := &Runtime{
		config:     &RuntimeConfig{PackageID: "test-package", TargetTokens: 20000, WarningTokens: 16000},
		controller: v3.NewController("test-package"),
		rootResolver: func() (string, error) {
			return notRepo, nil
		},
	}

	binding, err := defaultCaptureVerificationEvidence(runtime)
	if err != nil {
		t.Fatalf("default collector must capture the failed command exit rather than error without evidence: %v", err)
	}
	if !binding.ExitRecorded || binding.ExitStatus == 0 {
		t.Fatalf("failed verification command must record its explicit non-zero exit, got recorded=%v exit=%d",
			binding.ExitRecorded, binding.ExitStatus)
	}
	if err := binding.ValidateCapturedEvidence(); err == nil {
		t.Fatal("failed command evidence must never pass validation")
	}
}

// TestMT18VerifyBindsImmutableScope proves verification binds the immutable
// implementation scope: after verify(), the pending evidence carries a scope
// fingerprint for runtime/v3. A collector-supplied scope that conflicts with
// the current scope fails closed. Against the unmodified implementation no
// scope is bound and conflicting scopes are ignored.
func TestMT18VerifyBindsImmutableScope(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	// Successor implementation change present at verification time.
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT18 scope control\n")

	runtime := mt18VerifyRuntime(t, root, func(r *Runtime) (*v3.VerificationBinding, error) {
		return mt06CompleteBinding(), nil
	})
	if err := runtime.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}

	scope := runtime.pendingVerification.InputFingerprints[mt18ScopeKey]
	if len(scope) < 8 {
		t.Fatalf("verification must bind the immutable implementation scope, got %q", scope)
	}

	// A collector-supplied conflicting scope fails closed. Fresh invocation
	// simulation: release this invocation's ownership so the second runtime
	// acquires the lock anew (as a real fresh process would).
	runtime.releaseOwnership()
	runtime2 := mt18VerifyRuntime(t, root, func(r *Runtime) (*v3.VerificationBinding, error) {
		binding := mt06CompleteBinding()
		binding.InputFingerprints[mt18ScopeKey] = strings.Repeat("a", 64)
		return binding, nil
	})
	err := runtime2.verify()
	if err == nil || !strings.Contains(err.Error(), "different implementation scope") {
		t.Fatalf("conflicting collector scope must fail closed, got %v", err)
	}
}

// TestMT18PostVerificationDriftBlocksPublication is the S3-02 reproduction of
// the CP153 audit probe: after successful seam verification, the implementation
// is mutated and an unrelated runtime/v3 file is staged. The real
// checkpointAndPublish must block with a post-verification drift error before
// any mutation — no commit, no publication record, HEAD untouched. Against the
// unmodified implementation this publishes successfully (the audit failure).
func TestMT18PostVerificationDriftBlocksPublication(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	// Successor changes so a manifest-gated publication would be possible.
	mt08WriteSuccessorChanges(t, root)

	runtime := mt18VerifyRuntime(t, root, func(r *Runtime) (*v3.VerificationBinding, error) {
		return mt06CompleteBinding(), nil
	})
	if err := runtime.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}

	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	// Post-verification drift: mutate the verified implementation and stage an
	// unrelated runtime/v3 file (the exact CP153 audit probe).
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT18 drifted after verification\n")
	mt07WriteFile(t, root, "runtime/v3/foreign.go", "package v3\n\n// unrelated staged scope\n")
	mt07RunGit(t, root, "add", "runtime/v3/foreign.go")

	err := runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "post-verification drift") {
		t.Fatalf("post-verification drift must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
	if record, _ := v3.LoadPublicationIdentity(root, mt08CLIKey); record != nil {
		t.Fatal("blocked publication must not persist a publication identity record")
	}
}

// TestMT18VerifiedPublicationWithoutDriftPublishes is the positive control:
// verification binds the scope, no drift occurs, and the real publication
// proceeds exactly as before — one coherent successor commit carrying the
// manifest paths, remote SHA equality and a clean exit.
func TestMT18VerifiedPublicationWithoutDriftPublishes(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	mt08WriteSuccessorChanges(t, root)

	runtime := mt18VerifyRuntime(t, root, func(r *Runtime) (*v3.VerificationBinding, error) {
		return mt06CompleteBinding(), nil
	})
	if err := runtime.verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("checkpointAndPublish without drift: %v", err)
	}

	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	remoteOut := mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation")
	if fields := strings.Fields(remoteOut); len(fields) == 0 || fields[0] != head {
		t.Fatalf("remote SHA = %q, want published HEAD %q", remoteOut, head)
	}

	out := mt07RunGit(t, root, "show", "--pretty=format:", "--name-only", head)
	var committed []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			committed = append(committed, line)
		}
	}
	want := []string{
		"runtime/v3/impl.go",
		"workflow/v3/checkpoints/CP146.md",
		"workflow/v3/state.md",
		"workflow/v3/tasks/MT07-CLI-TASK.md",
	}
	if strings.Join(committed, ",") != strings.Join(want, ",") {
		t.Fatalf("commit paths = %v, want exactly manifest %v", committed, want)
	}
	if status := strings.TrimSpace(mt07RunGit(t, root, "status", "--porcelain", "--")); status != "" {
		t.Fatalf("publication did not exit clean: %s", status)
	}
}