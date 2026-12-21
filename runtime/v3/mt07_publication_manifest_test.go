package v3

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// MT07 — explicit atomic_checkpoint.go publication manifest tests. The
// manifest gates the MT06 successor publication end to end: actual commit
// paths and contents are compared against it, new records are included, the
// remote SHA is verified and publication exits clean. Negative controls:
// unrelated staged files, missing checkpoint records or omitted
// implementations block publication while foreign changes stay untouched.

// mt07RunGit runs a git command in dir and fails the test on error.
func mt07RunGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// mt07WriteFile writes content at a repository-relative path under root.
func mt07WriteFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// mt07FixtureRepo creates a disposable repository with a bare remote on
// branch v3-preparation and a baseline commit carrying the governance records
// and an implementation file. It returns the repo root and remote path.
func mt07FixtureRepo(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	remote := filepath.Join(base, "tamzrod", "operation_cwal.git")

	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	mt07RunGit(t, base, "init", "--bare", remote)
	mt07RunGit(t, root, "init")
	mt07RunGit(t, root, "checkout", "-b", "v3-preparation")
	mt07RunGit(t, root, "config", "user.email", "test@example.com")
	mt07RunGit(t, root, "config", "user.name", "test")
	mt07RunGit(t, root, "remote", "add", "origin", remote)

	mt07WriteFile(t, root, ".gitignore", ".cwal/\n")
	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 144\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP144.md", "# CP144 baseline\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n")
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "baseline")
	return root, remote
}

// mt07NewCheckpointManager returns an AtomicCheckpoint anchored at root.
func mt07NewCheckpointManager(root string) *AtomicCheckpoint {
	controller := NewController("test-package")
	ac := NewAtomicCheckpoint(controller, nil, nil, nil)
	if err := ac.SetPublicationTarget("origin", "v3-preparation"); err != nil {
		panic(err)
	}
	ac.SetRepoRoot(root)
	return ac
}

// mt07CommitPaths returns the sorted paths changed by commitSHA.
func mt07CommitPaths(t *testing.T, root, commitSHA string) []string {
	t.Helper()
	out := mt07RunGit(t, root, "show", "--pretty=format:", "--name-only", commitSHA)
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths
}

// mt07RemoteSHA returns the remote branch SHA, or "" when the branch is absent.
func mt07RemoteSHA(t *testing.T, root string) string {
	t.Helper()
	out := mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation")
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// TestMT07BuildManifestCoversSuccessorRecords proves the manifest covers the
// MT06 successor: implementation paths plus state, task record and the new
// checkpoint record, with deterministic sorted paths and content fingerprints.
func TestMT07BuildManifestCoversSuccessorRecords(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	manifest, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}

	want := []string{
		"runtime/v3/impl.go",
		"workflow/v3/checkpoints/CP145.md",
		"workflow/v3/state.md",
		"workflow/v3/tasks/MT07-TASK.md",
	}
	if strings.Join(manifest.Paths, ",") != strings.Join(want, ",") {
		t.Fatalf("manifest paths = %v, want sorted %v", manifest.Paths, want)
	}
	for _, p := range want {
		if manifest.Fingerprints[p] == "" {
			t.Errorf("missing fingerprint for %s", p)
		}
	}
}

// TestMT07PublicationPublishesExactCommit is the positive control: the
// publication commit contains exactly the manifest paths with matching
// contents, the remote SHA verifies and publication exits clean.
func TestMT07PublicationPublishesExactCommit(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	manifest, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT07 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	data.Manifest = manifest
	// U15: direct callers bind the same sealed expectation proof.
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = &PublicationIdentityRecord{
		TransitionKey:       "CP144/MT07-TASK",
		PackageID:           "V3-P001",
		CheckpointNumber:    145,
		TaskID:              "MT07-TASK",
		ParentSHA:           parent,
		Phase:               PublicationPhasePending,
		ManifestFingerprint: manifest.Fingerprint(),
	}

	if err := ac.PublishAtomicCheckpoint(data); err != nil {
		t.Fatalf("publish with manifest: %v", err)
	}

	head := mt07RunGit(t, root, "rev-parse", "HEAD")
	head = strings.TrimSpace(head)
	if data.GitSHA != head || data.RemoteSHA != head {
		t.Fatalf("publication SHAs = local %q remote %q, want HEAD %q", data.GitSHA, data.RemoteSHA, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != head {
		t.Fatalf("remote SHA = %q, want published HEAD %q", remote, head)
	}

	got := mt07CommitPaths(t, root, head)
	if strings.Join(got, ",") != strings.Join(manifest.Paths, ",") {
		t.Fatalf("commit paths = %v, want exactly manifest %v", got, manifest.Paths)
	}

	// Clean exit: no residual change on any manifest path.
	status := mt07RunGit(t, root, "status", "--porcelain", "--")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("publication did not exit clean: %s", status)
	}
}

// TestMT07UnrelatedStagedFileBlocksPublication is the first negative control:
// an unrelated staged file blocks publication before any commit, and the
// foreign change is preserved untouched (still staged, content intact, no new
// commit, nothing pushed).
func TestMT07UnrelatedStagedFileBlocksPublication(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	// Foreign change staged before publication.
	mt07WriteFile(t, root, "foreign.md", "foreign content")
	mt07RunGit(t, root, "add", "foreign.md")

	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	manifest, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT07 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	data.Manifest = manifest
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = &PublicationIdentityRecord{
		TransitionKey:       "CP144/MT07-TASK",
		PackageID:           "V3-P001",
		CheckpointNumber:    145,
		TaskID:              "MT07-TASK",
		ParentSHA:           parent,
		Phase:               PublicationPhasePending,
		ManifestFingerprint: manifest.Fingerprint(),
	}

	err = ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "unrelated staged file(s) block publication") {
		t.Fatalf("unrelated staged file must block publication, got %v", err)
	}

	// No commit was created and nothing was pushed.
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("blocked publication must not push, remote has %q", remote)
	}

	// Foreign change preserved untouched: still staged with original content.
	staged := mt07RunGit(t, root, "diff", "--cached", "--name-only")
	if !strings.Contains(staged, "foreign.md") {
		t.Fatalf("foreign change must remain staged untouched, index = %q", staged)
	}
	content, err := os.ReadFile(filepath.Join(root, "foreign.md"))
	if err != nil || string(content) != "foreign content" {
		t.Fatalf("foreign content altered: %q, %v", string(content), err)
	}
}

// TestMT07MissingCheckpointRecordBlocksPublication is the second negative
// control: a missing new checkpoint record blocks publication at manifest
// build time with an explicit missing-path failure.
func TestMT07MissingCheckpointRecordBlocksPublication(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	// CP145.md deliberately absent.
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	_, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err == nil || !strings.Contains(err.Error(), "missing required publication path workflow/v3/checkpoints/CP145.md") {
		t.Fatalf("missing checkpoint record must block manifest build, got %v", err)
	}

	// A commit that omits the checkpoint record also fails validation.
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "incomplete successor")
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	ac := mt07NewCheckpointManager(root)
	incomplete := &PublicationManifest{
		CheckpointNumber: 145,
		TaskID:           "MT07-TASK",
		Paths: []string{
			"runtime/v3/impl.go",
			"workflow/v3/checkpoints/CP145.md",
			"workflow/v3/state.md",
			"workflow/v3/tasks/MT07-TASK.md",
		},
		Fingerprints: map[string]string{},
	}
	err = ac.ValidateCommitAgainstManifest(head, incomplete)
	if err == nil || !strings.Contains(err.Error(), "omits required manifest path(s)") {
		t.Fatalf("commit missing checkpoint record must fail validation, got %v", err)
	}
}

// TestMT07OmittedImplementationBlocksPublication is the third negative
// control: an empty implementation set blocks the manifest build, and an
// empty implementation path entry is rejected explicitly.
func TestMT07OmittedImplementationBlocksPublication(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")

	_, err := BuildPublicationManifest(root, 145, "MT07-TASK", nil)
	if err == nil || !strings.Contains(err.Error(), "omitted implementation blocks publication") {
		t.Fatalf("empty implementation set must block manifest build, got %v", err)
	}

	_, err = BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go", "  "})
	if err == nil || !strings.Contains(err.Error(), "empty implementation path") {
		t.Fatalf("empty implementation path must be rejected, got %v", err)
	}

	// Incomplete identity fails closed as well.
	if _, err := BuildPublicationManifest(root, 0, "MT07-TASK", []string{"runtime/v3/impl.go"}); err == nil ||
		!strings.Contains(err.Error(), "default substitution rejected") {
		t.Fatalf("non-positive checkpoint must be rejected, got %v", err)
	}
	if _, err := BuildPublicationManifest(root, 145, " ", []string{"runtime/v3/impl.go"}); err == nil ||
		!strings.Contains(err.Error(), "CURRENT task identity") {
		t.Fatalf("missing CURRENT task must be rejected, got %v", err)
	}
}

// TestMT07ContentMismatchBlocksPush proves the content comparison: a manifest
// fingerprint that no longer matches committed content blocks publication
// before any push, leaving the remote untouched.
func TestMT07ContentMismatchBlocksPush(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	manifest, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}

	// The state record changes after fingerprinting: committed content will
	// no longer match the manifest.
	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\nDrifted\n")

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT07 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	data.Manifest = manifest
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = &PublicationIdentityRecord{
		TransitionKey:       "CP144/MT07-TASK",
		PackageID:           "V3-P001",
		CheckpointNumber:    145,
		TaskID:              "MT07-TASK",
		ParentSHA:           parent,
		Phase:               PublicationPhasePending,
		ManifestFingerprint: manifest.Fingerprint(),
	}

	err = ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "does not match manifest fingerprint") {
		t.Fatalf("content drift must block publication, got %v", err)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("blocked publication must not push, remote has %q", remote)
	}
}

// TestMT07ValidateCommitAgainstManifest compares actual commit paths and
// contents directly: an exact commit passes; a commit carrying an extra path
// outside the manifest fails; a commit whose content drifted from the
// fingerprinted content fails. Each scenario uses its own disposable fixture
// so every commit under validation carries the full manifest path set.
func TestMT07ValidateCommitAgainstManifest(t *testing.T) {
	// Exact commit passes.
	root, _ := mt07FixtureRepo(t)
	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	manifest, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}

	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "exact successor")
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	ac := mt07NewCheckpointManager(root)
	if err := ac.ValidateCommitAgainstManifest(head, manifest); err != nil {
		t.Fatalf("exact commit must validate against manifest: %v", err)
	}

	// Empty commit SHA and nil manifest fail closed.
	if err := ac.ValidateCommitAgainstManifest("", manifest); err == nil {
		t.Fatal("empty commit SHA must fail validation")
	}
	if err := ac.ValidateCommitAgainstManifest(head, nil); err == nil {
		t.Fatal("nil manifest must fail validation")
	}

	// A commit carrying an extra path outside the manifest fails.
	extraRoot, _ := mt07FixtureRepo(t)
	mt07WriteFile(t, extraRoot, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, extraRoot, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, extraRoot, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, extraRoot, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")
	mt07WriteFile(t, extraRoot, "extra.txt", "unrelated")

	extraManifest, err := BuildPublicationManifest(extraRoot, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build extra manifest: %v", err)
	}
	mt07RunGit(t, extraRoot, "add", "-A")
	mt07RunGit(t, extraRoot, "commit", "-m", "successor with extra")
	extraHead := strings.TrimSpace(mt07RunGit(t, extraRoot, "rev-parse", "HEAD"))

	err = mt07NewCheckpointManager(extraRoot).ValidateCommitAgainstManifest(extraHead, extraManifest)
	if err == nil || !strings.Contains(err.Error(), "unrelated path(s) outside the manifest") {
		t.Fatalf("extra commit path must fail validation, got %v", err)
	}

	// A commit whose content drifted from the fingerprint fails.
	driftRoot, _ := mt07FixtureRepo(t)
	mt07WriteFile(t, driftRoot, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, driftRoot, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, driftRoot, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, driftRoot, "runtime/v3/impl.go", "package v3\n\n// MT07 change\n")

	driftManifest, err := BuildPublicationManifest(driftRoot, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build drift manifest: %v", err)
	}
	mt07WriteFile(t, driftRoot, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\nDrifted\n")
	mt07RunGit(t, driftRoot, "add", "-A")
	mt07RunGit(t, driftRoot, "commit", "-m", "drifted successor")
	driftHead := strings.TrimSpace(mt07RunGit(t, driftRoot, "rev-parse", "HEAD"))

	err = mt07NewCheckpointManager(driftRoot).ValidateCommitAgainstManifest(driftHead, driftManifest)
	if err == nil || !strings.Contains(err.Error(), "does not match manifest fingerprint") {
		t.Fatalf("content drift must fail validation, got %v", err)
	}
}