package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// L09 hermetic coverage for the publication-guard unit (learning_publication.go)
// and the a04f17b learning-ledger branch of extractCheckpointIdentity, with
// matched controls per M1. Fixtures are disposable temp trees; no network, no
// Git, no checkout mutation.

const (
	pubLesson    = "L09"
	pubID        = "V3-ROAD-002-L09-ATTEMPT-1"
	pubNumber    = 205
	pubRegSHA    = "1111111111111111111111111111111111111111"
	pubParentSHA = "2222222222222222222222222222222222222222"
)

// pubLedger builds a governance-style narrative Attempt ledger. tail carries
// the registration and (for the published state) completion evidence.
func pubLedger(tail string) string {
	return "V3-ROAD-002-L08-ATTEMPT-1 completed at CP204 (baseline); " +
		pubID + " registered locally at parent " + pubParentSHA + tail
}

// writePubTree materializes a coherent candidate tree for LearningPublication.
func writePubTree(t *testing.T, dir string) {
	t.Helper()
	reg := "# CWAL V3 State\n" +
		"Version: 3\nPackage ID: V3-P001\nStatus: TASK_IN_PROGRESS\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 204\n\n" +
		"## CURRENT\n" +
		"Task: " + learningTask + "\nStatus: IN_PROGRESS\n" +
		"Task record: workflow/v3/tasks/" + learningTask + ".md\n" +
		"Microtask: L09 evidence-driven backlog disposition\n" +
		"Attempt: " + pubLedger(" before mutation.") + "\n" +
		"Next action: Execute L09 now under versions/v3/EXECUTE.md; probe.\n" +
		"HEAD: " + pubRegSHA + "\n\n" +
		"## Checkpoint\nCheckpoint record: workflow/v3/checkpoints/CP204.md\n"
	state := "# CWAL V3 State\n" +
		"Version: 3\nPackage ID: V3-P001\nStatus: TASK_IN_PROGRESS\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 205\n\n" +
		"## CURRENT\n" +
		"Task: " + learningTask + "\nStatus: IN_PROGRESS\n" +
		"Task record: workflow/v3/tasks/" + learningTask + ".md\n" +
		"Microtask: L10 closure assessment\n" +
		"Attempt: " + pubLedger(" before mutation and completed at CP205 (evidence).") + "\n" +
		"Next action: Execute L10 now under versions/v3/EXECUTE.md; close.\n" +
		"HEAD: " + pubRegSHA + "\n\n" +
		"## Checkpoint\nCheckpoint record: workflow/v3/checkpoints/CP205.md\n"
	record := "# CP205 — fixture\n\n" +
		"Attempt " + pubID + " registered locally at parent " + pubParentSHA +
		" (registration commit " + pubRegSHA + ") before mutation, then completed.\n\n" +
		"Evidence: fixture.\n\nSuccessor: L10 closure assessment.\n"
	task := "# V3-P001 — Recursive learning\n\n" +
		"L09 completed at CP205 (" + pubID + "): fixture evidence. Successor: L10 closure assessment.\n"
	files := map[string]string{
		"state.md":                            state,
		"registration.md":                     reg,
		"tasks/" + learningTask + ".md":       task,
		"checkpoints/CP205.md":                record,
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
}

func mutatePubFile(t *testing.T, dir, name, old, new string) {
	t.Helper()
	path := filepath.Join(dir, name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("mutation anchor %q not found in %s", old, name)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), old, new, 1)), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// TestLearningPublication_CoherentTreeAccepted pins the success path: a tree
// coherent with its registration is accepted and the corrected state is both
// returned and persisted. Matched control for every rejection case below.
func TestLearningPublication_CoherentTreeAccepted(t *testing.T) {
	dir := t.TempDir()
	writePubTree(t, dir)
	fixed, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err != nil {
		t.Fatalf("LearningPublication() failed for coherent tree: %v", err)
	}
	if !strings.Contains(string(fixed), "Checkpoint: 205") {
		t.Errorf("corrected state lacks Checkpoint: 205")
	}
	onDisk, err := os.ReadFile(filepath.Join(dir, "state.md"))
	if err != nil {
		t.Fatalf("read corrected state: %v", err)
	}
	if string(onDisk) != string(fixed) {
		t.Errorf("corrected state not persisted to disk")
	}
}

// TestLearningPublication_WrongHeadRejected pins fail-closed registration
// binding: a tree whose HEAD does not name the registration commit is refused.
func TestLearningPublication_WrongHeadRejected(t *testing.T) {
	dir := t.TempDir()
	writePubTree(t, dir)
	mutatePubFile(t, dir, "state.md", "HEAD: "+pubRegSHA, "HEAD: "+strings.Repeat("9", 40))
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "registration or checkpoint parent mismatch") {
		t.Errorf("expected registration/parent mismatch rejection, got %v", err)
	}
}

// TestLearningPublication_AmbiguousRecordAttemptRejected pins that a record
// naming more than one attempt ID cannot establish which attempt it publishes.
func TestLearningPublication_AmbiguousRecordAttemptRejected(t *testing.T) {
	dir := t.TempDir()
	writePubTree(t, dir)
	path := filepath.Join(dir, "checkpoints/CP205.md")
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(data, []byte("\nSee V3-ROAD-002-L08-ATTEMPT-1.\n")...), 0644); err != nil {
		t.Fatalf("append: %v", err)
	}
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "ambiguous checkpoint attempt") {
		t.Errorf("expected ambiguous-attempt rejection, got %v", err)
	}
}

// TestLearningPublication_MissingCompletionEvidenceRejected pins that a state
// ledger without the CP205 completion evidence cannot claim completion.
func TestLearningPublication_MissingCompletionEvidenceRejected(t *testing.T) {
	dir := t.TempDir()
	writePubTree(t, dir)
	mutatePubFile(t, dir, "state.md",
		" before mutation and completed at CP205 (evidence).", " before mutation.")
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "completed attempt does not match registration") {
		t.Errorf("expected completion-evidence rejection, got %v", err)
	}
}

// TestLearningPublication_SuccessorEqualsLessonRejected pins that the successor
// must differ from the completed lesson.
func TestLearningPublication_SuccessorEqualsLessonRejected(t *testing.T) {
	dir := t.TempDir()
	writePubTree(t, dir)
	mutatePubFile(t, dir, "state.md", "Microtask: L10 closure assessment", "Microtask: L09 closure assessment")
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "successor mismatch") {
		t.Errorf("expected successor-mismatch rejection, got %v", err)
	}
}

// TestLearningPublication_DuplicateCheckpointRecordRejected pins fail-closed
// handling of a duplicated checkpoint-record pointer.
func TestLearningPublication_DuplicateCheckpointRecordRejected(t *testing.T) {
	dir := t.TempDir()
	writePubTree(t, dir)
	path := filepath.Join(dir, "state.md")
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(data, []byte("\nCheckpoint record: workflow/v3/checkpoints/CP205.md\n")...), 0644); err != nil {
		t.Fatalf("append: %v", err)
	}
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "duplicate Checkpoint record") {
		t.Errorf("expected duplicate-field rejection, got %v", err)
	}
}

// TestLearningPublication_MissingCheckpointFieldInserted pins the correction
// path: a state missing its checkpoint number is corrected by insertion at the
// unique anchor and revalidated. Matched control: the coherent tree above needs
// no insertion.
func TestLearningPublication_MissingCheckpointFieldInserted(t *testing.T) {
	dir := t.TempDir()
	writePubTree(t, dir)
	mutatePubFile(t, dir, "state.md", "Execution: ARMED_AUTONOMOUS\nCheckpoint: 205\n", "Execution: ARMED_AUTONOMOUS\n")
	fixed, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err != nil {
		t.Fatalf("LearningPublication() failed for missing-checkpoint tree: %v", err)
	}
	if !strings.Contains(string(fixed), "Execution: ARMED_AUTONOMOUS\nCheckpoint: 205\n") {
		t.Errorf("checkpoint number not inserted after anchor; got:\n%s", fixed)
	}
}

// TestLearningPublication_InvalidIdentityRejected pins input validation of the
// publication identity itself.
func TestLearningPublication_InvalidIdentityRejected(t *testing.T) {
	dir := t.TempDir()
	writePubTree(t, dir)
	if _, err := LearningPublication(dir, 1, pubRegSHA, pubParentSHA); err == nil ||
		!strings.Contains(err.Error(), "invalid publication identity") {
		t.Errorf("expected invalid-identity rejection for number<=1, got %v", err)
	}
	if _, err := LearningPublication(dir, pubNumber, "not-a-sha", pubParentSHA); err == nil ||
		!strings.Contains(err.Error(), "invalid publication identity") {
		t.Errorf("expected invalid-identity rejection for non-hex registration, got %v", err)
	}
}

// TestExtractCheckpointIdentity_LearningLedgerLastIDWins pins the L05-F4
// reconciliation: a narrative learning ledger resolves to the final attempt ID's
// ordinal. Matched control: the same ledger truncated to its first entry parses
// identically (ordinal 1), isolating last-ID selection from free-text numbers.
func TestExtractCheckpointIdentity_LearningLedgerLastIDWins(t *testing.T) {
	content := func(ledger string) string {
		return "# CWAL V3 State\nVersion: 3\nPackage ID: V3-P001\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 205\n\n" +
			"## CURRENT\nTask: " + learningTask + "\nStatus: IN_PROGRESS\nAttempt: " + ledger + "\n"
	}
	full := content(pubLedger(" before mutation and completed at CP205 (evidence)."))
	identity, err := extractCheckpointIdentity(full)
	if err != nil {
		t.Fatalf("extractCheckpointIdentity() failed for narrative ledger: %v", err)
	}
	if !identity.HasAttempt || identity.Attempt != 1 {
		t.Errorf("expected attempt 1 from final ledger ID, got %d (hasAttempt=%v)", identity.Attempt, identity.HasAttempt)
	}
	first := content("V3-ROAD-002-L08-ATTEMPT-1 completed at CP204 (baseline).")
	identity, err = extractCheckpointIdentity(first)
	if err != nil {
		t.Fatalf("extractCheckpointIdentity() failed for single-entry ledger: %v", err)
	}
	if !identity.HasAttempt || identity.Attempt != 1 {
		t.Errorf("matched control: expected attempt 1, got %d", identity.Attempt)
	}
}

// TestExtractCheckpointIdentity_LearningLedgerOrdinalFromID pins that the
// ordinal comes from the final attempt ID, never from numbers in free text
// (checkpoint numbers and lesson IDs in the narrative must not leak through).
func TestExtractCheckpointIdentity_LearningLedgerOrdinalFromID(t *testing.T) {
	content := "# CWAL V3 State\nVersion: 3\nPackage ID: V3-P001\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 205\n\n" +
		"## CURRENT\nTask: " + learningTask + "\nStatus: IN_PROGRESS\n" +
		"Attempt: V3-ROAD-002-L08-ATTEMPT-1 completed at CP204; V3-ROAD-002-L09-ATTEMPT-2 registered locally at parent " +
		pubParentSHA + " before mutation.\n"
	identity, err := extractCheckpointIdentity(content)
	if err != nil {
		t.Fatalf("extractCheckpointIdentity() failed: %v", err)
	}
	if !identity.HasAttempt || identity.Attempt != 2 {
		t.Errorf("expected attempt 2 from final ID, got %d (hasAttempt=%v)", identity.Attempt, identity.HasAttempt)
	}
}

// TestExtractCheckpointIdentity_LearningLedgerNoValidIDFailsClosed pins that a
// learning ledger without any well-formed attempt ID is refused, never guessed.
func TestExtractCheckpointIdentity_LearningLedgerNoValidIDFailsClosed(t *testing.T) {
	content := "# CWAL V3 State\nVersion: 3\nPackage ID: V3-P001\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 205\n\n" +
		"## CURRENT\nTask: " + learningTask + "\nStatus: IN_PROGRESS\nAttempt: V3-ROAD-002- broken ledger\n"
	_, err := extractCheckpointIdentity(content)
	if err == nil || !strings.Contains(err.Error(), "invalid learning ledger") {
		t.Errorf("expected invalid-learning-ledger error, got %v", err)
	}
}

// TestExtractCheckpointIdentity_NonLearningNarrativeFailsClosed pins that the
// ledger branch is scoped to the learning task: a narrative Attempt under any
// other CURRENT task fails closed instead of misparsing. Matched control: the
// identical narrative under the learning task parses.
func TestExtractCheckpointIdentity_NonLearningNarrativeFailsClosed(t *testing.T) {
	content := func(task string) string {
		return "# CWAL V3 State\nVersion: 3\nPackage ID: V3-P001\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 205\n\n" +
			"## CURRENT\nTask: " + task + "\nStatus: IN_PROGRESS\nAttempt: " + pubLedger(" before mutation.") + "\n"
	}
	if _, err := extractCheckpointIdentity(content("V3-P001-OTHER-TASK")); err == nil ||
		!strings.Contains(err.Error(), "invalid attempt number") {
		t.Errorf("expected fail-closed numeric-parse error for non-learning narrative, got %v", err)
	}
	if _, err := extractCheckpointIdentity(content(learningTask)); err != nil {
		t.Errorf("matched control: learning-task narrative should parse, got %v", err)
	}
}

// TestValidateCheckpointConsistency_LearningNarrativeState pins the full
// reconciliation path end to end through the exported validator: a governance
// state carrying narrative Attempt history validates without error.
func TestValidateCheckpointConsistency_LearningNarrativeState(t *testing.T) {
	dir := t.TempDir()
	state := "# CWAL V3 State\nVersion: 3\nPackage ID: V3-P001\nStatus: TASK_IN_PROGRESS\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 205\n\n" +
		"## CURRENT\nTask: " + learningTask + "\nStatus: IN_PROGRESS\nAttempt: " +
		pubLedger(" before mutation and completed at CP205 (evidence).") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "state.md"), []byte(state), 0644); err != nil {
		t.Fatalf("write state: %v", err)
	}
	tasks := filepath.Join(dir, "tasks")
	if err := os.MkdirAll(tasks, 0755); err != nil {
		t.Fatalf("mkdir tasks: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tasks, learningTask+".md"), []byte("# task\n"), 0644); err != nil {
		t.Fatalf("write task record: %v", err)
	}
	if err := ValidateCheckpointConsistency(dir); err != nil {
		t.Errorf("ValidateCheckpointConsistency() failed for narrative learning state: %v", err)
	}
}

// L13 compacted-ledger coverage. The compacted form replaces the historical
// ledger with a pointer whose final entry is the registered attempt verbatim
// plus completion evidence; the registration snapshot still pins the full
// ledger immutably. Matched control: TestLearningPublication_CoherentTreeAccepted
// pins the legacy full-ledger form, and every rejection below has its accepted
// counterpart here.

// pubCompactedLedger builds the canonical compacted Attempt field for the
// fixture lesson: final entry verbatim + completion evidence + pointer.
func pubCompactedLedger(tail string) string {
	return pubID + " registered locally at parent " + pubParentSHA + tail +
		"; historical ledger preserved in workflow/v3/tasks/" + learningTask +
		".md and checkpoint records CP197–CP204."
}

// writeCompactedPubTree materializes a coherent candidate tree whose completed
// state carries the compacted ledger form.
func writeCompactedPubTree(t *testing.T, dir string) {
	t.Helper()
	writePubTree(t, dir)
	mutatePubFile(t, dir, "state.md",
		"Attempt: "+pubLedger(" before mutation and completed at CP205 (evidence)."),
		"Attempt: "+pubCompactedLedger(" before mutation and completed at CP205 (evidence)"))
}

// TestLearningPublication_CompactedLedgerAccepted pins the L13 extension: a
// tree whose completed ledger is compacted to a pointer with the registered
// final entry verbatim plus completion evidence is accepted. Matched control:
// the legacy full-ledger form (TestLearningPublication_CoherentTreeAccepted).
func TestLearningPublication_CompactedLedgerAccepted(t *testing.T) {
	dir := t.TempDir()
	writeCompactedPubTree(t, dir)
	fixed, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err != nil {
		t.Fatalf("LearningPublication() failed for compacted-ledger tree: %v", err)
	}
	if !strings.Contains(string(fixed), "Attempt: "+pubCompactedLedger(" before mutation and completed at CP205 (evidence)")) {
		t.Errorf("corrected state lost the compacted ledger; got:\n%s", fixed)
	}
}

// TestLearningPublication_CompactedLedgerWrongParentRejected pins that a
// compacted final entry naming a parent other than the bound registration
// parent is refused. Matched control: the correct-parent tree above.
func TestLearningPublication_CompactedLedgerWrongParentRejected(t *testing.T) {
	dir := t.TempDir()
	writeCompactedPubTree(t, dir)
	mutatePubFile(t, dir, "state.md",
		pubID+" registered locally at parent "+pubParentSHA+" before mutation and completed at CP205 (evidence)",
		pubID+" registered locally at parent "+strings.Repeat("9", 40)+" before mutation and completed at CP205 (evidence)")
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "completed attempt does not match registration") {
		t.Errorf("expected wrong-parent rejection, got %v", err)
	}
}

// TestLearningPublication_CompactedLedgerMissingCompletionRejected pins that a
// compacted ledger without the CP205 completion evidence cannot claim
// completion. Matched control: the accepted compacted tree above.
func TestLearningPublication_CompactedLedgerMissingCompletionRejected(t *testing.T) {
	dir := t.TempDir()
	writeCompactedPubTree(t, dir)
	mutatePubFile(t, dir, "state.md",
		" before mutation and completed at CP205 (evidence); historical ledger preserved",
		" before mutation; historical ledger preserved")
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "completed attempt does not match registration") {
		t.Errorf("expected missing-completion rejection, got %v", err)
	}
}

// TestLearningPublication_CompactedLedgerPointerRepeatingIDRejected pins that a
// pointer repeating the attempt ID fails the single-occurrence check. Matched
// control: the accepted compacted tree above.
func TestLearningPublication_CompactedLedgerPointerRepeatingIDRejected(t *testing.T) {
	dir := t.TempDir()
	writeCompactedPubTree(t, dir)
	mutatePubFile(t, dir, "state.md",
		"; historical ledger preserved in workflow/v3/tasks/",
		"; see "+pubID+"; historical ledger preserved in workflow/v3/tasks/")
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "completed attempt does not match registration") {
		t.Errorf("expected repeated-ID rejection, got %v", err)
	}
}

// TestLearningPublication_CompactedLedgerPointerLaterIDRejected pins that a
// pointer smuggling a later learning ID fails the last-ID-wins check. Matched
// control: the accepted compacted tree above.
func TestLearningPublication_CompactedLedgerPointerLaterIDRejected(t *testing.T) {
	dir := t.TempDir()
	writeCompactedPubTree(t, dir)
	mutatePubFile(t, dir, "state.md",
		"; historical ledger preserved in workflow/v3/tasks/",
		"; superseded by V3-ROAD-002-L10-ATTEMPT-1; historical ledger preserved in workflow/v3/tasks/")
	_, err := LearningPublication(dir, pubNumber, pubRegSHA, pubParentSHA)
	if err == nil || !strings.Contains(err.Error(), "conflicting completion evidence") {
		t.Errorf("expected later-ID rejection, got %v", err)
	}
}

// TestExtractCheckpointIdentity_CompactedLedgerResolvesFinalOrdinal pins the
// R10-preserving contract: the compacted ledger form resolves through
// extractCheckpointIdentity to the final entry's ordinal. Matched control: the
// legacy full-ledger form parses identically (TestExtractCheckpointIdentity_
// LearningLedgerLastIDWins).
func TestExtractCheckpointIdentity_CompactedLedgerResolvesFinalOrdinal(t *testing.T) {
	content := "# CWAL V3 State\nVersion: 3\nPackage ID: V3-P001\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 205\n\n" +
		"## CURRENT\nTask: " + learningTask + "\nStatus: IN_PROGRESS\nAttempt: " +
		pubCompactedLedger(" before mutation and completed at CP205 (evidence)") + "\n"
	identity, err := extractCheckpointIdentity(content)
	if err != nil {
		t.Fatalf("extractCheckpointIdentity() failed for compacted ledger: %v", err)
	}
	if !identity.HasAttempt || identity.Attempt != 1 {
		t.Errorf("expected attempt 1 from compacted final ID, got %d (hasAttempt=%v)", identity.Attempt, identity.HasAttempt)
	}
}

// TestValidateCheckpointConsistency_CompactedLedgerState pins the end-to-end
// reconciliation path for a governance state carrying the compacted ledger.
// Matched control: TestValidateCheckpointConsistency_LearningNarrativeState.
func TestValidateCheckpointConsistency_CompactedLedgerState(t *testing.T) {
	dir := t.TempDir()
	state := "# CWAL V3 State\nVersion: 3\nPackage ID: V3-P001\nStatus: TASK_IN_PROGRESS\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 205\n\n" +
		"## CURRENT\nTask: " + learningTask + "\nStatus: IN_PROGRESS\nAttempt: " +
		pubCompactedLedger(" before mutation and completed at CP205 (evidence)") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "state.md"), []byte(state), 0644); err != nil {
		t.Fatalf("write state: %v", err)
	}
	tasks := filepath.Join(dir, "tasks")
	if err := os.MkdirAll(tasks, 0755); err != nil {
		t.Fatalf("mkdir tasks: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tasks, learningTask+".md"), []byte("# task\n"), 0644); err != nil {
		t.Fatalf("write task record: %v", err)
	}
	if err := ValidateCheckpointConsistency(dir); err != nil {
		t.Errorf("ValidateCheckpointConsistency() failed for compacted learning state: %v", err)
	}
}