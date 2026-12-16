package v3

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mt15git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestMT15_S1_01_MissingTrustedTargetBlocksBeforeFetch(t *testing.T) {
	// Repro of CP153 S1-01: omitted trusted target must not return READY.
	root := t.TempDir()
	remote := filepath.Join(t.TempDir(), "tamzrod", "operation_cwal.git")
	if err := os.MkdirAll(filepath.Dir(remote), 0o755); err != nil {
		t.Fatal(err)
	}
	mt15git(t, filepath.Dir(remote), "init", "--bare", remote)
	mt15git(t, filepath.Dir(remote), "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/v3-preparation")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	mt15git(t, root, "init")
	mt15git(t, root, "checkout", "-b", "v3-preparation")
	mt15git(t, root, "config", "user.email", "t@t")
	mt15git(t, root, "config", "user.name", "t")
	mt15git(t, root, "remote", "add", "origin", remote)
	if err := os.MkdirAll(filepath.Join(root, "workflow/v3/tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "planning"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".cwal/\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "planning/V3-RUNTIME-FIRST-ROADMAP.md"), []byte("# roadmap\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "workflow/v3/tasks/T1.md"), []byte("# T1\nPackage: V3-P001\nStatus: IN_PROGRESS\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "workflow/v3/state.md"), []byte("Version: 3\nPackage ID: V3-P001\nStatus: TASK_IN_PROGRESS\nExecution: ARMED_AUTONOMOUS\nCheckpoint: 1\nTarget repository: tamzrod/operation_cwal\nBranch: v3-preparation\nTrusted upstream: origin/v3-preparation\nAuthority: ARMED_AUTONOMOUS\n## CURRENT\nTask: T1\nStatus: IN_PROGRESS\nTask record: workflow/v3/tasks/T1.md\n"), 0644); err != nil {
		t.Fatal(err)
	}
	mt15git(t, root, "add", "-A")
	mt15git(t, root, "commit", "-m", "baseline")
	mt15git(t, root, "push", "-u", "origin", "v3-preparation")

	// point to wrong remote but keep branch/upstream identity in state
	wrong := filepath.Join(t.TempDir(), "wrong", "other.git")
	if err := os.MkdirAll(filepath.Dir(wrong), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(remote, wrong); err != nil {
		t.Fatal(err)
	}
	mt15git(t, root, "remote", "set-url", "origin", wrong)

	t.Chdir(root)
	cfg := &BootstrapConfig{PackageID: "V3-P001", Branch: "v3-preparation", TrustedUpstream: "origin/v3-preparation", AttemptID: "A", WriterID: "w1", SessionID: "s1", TargetTokens: 20000, WarningTokens: 16000}
	// Omitted trusted target must block before fetch/registration.
	_, err := Initialize(cfg, execBootstrapCommandRunner{})
	if err == nil || !strings.Contains(err.Error(), "missing trusted target") {
		t.Fatalf("expected missing trusted target block, got err=%v", err)
	}
	// No attempt record written.
	entries, _ := os.ReadDir(filepath.Join(root, ".cwal", "attempts"))
	if len(entries) != 0 {
		t.Fatalf("expected no attempt writes, got %v", entries)
	}

	// Explicit correct trusted target still blocks wrong repo (control preserved).
	cfg.TrustedRepository = "tamzrod/operation_cwal"
	_, err = Initialize(cfg, execBootstrapCommandRunner{})
	if err == nil || !strings.Contains(err.Error(), "unexpected repository") {
		t.Fatalf("expected unexpected repository block, got err=%v", err)
	}
}

func TestMT15_S2_01_MissingOrForeignOwnershipBlocked(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "workflow/v3/tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Candidate and dependency both missing package ownership.
	if err := os.WriteFile(filepath.Join(root, "workflow/v3/tasks/T1.md"), []byte("Status: PROMOTED\n## Dependencies\n- [x] DEP\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "workflow/v3/tasks/DEP.md"), []byte("Status: COMPLETE\n"), 0644); err != nil {
		t.Fatal(err)
	}
	sel := NewEligibleTaskSelector(root)
	sel.SetQueuedObjectives([]string{"T1"})
	ps := &PackageState{PackageID: "V3-P001", Authority: AuthorityArmedAutonomous}
	elig, err := sel.CheckEligibility(ps, "T1")
	if err != nil {
		t.Fatal(err)
	}
	if elig.IsEligible() {
		t.Fatalf("expected ineligible, got eligible")
	}
	joined := strings.Join(elig.Blockers, " | ")
	if !strings.Contains(joined, "missing package ownership") {
		t.Fatalf("expected missing package ownership blocker, got %v", elig.Blockers)
	}

	// Foreign ownership rejected.
	if err := os.WriteFile(filepath.Join(root, "workflow/v3/tasks/T2.md"), []byte("Status: PROMOTED\nPackage: OTHER\n"), 0644); err != nil {
		t.Fatal(err)
	}
	elig2, err := sel.CheckEligibility(ps, "T2")
	if err != nil {
		t.Fatal(err)
	}
	if elig2.IsEligible() || !strings.Contains(strings.Join(elig2.Blockers, " | "), "does not match state package") {
		t.Fatalf("expected foreign ownership block, got eligible=%v blockers=%v", elig2.IsEligible(), elig2.Blockers)
	}

	// Declared matching ownership remains selectable.
	if err := os.WriteFile(filepath.Join(root, "workflow/v3/tasks/T3.md"), []byte("Status: PROMOTED\nPackage: V3-P001\n## Dependencies\n- [x] DEP2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "workflow/v3/tasks/DEP2.md"), []byte("Status: COMPLETE\nPackage: V3-P001\n"), 0644); err != nil {
		t.Fatal(err)
	}
	elig3, err := sel.CheckEligibility(ps, "T3")
	if err != nil {
		t.Fatal(err)
	}
	if !elig3.IsEligible() {
		t.Fatalf("expected eligible with declared matching ownership, got blockers=%v", elig3.Blockers)
	}
}
