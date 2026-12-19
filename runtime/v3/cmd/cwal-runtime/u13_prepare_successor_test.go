package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// u13FixtureRepo builds a clean repository whose workflow records carry
// checkpoint 152 and CURRENT MT14-PREV-TASK, with an executable successor
// record and one uncommitted implementation change so publication has a
// concrete implementation path.
func u13FixtureRepo(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	mt11RunGit(t, root, "init")
	mt11RunGit(t, root, "checkout", "-b", "v3-preparation")
	mt11RunGit(t, root, "config", "user.email", "u13@example.com")
	mt11RunGit(t, root, "config", "user.name", "U13")

	state := u13GoldenState()
	mt11WriteFile(t, root, v3.ManifestStatePath, state)
	mt11WriteFile(t, root, "workflow/v3/tasks/"+u13Current+".md", "# MT14 previous task record\nPackage: V3-P001\nStatus: IN_PROGRESS\n")
	mt11WriteFile(t, root, "workflow/v3/tasks/"+u13Successor+".md", "# MT14 successor record\nPackage: V3-P001\nStatus: PROMOTED\n")
	mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n")
	mt11RunGit(t, root, "add", "-A")
	mt11RunGit(t, root, "commit", "-m", "u13 baseline")
	// Uncommitted implementation change: publication requires a concrete
	// implementation path and the workflow tree must stay clean.
	mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U13 fixture change\n")
	return root, state
}

// u13FixtureRuntime anchors a Runtime at the fixture repository with the
// lifecycle advanced to the successor-preparation boundary and captured
// verification evidence bound to the fixture head and state.
func u13FixtureRuntime(t *testing.T, root, state string) *Runtime {
	t.Helper()
	controller := v3.NewController("V3-P001")
	runtime := &Runtime{
		config:       &RuntimeConfig{PackageID: "V3-P001"},
		controller:   controller,
		rootResolver: func() (string, error) { return root, nil },
	}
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
	controller.SetQueuedObjectives([]string{u13Successor})
	controller.SetCurrentSession("u13-session")

	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	runtime.initialization = &v3.InitializationResult{RepoRoot: root, HeadSHA: head, StateContent: state}
	binding := u13GoldenBinding()
	binding.SourceFingerprint = head
	binding.InputFingerprints[v3.ManifestStatePath] = sha256Hex([]byte(state))
	// U14: successor sealing requires the frozen captured-inputs identity bound
	// by verification evidence. The fixture binds the actual capture of its
	// single uncommitted implementation change, preserving the golden semantics.
	captured, err := v3.CaptureImplementationInputs(root, []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("capture fixture implementation inputs: %v", err)
	}
	binding.InputFingerprints[capturedInputsFingerprintKey] = captured.Fingerprint()
	runtime.pendingVerification = binding
	return runtime
}

// TestU13_PrepareSuccessorGoldenRoundTrip proves the current writer consumes
// the extracted renderer: the bytes it persist are byte-identical to the
// rendered expected bytes, the checkpoint increments exactly once on disk and
// the coherent successor passes frozen preparation validation.
func TestU13_PrepareSuccessorGoldenRoundTrip(t *testing.T) {
	root, state := u13FixtureRepo(t)
	runtime := u13FixtureRuntime(t, root, state)

	if err := runtime.prepareSuccessor(); err != nil {
		t.Fatalf("prepareSuccessor: %v", err)
	}
	if runtime.preparedNext != u13Successor {
		t.Fatalf("prepared successor = %q, want %q", runtime.preparedNext, u13Successor)
	}

	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))
	in := SuccessorRenderInputs{
		StateContent:     state,
		PriorTaskContent: []byte("# MT14 previous task record\nPackage: V3-P001\nStatus: IN_PROGRESS\n"),
		CurrentTask:      u13Current,
		NextTask:         u13Successor,
		HeadSHA:          head,
		CheckpointNumber: u13CP,
		PackageID:        "V3-P001",
		Binding:          runtime.pendingVerification,
	}
	rendered, err := renderSuccessorOutputs(in)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	gotState, err := os.ReadFile(filepath.Join(root, v3.ManifestStatePath))
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if string(gotState) != string(rendered.State) {
		t.Fatal("persisted state differs from rendered expected bytes")
	}
	gotTask, err := os.ReadFile(filepath.Join(root, "workflow/v3/tasks", u13Current+".md"))
	if err != nil {
		t.Fatalf("read prior task: %v", err)
	}
	if string(gotTask) != string(rendered.PriorTask) {
		t.Fatal("persisted prior task differs from rendered expected bytes")
	}
	gotCP, err := os.ReadFile(filepath.Join(root, "workflow/v3/checkpoints", "CP153.md"))
	if err != nil {
		t.Fatalf("read checkpoint: %v", err)
	}
	if string(gotCP) != string(rendered.Checkpoint) {
		t.Fatal("persisted checkpoint differs from rendered expected bytes")
	}

	// Increment once on disk: exactly one CP153 record, no CP152 artifact.
	if strings.Count(string(gotState), "Checkpoint: 153") != 1 || strings.Contains(string(gotState), "Checkpoint: 152") {
		t.Fatal("checkpoint did not increment exactly once on disk")
	}
	if _, err := os.Stat(filepath.Join(root, "workflow/v3/checkpoints", "CP152.md")); !os.IsNotExist(err) {
		t.Fatalf("unexpected CP152 artifact: %v", err)
	}

	// The coherent successor passes frozen preparation validation. The
	// manifest TaskID is the previous task identity carried by the controller;
	// the state CURRENT names the actionable successor.
	manifest, err := v3.BuildPublicationManifest(root, u13CP, u13Current, []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}
	if err := v3.ValidateSuccessorPreparation(root, manifest); err != nil {
		t.Fatalf("successor preparation validation: %v", err)
	}
}

// TestU13_RefuseExistingCheckpoint proves an existing checkpoint record is
// refused before any write: the sentinel survives and the workflow records are
// untouched.
func TestU13_RefuseExistingCheckpoint(t *testing.T) {
	root, state := u13FixtureRepo(t)
	runtime := u13FixtureRuntime(t, root, state)

	sentinel := "# CP153 — pre-existing sentinel\n"
	mt11WriteFile(t, root, "workflow/v3/checkpoints/CP153.md", sentinel)

	err := runtime.prepareSuccessor()
	if err == nil {
		t.Fatal("existing checkpoint must be refused")
	}

	got, readErr := os.ReadFile(filepath.Join(root, "workflow/v3/checkpoints", "CP153.md"))
	if readErr != nil || string(got) != sentinel {
		t.Fatalf("sentinel checkpoint was mutated: %q %v", got, readErr)
	}
	gotTask, _ := os.ReadFile(filepath.Join(root, "workflow/v3/tasks", u13Current+".md"))
	if !strings.Contains(string(gotTask), "Status: IN_PROGRESS") {
		t.Fatal("prior task was mutated despite refusal")
	}
	gotState, _ := os.ReadFile(filepath.Join(root, v3.ManifestStatePath))
	if string(gotState) != state {
		t.Fatal("state was mutated despite refusal")
	}
}

// TestU13_WrongSuccessorValidationRefused proves a rendered successor whose
// state CURRENT names a task without a concrete record is refused by frozen
// preparation validation instead of advancing.
func TestU13_WrongSuccessorValidationRefused(t *testing.T) {
	root, state := u13FixtureRepo(t)
	runtime := u13FixtureRuntime(t, root, state)
	if err := runtime.prepareSuccessor(); err != nil {
		t.Fatalf("prepareSuccessor: %v", err)
	}

	manifest, err := v3.BuildPublicationManifest(root, u13CP, u13Current, []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}

	// Wrong successor: CURRENT now names a task with no concrete record.
	tampered := strings.Replace(string(mustRead(t, filepath.Join(root, v3.ManifestStatePath))),
		"Task: "+u13Successor+"\n", "Task: MT14-GHOST\n", 1)
	if err := os.WriteFile(filepath.Join(root, v3.ManifestStatePath), []byte(tampered), 0o644); err != nil {
		t.Fatalf("tamper state: %v", err)
	}
	if err := v3.ValidateSuccessorPreparation(root, manifest); err == nil || !strings.Contains(err.Error(), "has no task record") {
		t.Fatalf("wrong successor must be refused, got %v", err)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}