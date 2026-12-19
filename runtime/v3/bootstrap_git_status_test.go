package v3

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// initBootstrapGitFixture creates a temporary repository with one commit on a
// branch named work and a local ref named base pointing at the same commit.
func initBootstrapGitFixture(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	runBootstrapGit(t, dir, "init", "-q")
	runBootstrapGit(t, dir, "config", "user.email", "bootstrap-test@example.com")
	runBootstrapGit(t, dir, "config", "user.name", "Bootstrap Test")
	runBootstrapGit(t, dir, "commit", "--allow-empty", "-q", "-m", "init")
	runBootstrapGit(t, dir, "branch", "base")

	return dir
}

func writeBootstrapDirtyFile(dir string) error {
	return os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("dirty\n"), 0o644)
}

func runBootstrapGit(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return string(output)
}

func TestCheckBootstrapGitStatus(t *testing.T) {
	t.Run("local only skips reconciliation", func(t *testing.T) {
		dir := initBootstrapGitFixture(t)
		t.Chdir(dir)

		status, err := checkBootstrapGitStatus(execBootstrapCommandRunner{}, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if status.Dirty || status.Diverged {
			t.Fatalf("expected clean synchronized status, got %+v", status)
		}
	})

	t.Run("synchronized upstream", func(t *testing.T) {
		dir := initBootstrapGitFixture(t)
		t.Chdir(dir)

		status, err := checkBootstrapGitStatus(execBootstrapCommandRunner{}, "base")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if status.Dirty || status.Diverged {
			t.Fatalf("expected clean synchronized status, got %+v", status)
		}
	})

	t.Run("ahead upstream", func(t *testing.T) {
		dir := initBootstrapGitFixture(t)
		runBootstrapGit(t, dir, "commit", "--allow-empty", "-q", "-m", "ahead")
		t.Chdir(dir)

		status, err := checkBootstrapGitStatus(execBootstrapCommandRunner{}, "base")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !status.Diverged {
			t.Fatal("expected diverged status for ahead branch")
		}
		if !strings.Contains(status.DivergenceDetail, "ahead 1") {
			t.Errorf("divergence detail %q does not report ahead count", status.DivergenceDetail)
		}
	})

	t.Run("behind upstream", func(t *testing.T) {
		dir := initBootstrapGitFixture(t)
		runBootstrapGit(t, dir, "checkout", "-q", "base")
		runBootstrapGit(t, dir, "commit", "--allow-empty", "-q", "-m", "base moves")
		runBootstrapGit(t, dir, "checkout", "-q", "-")
		t.Chdir(dir)

		status, err := checkBootstrapGitStatus(execBootstrapCommandRunner{}, "base")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !status.Diverged {
			t.Fatal("expected diverged status for behind branch")
		}
		if !strings.Contains(status.DivergenceDetail, "behind 1") {
			t.Errorf("divergence detail %q does not report behind count", status.DivergenceDetail)
		}
	})

	t.Run("dirty working tree", func(t *testing.T) {
		dir := initBootstrapGitFixture(t)
		if err := writeBootstrapDirtyFile(dir); err != nil {
			t.Fatalf("write dirty file: %v", err)
		}
		t.Chdir(dir)

		status, err := checkBootstrapGitStatus(execBootstrapCommandRunner{}, "base")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !status.Dirty {
			t.Fatal("expected dirty status")
		}
		if status.Summary == "" {
			t.Error("expected dirty summary")
		}
	})

	t.Run("unresolvable upstream fails closed", func(t *testing.T) {
		dir := initBootstrapGitFixture(t)
		t.Chdir(dir)

		status, err := checkBootstrapGitStatus(execBootstrapCommandRunner{}, "does-not-exist")
		if err == nil {
			t.Fatalf("expected error, got status %+v", status)
		}
		if !strings.Contains(err.Error(), "failed to compare with upstream") {
			t.Errorf("unexpected error: %v", err)
		}
	})
}
