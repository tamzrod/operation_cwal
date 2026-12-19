package v3

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// MT16 — Writer exclusion and interrupted-attempt reconciliation (S1-02, S1-03).
//
// S1-02: distinct attempts bypass writer exclusion. The production registration
// path must enforce package-wide (package + CURRENT) writer exclusion across
// processes: while an active attempt exists for the same package/CURRENT, a
// second distinct attempt is blocked without mutation, and distinct IDs cannot
// bypass the exclusion.
//
// S1-03: stale baseline accepted on registration/reconciliation. A changed
// HEAD/baseline or writer mismatch must be detected and require explicit
// reconciliation, not silent READY. An existing same-attempt resume remains
// valid only when identity matches (including the baseline).

func mt16Config(attemptID, writerID string) *BootstrapConfig {
	return &BootstrapConfig{
		PackageID:         "V3-P001",
		Branch:            "v3-preparation",
		TrustedUpstream:   "origin/v3-preparation",
		TrustedRepository: "tamzrod/operation_cwal",
		TargetTokens:      20000,
		WarningTokens:     16000,
		AttemptID:         attemptID,
		WriterID:          writerID,
		SessionID:         "mt16-session",
	}
}

func mt16AttemptPath(root, attemptID string) string {
	return filepath.Join(root, ".cwal", "attempts", attemptID+".json")
}

func mt16ReadAttemptBytes(t *testing.T, root, attemptID string) []byte {
	t.Helper()
	data, err := os.ReadFile(mt16AttemptPath(root, attemptID))
	if err != nil {
		t.Fatalf("read attempt record %s: %v", attemptID, err)
	}
	return data
}

// TestMT16_S1_02_DistinctAttemptBlockedWhileActiveAttemptExists reproduces
// CP153 S1-02 through the production bootstrap path: writer B retrying under a
// distinct attempt ID while writer A's attempt remains active for the same
// package and CURRENT must be blocked without mutation. Distinct IDs cannot
// bypass the exclusion, and the exclusion is durable across process boundaries.
func TestMT16_S1_02_DistinctAttemptBlockedWhileActiveAttemptExists(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	t.Chdir(root)

	// Writer A registers attempt MT16-A through the production path.
	if _, err := Initialize(mt16Config("MT16-A", "writer-a"), execBootstrapCommandRunner{}); err != nil {
		t.Fatalf("first writer registration failed: %v", err)
	}
	beforeA := mt16ReadAttemptBytes(t, root, "MT16-A")

	// Writer B retries under a distinct attempt ID for the same package/CURRENT.
	_, err := Initialize(mt16Config("MT16-B", "writer-b"), execBootstrapCommandRunner{})
	if err == nil || !strings.Contains(err.Error(), "writer exclusion") {
		t.Fatalf("expected writer exclusion block for distinct attempt, got err=%v", err)
	}

	// Blocked without mutation: no record for the distinct attempt, and the
	// active attempt's durable bytes are untouched.
	if _, statErr := os.Stat(mt16AttemptPath(root, "MT16-B")); !os.IsNotExist(statErr) {
		t.Fatalf("distinct attempt must not write a provenance record; stat err=%v", statErr)
	}
	afterA := mt16ReadAttemptBytes(t, root, "MT16-A")
	if string(afterA) != string(beforeA) {
		t.Fatalf("active attempt record mutated by blocked distinct attempt:\nbefore=%s\nafter=%s", beforeA, afterA)
	}

	// Cross-process durability: a separate process retrying under yet another
	// distinct ID is blocked by the same durable exclusion.
	res := runMT16BootstrapSubprocess(t, root, "MT16-C", "writer-c")
	if res.OK || !strings.Contains(res.Error, "writer exclusion") {
		t.Fatalf("cross-process distinct attempt must be blocked by writer exclusion, got ok=%t err=%q", res.OK, res.Error)
	}

	// Same-attempt resume with matching identity remains valid (idempotent).
	if _, err := Initialize(mt16Config("MT16-A", "writer-a"), execBootstrapCommandRunner{}); err != nil {
		t.Fatalf("same-attempt resume with matching identity must remain valid: %v", err)
	}

	// Same attempt ID with a conflicting writer is still rejected (MT10 control).
	if _, err := Initialize(mt16Config("MT16-A", "writer-x"), execBootstrapCommandRunner{}); err == nil || !strings.Contains(err.Error(), "conflicting identity") {
		t.Fatalf("conflicting writer for same attempt must be rejected, got err=%v", err)
	}
}

// TestMT16_S1_03_StaleBaselineCannotRegisterOrReuseAsReady reproduces CP153
// S1-03: after registering an attempt, changing task records and synchronizing
// a new HEAD at the same CURRENT and checkpoint, the original writer must not
// silently receive READY. The stale baseline requires explicit reconciliation.
func TestMT16_S1_03_StaleBaselineCannotRegisterOrReuseAsReady(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	t.Chdir(root)

	// Register attempt MT16-E at the original HEAD.
	if _, err := Initialize(mt16Config("MT16-E", "writer-e"), execBootstrapCommandRunner{}); err != nil {
		t.Fatalf("initial registration failed: %v", err)
	}
	originalHead := mt10Head(t, root)

	// Change task records and synchronize a new HEAD at the same CURRENT and
	// checkpoint (commit + push keeps the checkout clean and synchronized).
	mt10WriteFile(t, root, "workflow/v3/tasks/MT10-TASK.md", "# MT10 task record\nPackage: V3-P001\nStatus: IN_PROGRESS\nRevised baseline\n")
	mt10RunGit(t, root, "add", "-A")
	mt10RunGit(t, root, "commit", "-m", "advance baseline at same CURRENT")
	mt10RunGit(t, root, "push", "origin", "v3-preparation")
	newHead := mt10Head(t, root)
	if newHead == originalHead {
		t.Fatalf("fixture must advance HEAD; both are %s", originalHead)
	}

	// The original writer re-registering the same attempt after the synchronized
	// HEAD change must not silently receive READY.
	_, err := Initialize(mt16Config("MT16-E", "writer-e"), execBootstrapCommandRunner{})
	if err == nil || !strings.Contains(err.Error(), "stale baseline") {
		t.Fatalf("expected stale baseline block after synchronized HEAD change, got err=%v", err)
	}

	// A distinct attempt cannot bypass the exclusion while MT16-E is active,
	// even though the baseline has changed.
	if _, err := Initialize(mt16Config("MT16-F", "writer-f"), execBootstrapCommandRunner{}); err == nil || !strings.Contains(err.Error(), "writer exclusion") {
		t.Fatalf("distinct attempt must remain blocked by writer exclusion, got err=%v", err)
	}

	// Explicit reconciliation is the only path forward: it records the new
	// baseline and reason durably, after which the same-attempt resume with
	// matching identity becomes valid again.
	store := NewProvenanceStore(filepath.Join(root, ".cwal"))
	reconciled, err := store.ReconcileAttempt("MT16-E", newHead, "owner-authorized reconciliation after synchronized HEAD change")
	if err != nil {
		t.Fatalf("explicit reconciliation failed: %v", err)
	}
	if reconciled.BaselineSHA != newHead || reconciled.ReconciliationNote == "" || reconciled.ReconciledAt.IsZero() {
		t.Fatalf("reconciliation not durably recorded: %+v", reconciled)
	}

	if _, err := Initialize(mt16Config("MT16-E", "writer-e"), execBootstrapCommandRunner{}); err != nil {
		t.Fatalf("same-attempt resume after explicit reconciliation must be valid: %v", err)
	}
}

// TestMT16_ReconcileAttemptRequiresExplicitInputs proves reconciliation is
// explicit and bounded: it requires a non-empty baseline and reason, applies
// only to an active attempt, and never touches unknown or closed records.
func TestMT16_ReconcileAttemptRequiresExplicitInputs(t *testing.T) {
	store := NewProvenanceStore(t.TempDir())

	_, err := store.RecordAttemptStart(
		"MT16-R", "MT10-TASK", "V3-P001", 148,
		"tamzrod/operation_cwal", "v3-preparation", "sha-old",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "writer-a", "", "",
	)
	if err != nil {
		t.Fatalf("record attempt: %v", err)
	}

	if _, err := store.ReconcileAttempt("MT16-R", "", "reason"); err == nil || !strings.Contains(err.Error(), "baseline") {
		t.Fatalf("reconciliation without baseline must be rejected, got err=%v", err)
	}
	if _, err := store.ReconcileAttempt("MT16-R", "sha-new", ""); err == nil || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("reconciliation without reason must be rejected, got err=%v", err)
	}
	if _, err := store.ReconcileAttempt("MT16-UNKNOWN", "sha-new", "reason"); err == nil {
		t.Fatal("reconciliation of an unknown attempt must be rejected")
	}

	// A closed attempt cannot be reconciled.
	record, err := store.LoadAttemptProvenance("MT16-R")
	if err != nil {
		t.Fatalf("load record: %v", err)
	}
	if err := store.MarkAttemptComplete(record); err != nil {
		t.Fatalf("mark complete: %v", err)
	}
	if _, err := store.ReconcileAttempt("MT16-R", "sha-new", "reason"); err == nil || !strings.Contains(err.Error(), "not active") {
		t.Fatalf("reconciliation of a closed attempt must be rejected, got err=%v", err)
	}
}

// TestMT16_WriterExclusionDurableAcrossStoreInstances proves the exclusion is
// durable across process boundaries at the store level: a second store instance
// (a fresh process simulation) sees the active attempt and blocks a distinct
// registration without mutation.
func TestMT16_WriterExclusionDurableAcrossStoreInstances(t *testing.T) {
	dir := t.TempDir()
	storeA := NewProvenanceStore(dir)

	_, err := storeA.RecordAttemptStart(
		"MT16-DUR-A", "MT10-TASK", "V3-P001", 148,
		"tamzrod/operation_cwal", "v3-preparation", "sha-a",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "writer-a", "", "",
	)
	if err != nil {
		t.Fatalf("first store registration failed: %v", err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "attempts", "MT16-DUR-A.json"))
	if err != nil {
		t.Fatalf("read record: %v", err)
	}

	// A second store instance over the same durable directory blocks a
	// distinct attempt for the same package/CURRENT.
	storeB := NewProvenanceStore(dir)
	_, err = storeB.RecordAttemptStart(
		"MT16-DUR-B", "MT10-TASK", "V3-P001", 148,
		"tamzrod/operation_cwal", "v3-preparation", "sha-b",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "writer-b", "", "",
	)
	if err == nil || !strings.Contains(err.Error(), "writer exclusion") {
		t.Fatalf("second store instance must enforce writer exclusion, got err=%v", err)
	}

	after, err := os.ReadFile(filepath.Join(dir, "attempts", "MT16-DUR-A.json"))
	if err != nil {
		t.Fatalf("read record after blocked registration: %v", err)
	}
	if string(after) != string(before) {
		t.Fatal("blocked distinct attempt mutated the active record")
	}

	// A different CURRENT task is not held by the active attempt's exclusion.
	if _, err := storeB.RecordAttemptStart(
		"MT16-DUR-C", "OTHER-TASK", "V3-P001", 148,
		"tamzrod/operation_cwal", "v3-preparation", "sha-c",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "writer-b", "", "",
	); err != nil {
		t.Fatalf("distinct CURRENT task must not be blocked by another task's exclusion: %v", err)
	}
}

// TestMT16_RegistrationRequiresBaseline proves the lifecycle gate: an attempt
// cannot be registered without a baseline SHA, because a record without a
// baseline can never be reconciled against a changed HEAD.
func TestMT16_RegistrationRequiresBaseline(t *testing.T) {
	store := NewProvenanceStore(t.TempDir())
	_, err := store.RecordAttemptStart(
		"MT16-NOBASE", "MT10-TASK", "V3-P001", 148,
		"tamzrod/operation_cwal", "v3-preparation", "",
		[]string{"runtime/v3/"}, "ARMED_AUTONOMOUS", "writer-a", "", "",
	)
	if err == nil || !strings.Contains(err.Error(), "baseline") {
		t.Fatalf("expected empty baseline rejection, got err=%v", err)
	}
}

// --- cross-process helper (MT02 pattern) ---

type mt16Result struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func runMT16BootstrapSubprocess(t *testing.T, cwd, attemptID, writerID string) mt16Result {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=TestMT16BootstrapHelperProcess", "--")
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(),
		"MT16_HELPER=1",
		"MT16_ATTEMPT_ID="+attemptID,
		"MT16_WRITER_ID="+writerID,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		// Helper may exit nonzero on bootstrap error; still parse JSON if present.
		_ = err
	}
	var result mt16Result
	lines := strings.Split(string(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") {
			if jsonErr := json.Unmarshal([]byte(line), &result); jsonErr == nil {
				return result
			}
		}
	}
	t.Fatalf("helper process did not return JSON (cwd=%s): %s", cwd, string(out))
	return result
}

func TestMT16BootstrapHelperProcess(t *testing.T) {
	if os.Getenv("MT16_HELPER") != "1" {
		return
	}
	res := mt16Result{}
	_, err := Initialize(mt16Config(
		os.Getenv("MT16_ATTEMPT_ID"),
		os.Getenv("MT16_WRITER_ID"),
	), execBootstrapCommandRunner{})
	if err != nil {
		res.OK = false
		res.Error = err.Error()
	} else {
		res.OK = true
	}
	b, _ := json.Marshal(res)
	fmt.Println(string(b))
}
