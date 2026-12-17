package main

import (
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// U13 golden captured inputs. The state carries checkpoint 152 and CURRENT
// MT14-PREV-TASK; the successor is MT14-SUCCESSOR at checkpoint 153.
const (
	u13Head      = "0123456789abcdef0123456789abcdef01234567"
	u13Current   = "MT14-PREV-TASK"
	u13Successor = "MT14-SUCCESSOR"
	u13CP        = 153
)

func u13GoldenState() string {
	return "# CWAL V3 State\n" +
		"Version: 3\n" +
		"Package ID: V3-P001\n" +
		"Status: TASK_IN_PROGRESS\n" +
		"Execution: ARMED_AUTONOMOUS\n" +
		"Checkpoint: 152\n" +
		"Target repository: tamzrod/operation_cwal\n" +
		"Branch: v3-preparation\n" +
		"## CURRENT\n" +
		"Task: " + u13Current + "\n" +
		"Status: IN_PROGRESS\n" +
		"Task record: workflow/v3/tasks/" + u13Current + ".md\n" +
		"Role: bounded implementer\n" +
		"Microtask: MT14\n" +
		"Attempt: unregistered\n" +
		"Next action: Register a fresh attempt for " + u13Successor + " before execution.\n" +
		"HEAD: " + u13Head + "\n" +
		"Baseline meaning: immutable parent of the current checkpoint.\n" +
		"## Queued objectives\n" +
		"- PRIORITY: execute successor\n"
}

func u13GoldenPriorTask() string {
	return "# MT14 previous task record\nPackage: V3-P001\nStatus: IN_PROGRESS\n"
}

func u13GoldenBinding() *v3.VerificationBinding {
	return &v3.VerificationBinding{
		CommandIdentity:   "git rev-parse HEAD; git status --porcelain",
		SourceFingerprint: u13Head,
		EnvironmentPolicy: "u13-fixture",
		InputFingerprints: map[string]string{
			v3.ManifestStatePath: strings.Repeat("ab", 32),
		},
		ExitRecorded: true,
		ExitStatus:   0,
		VerifiedAt:   1765929600000,
	}
}

func u13GoldenInputs() SuccessorRenderInputs {
	return SuccessorRenderInputs{
		StateContent:     u13GoldenState(),
		PriorTaskContent: []byte(u13GoldenPriorTask()),
		CurrentTask:      u13Current,
		NextTask:         u13Successor,
		HeadSHA:          u13Head,
		CheckpointNumber: u13CP,
		PackageID:        "V3-P001",
		Binding:          u13GoldenBinding(),
	}
}

// TestU13_GoldenRecordComparison pins the exact rendered bytes for the state,
// prior task and checkpoint records against golden records derived from the
// captured inputs, and proves rendering is deterministic.
func TestU13_GoldenRecordComparison(t *testing.T) {
	in := u13GoldenInputs()
	out, err := renderSuccessorOutputs(in)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	wantState := "# CWAL V3 State\n" +
		"Version: 3\n" +
		"Package ID: V3-P001\n" +
		"Status: TASK_IN_PROGRESS\n" +
		"Execution: ARMED_AUTONOMOUS\n" +
		"Checkpoint: 153\n" +
		"Target repository: tamzrod/operation_cwal\n" +
		"Branch: v3-preparation\n" +
		"## CURRENT\n" +
		"Task: " + u13Successor + "\n" +
		"Status: IN_PROGRESS\n" +
		"Task record: workflow/v3/tasks/" + u13Successor + ".md\n" +
		"Role: bounded implementer\n" +
		"Microtask: " + u13Successor + "\n" +
		"Attempt: unregistered\n" +
		"Next action: Register a fresh attempt for " + u13Successor + " before execution.\n" +
		"HEAD: " + u13Head + "\n" +
		"Baseline meaning: immutable parent of the current checkpoint.\n" +
		"## Queued objectives\n" +
		"- PRIORITY: execute successor\n"
	if string(out.State) != wantState {
		t.Fatalf("state golden mismatch:\ngot:\n%s\nwant:\n%s", out.State, wantState)
	}

	wantPrior := "# MT14 previous task record\nPackage: V3-P001\nStatus: COMPLETE\n"
	if string(out.PriorTask) != wantPrior {
		t.Fatalf("prior task golden mismatch:\ngot: %q\nwant: %q", out.PriorTask, wantPrior)
	}

	binding := in.Binding
	wantCheckpoint := "# CP153 — " + u13Current + " completed\n\n" +
		"Package: V3-P001\n" +
		"Parent: " + u13Head + "\n" +
		"Successor: " + u13Successor + "\n" +
		"Verification: " + binding.CommandIdentity + "\n" +
		"Exit: 0\n" +
		"Verified Unix ms: 1765929600000\n" +
		"Evidence SHA-256: " + binding.ComputeBindingFingerprint() + "\n"
	if string(out.Checkpoint) != wantCheckpoint {
		t.Fatalf("checkpoint golden mismatch:\ngot:\n%s\nwant:\n%s", out.Checkpoint, wantCheckpoint)
	}

	// Determinism: identical captured inputs always yield identical bytes.
	again, err := renderSuccessorOutputs(in)
	if err != nil {
		t.Fatalf("re-render: %v", err)
	}
	if string(again.State) != string(out.State) || string(again.PriorTask) != string(out.PriorTask) || string(again.Checkpoint) != string(out.Checkpoint) {
		t.Fatal("rendering is not deterministic across identical inputs")
	}
}

// TestU13_IncrementOnce proves the checkpoint advances exactly once: the
// rendered state carries the new number exactly once, the old number is gone,
// a substituted number is refused and repeated rendering never double-counts.
func TestU13_IncrementOnce(t *testing.T) {
	out, err := renderSuccessorOutputs(u13GoldenInputs())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	state := string(out.State)
	if strings.Count(state, "Checkpoint: 153") != 1 {
		t.Fatalf("checkpoint must appear exactly once:\n%s", state)
	}
	if strings.Contains(state, "Checkpoint: 152") {
		t.Fatal("stale checkpoint number survived the increment")
	}
	if !strings.HasPrefix(string(out.Checkpoint), "# CP153 — ") {
		t.Fatalf("checkpoint record must name CP153: %s", out.Checkpoint)
	}

	// A substituted checkpoint number is refused, never defaulted.
	substituted := u13GoldenInputs()
	substituted.CheckpointNumber = 154
	if _, err := renderSuccessorOutputs(substituted); err == nil || !strings.Contains(err.Error(), "ambiguous checkpoint") {
		t.Fatalf("substituted checkpoint must be refused, got %v", err)
	}

	// Repeated rendering of the same inputs never double-counts.
	again, err := renderSuccessorOutputs(u13GoldenInputs())
	if err != nil {
		t.Fatalf("re-render: %v", err)
	}
	if strings.Count(string(again.State), "Checkpoint: 153") != 1 || string(again.State) != state {
		t.Fatal("increment is not stable across identical renders")
	}
}

// TestU13_RefuseAmbiguousCurrent proves the renderer refuses ambiguous CURRENT
// identity and ambiguous task status instead of carrying predecessor
// instructions forward.
func TestU13_RefuseAmbiguousCurrent(t *testing.T) {
	duplicate := u13GoldenInputs()
	duplicate.StateContent = u13GoldenState() + "## CURRENT\nTask: OTHER-TASK\nStatus: IN_PROGRESS\n"
	if _, err := renderSuccessorOutputs(duplicate); err == nil || !strings.Contains(err.Error(), "duplicate CURRENT") {
		t.Fatalf("duplicate CURRENT must be refused, got %v", err)
	}

	twoTasks := u13GoldenInputs()
	twoTasks.StateContent = strings.Replace(u13GoldenState(),
		"Task: "+u13Current+"\n", "Task: "+u13Current+"\nTask: OTHER-TASK\n", 1)
	if _, err := renderSuccessorOutputs(twoTasks); err == nil || !strings.Contains(err.Error(), "ambiguous CURRENT task") {
		t.Fatalf("ambiguous CURRENT task must be refused, got %v", err)
	}

	twoStatuses := u13GoldenInputs()
	twoStatuses.PriorTaskContent = []byte("# record\nStatus: IN_PROGRESS\nStatus: READY\n")
	if _, err := renderSuccessorOutputs(twoStatuses); err == nil || !strings.Contains(err.Error(), "ambiguous task status") {
		t.Fatalf("ambiguous task status must be refused, got %v", err)
	}

	// Missing captured inputs fail closed with no partial outputs.
	noBinding := u13GoldenInputs()
	noBinding.Binding = nil
	if _, err := renderSuccessorOutputs(noBinding); err == nil {
		t.Fatal("missing binding must be refused")
	}
	noNext := u13GoldenInputs()
	noNext.NextTask = ""
	if _, err := renderSuccessorOutputs(noNext); err == nil {
		t.Fatal("missing successor must be refused")
	}
	noCurrent := u13GoldenInputs()
	noCurrent.CurrentTask = ""
	if _, err := renderSuccessorOutputs(noCurrent); err == nil {
		t.Fatal("missing CURRENT identity must be refused")
	}
	zeroCP := u13GoldenInputs()
	zeroCP.CheckpointNumber = 0
	if _, err := renderSuccessorOutputs(zeroCP); err == nil {
		t.Fatal("non-positive checkpoint must be refused")
	}
}

// TestU13_WrongSuccessorRefused proves the renderer refuses a successor that
// contradicts the captured CURRENT identity rather than advancing to it.
func TestU13_WrongSuccessorRefused(t *testing.T) {
	in := u13GoldenInputs()
	// The state's CURRENT names MT14-PREV-TASK; claiming a different CURRENT
	// while rendering is a wrong-successor contradiction and must fail.
	in.CurrentTask = "MT14-OTHER"
	if _, err := renderSuccessorOutputs(in); err == nil || !strings.Contains(err.Error(), "ambiguous CURRENT task") {
		t.Fatalf("wrong successor identity must be refused, got %v", err)
	}

	// A record without any status gains the completion status; one with a
	// single status is rewritten exactly once.
	prior, err := renderCompletedTaskRecord([]byte("# bare record\n"))
	if err != nil {
		t.Fatalf("bare record: %v", err)
	}
	if string(prior) != "# bare record\n\nStatus: COMPLETE\n" {
		t.Fatalf("bare record rendering mismatch: %q", prior)
	}
}