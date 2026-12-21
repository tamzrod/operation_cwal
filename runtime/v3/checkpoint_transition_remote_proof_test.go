package v3

// L06 generalization regressions for the checkpoint-transition publication
// pipeline (checkpoint_transition.go). The repository fixture tests explicitly
// skip full TransitionCheckpoint execution ("would require a real remote"), so
// the push-and-verify path had never been exercised end-to-end. Generalizing
// the L05/U16/U17 remote-proof class to this unseen fixture reproduced
// L06-F1: pushTransition returned the tracking-style ref "origin/<branch>" and
// verifyRemoteSHA queried ls-remote with that pattern, which matches no ref on
// the remote — every otherwise successful transition failed at the verify
// stage. Corrected: the pipeline queries the exact remote ref name
// "refs/heads/<branch>" and verifyRemoteSHA matches the exact ref field.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// l06SetupRepoWithRemote creates a working repository on branch
// v3-preparation with a disposable local bare remote as origin and one pushed
// seed commit. No network is involved.
func l06SetupRepoWithRemote(t *testing.T) (work string, remote string) {
	t.Helper()

	base := t.TempDir()
	remote = filepath.Join(base, "remote.git")
	l06Git(t, base, "init", "--bare", "-q", remote)

	work = filepath.Join(base, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatalf("failed to create work dir: %v", err)
	}
	l06Git(t, work, "init", "-q")
	l06Git(t, work, "config", "user.email", "test@local")
	l06Git(t, work, "config", "user.name", "l06-test")
	l06Git(t, work, "checkout", "-q", "-b", "v3-preparation")
	l06Git(t, work, "remote", "add", "origin", remote)

	if err := os.WriteFile(filepath.Join(work, "seed.txt"), []byte("seed\n"), 0o644); err != nil {
		t.Fatalf("failed to write seed file: %v", err)
	}
	l06Git(t, work, "add", "seed.txt")
	l06Git(t, work, "commit", "-qm", "seed")
	l06Git(t, work, "push", "-q", "-u", "origin", "v3-preparation")

	return work, remote
}

func l06Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out))
}

// l06WriteTransitionFiles writes the three required transition files without
// committing them: TransitionCheckpoint stages and commits them itself.
func l06WriteTransitionFiles(t *testing.T, work string) {
	t.Helper()
	for _, rel := range []string{
		filepath.Join("workflow", "v3", "state.md"),
		filepath.Join("workflow", "v3", "tasks", "task.md"),
		filepath.Join("workflow", "v3", "checkpoints", "CP1.md"),
	} {
		full := filepath.Join(work, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("failed to create dir for %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte("content\n"), 0o644); err != nil {
			t.Fatalf("failed to write %s: %v", rel, err)
		}
	}
}

// TestTransitionCheckpoint_EndToEndLocalBareRemote exercises the full
// publication pipeline against a disposable local bare remote: stage, commit,
// push and verified remote SHA. Before the L06-F1 correction this failed at
// the verify stage on every run because the tracking-style ref pattern matched
// no remote ref.
func TestTransitionCheckpoint_EndToEndLocalBareRemote(t *testing.T) {
	work, _ := l06SetupRepoWithRemote(t)
	l06WriteTransitionFiles(t, work)

	req := &CheckpointTransitionRequest{
		WorkflowDir:    filepath.Join(work, "workflow", "v3"),
		CheckpointNum:  1,
		StatePath:      "workflow/v3/state.md",
		TaskRecordPath: "workflow/v3/tasks/task.md",
		CheckpointPath: "workflow/v3/checkpoints/CP1.md",
		CommitMessage:  "l06 end-to-end transition",
	}

	result, err := TransitionCheckpoint(work, req)
	if err != nil {
		t.Fatalf("TransitionCheckpoint() should succeed against a local bare remote, got: %v", err)
	}
	if result == nil {
		t.Fatal("TransitionCheckpoint() returned nil result without error")
	}

	localHead := l06Git(t, work, "rev-parse", "HEAD")
	if result.CommitSHA != localHead {
		t.Errorf("CommitSHA = %s, want local HEAD %s", result.CommitSHA, localHead)
	}
	if result.RemoteSHA != result.CommitSHA {
		t.Errorf("RemoteSHA = %s, want CommitSHA %s", result.RemoteSHA, result.CommitSHA)
	}
	if result.PushedTo != "origin/v3-preparation" {
		t.Errorf("PushedTo = %s, want origin/v3-preparation", result.PushedTo)
	}
	if len(result.FilesChanged) != 3 {
		t.Errorf("FilesChanged = %d, want 3", len(result.FilesChanged))
	}

	// Ground truth: the remote branch ref holds exactly the published commit.
	remoteRef := l06Git(t, work, "ls-remote", "origin", "refs/heads/v3-preparation")
	if !strings.HasPrefix(remoteRef, localHead+"\t") {
		t.Errorf("remote refs/heads/v3-preparation = %q, want prefix %s", remoteRef, localHead)
	}
}

// TestVerifyRemoteSHA_ExactRefResolvesPushedCommit is the matched control for
// the corrected query: the exact remote ref name resolves to the pushed commit.
func TestVerifyRemoteSHA_ExactRefResolvesPushedCommit(t *testing.T) {
	work, _ := l06SetupRepoWithRemote(t)

	head := l06Git(t, work, "rev-parse", "HEAD")
	sha, err := verifyRemoteSHA(work, "refs/heads/v3-preparation")
	if err != nil {
		t.Fatalf("verifyRemoteSHA(exact ref) should resolve the pushed commit, got: %v", err)
	}
	if sha != head {
		t.Errorf("verifyRemoteSHA() = %s, want %s", sha, head)
	}
}

// TestVerifyRemoteSHA_TrackingStylePatternFailsClosed pins the L06-F1 defect
// class: a tracking-style pattern such as "origin/<branch>" matches no ref on
// the remote, so verification fails closed with an explicit error instead of
// silently resolving or panicking. This is why the pipeline must query the
// exact remote ref name.
func TestVerifyRemoteSHA_TrackingStylePatternFailsClosed(t *testing.T) {
	work, _ := l06SetupRepoWithRemote(t)

	_, err := verifyRemoteSHA(work, "origin/v3-preparation")
	if err == nil {
		t.Fatal("verifyRemoteSHA(tracking-style pattern) should fail closed, but it resolved a ref")
	}
	if !strings.Contains(err.Error(), "not found on origin") {
		t.Errorf("error = %v, want explicit 'not found on origin' failure", err)
	}
}