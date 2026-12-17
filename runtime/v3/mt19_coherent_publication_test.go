package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// MT19 — Coherent scoped publication (S3-03, S3-06, S3-02): every publisher
// path requires an explicit manifest (nil/empty manifests are rejected), the
// coherent successor preparation is verified on disk before commit/push so an
// in-memory manifest cannot hide missing or stale preparation, and unrelated
// staged or unstaged files block publication while foreign changes stay
// untouched.

// mt19WriteCoherentSuccessor writes a fully coherent successor preparation:
// state naming the CURRENT task, the completed previous task record, the new
// checkpoint record and an implementation change.
func mt19WriteCoherentSuccessor(t *testing.T, root string) {
	t.Helper()
	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT19 change\n")
}

// mt19ManifestFromDisk builds a PublicationManifest whose fingerprints match
// the current worktree content, simulating an externally supplied in-memory
// manifest over whatever preparation exists on disk.
func mt19ManifestFromDisk(t *testing.T, root string) *PublicationManifest {
	t.Helper()
	paths := []string{
		"workflow/v3/state.md",
		"workflow/v3/tasks/MT07-TASK.md",
		"workflow/v3/checkpoints/CP145.md",
		"runtime/v3/impl.go",
	}
	m := &PublicationManifest{
		CheckpointNumber: 145,
		TaskID:           "MT07-TASK",
		Fingerprints:     make(map[string]string),
	}
	for _, p := range paths {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			t.Fatalf("read %s for in-memory manifest: %v", p, err)
		}
		m.Fingerprints[p] = manifestContentSHA256(content)
	}
	m.Paths = append([]string(nil), paths...)
	return m
}

// TestMT19NilManifestCannotPublish is the S3-03 reproduction and control: with
// a nil manifest and an unrelated staged file, publication must be rejected
// before any mutation — no commit, nothing pushed, foreign change untouched.
// Against the unmodified implementation the legacy directory-scoped fallback
// publishes successfully (the audit failure).
func TestMT19NilManifestCannotPublish(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	mt19WriteCoherentSuccessor(t, root)

	// Foreign change staged before publication (the exact S3-03 probe).
	mt07WriteFile(t, root, "other", "foreign")
	mt07RunGit(t, root, "add", "other")
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT19 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	// data.Manifest deliberately nil.

	err = ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "explicit publication manifest required") {
		t.Fatalf("nil manifest must be rejected by every publisher path, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("rejected publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("rejected publication must not push, remote has %q", remote)
	}
	staged := mt07RunGit(t, root, "diff", "--cached", "--name-only")
	if !strings.Contains(staged, "other") {
		t.Fatalf("foreign change must remain staged untouched, index = %q", staged)
	}
}

// TestMT19EmptyManifestRejected covers the remaining nil/empty publisher-path
// rejections: a manifest with no paths or no fingerprints, and a manifest that
// omits required successor records, are rejected before any mutation.
func TestMT19EmptyManifestRejected(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	mt19WriteCoherentSuccessor(t, root)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT19 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}

	// Empty manifest: no paths, no fingerprints.
	data.Manifest = &PublicationManifest{CheckpointNumber: 145, TaskID: "MT07-TASK"}
	err = ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "empty publication manifest") {
		t.Fatalf("empty manifest must be rejected, got %v", err)
	}

	// Manifest omitting required successor records.
	data.Manifest = &PublicationManifest{
		CheckpointNumber: 145,
		TaskID:           "MT07-TASK",
		Paths:            []string{"runtime/v3/impl.go"},
		Fingerprints:     map[string]string{"runtime/v3/impl.go": strings.Repeat("a", 64)},
	}
	err = ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "omits required successor record") {
		t.Fatalf("manifest omitting successor records must be rejected, got %v", err)
	}

	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("rejected publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("rejected publication must not push, remote has %q", remote)
	}
}

// TestMT19InMemoryManifestCannotHideMissingPreparation is the S3-06
// reproduction and control: an externally supplied in-memory manifest whose
// fingerprints match the current disk content cannot hide missing successor
// preparation — here the previous task record was never completed. Publication
// must block before any mutation. Against the unmodified implementation this
// publishes successfully (the audit failure).
func TestMT19InMemoryManifestCannotHideMissingPreparation(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	// Stale preparation: state names the task and CP145.md exists, but the
	// previous task record is still IN_PROGRESS (completion never prepared).
	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT19 change\n")
	// Task record deliberately left at the baseline IN_PROGRESS status.

	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT19 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	data.Manifest = mt19ManifestFromDisk(t, root)

	err = ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "successor preparation incoherent") {
		t.Fatalf("in-memory manifest must not hide missing completion record, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("blocked publication must not push, remote has %q", remote)
	}
}

// TestMT19StaleStateCannotHideMissingPreparation extends the S3-06 control:
// when the state record does not name the successor CURRENT task, publication
// blocks even though every manifest path exists and fingerprints match.
func TestMT19StaleStateCannotHideMissingPreparation(t *testing.T) {
	root, _ := mt07FixtureRepo(t)

	// State still names a different (stale) CURRENT task; the completed record
	// and checkpoint record for MT07-TASK exist.
	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: STALE-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT19 change\n")

	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT19 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	data.Manifest = mt19ManifestFromDisk(t, root)

	err = ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "successor preparation incoherent") {
		t.Fatalf("stale state must not hide missing successor CURRENT preparation, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
}

// TestMT19UnrelatedUnstagedFileBlocksPublication is the S3-02 control: a
// tracked file outside the manifest carrying an unstaged change blocks
// publication before any mutation, and the foreign change is preserved
// untouched (still modified, content intact, no commit, nothing pushed).
func TestMT19UnrelatedUnstagedFileBlocksPublication(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	mt19WriteCoherentSuccessor(t, root)

	// Unstaged change to a tracked file outside the manifest (CP144.md is
	// tracked at baseline and not part of the successor manifest).
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP144.md", "# CP144 baseline\n\nforeign unstaged edit\n")
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT19 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	manifest, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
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
	if err == nil || !strings.Contains(err.Error(), "unrelated unstaged file(s) block publication") {
		t.Fatalf("unrelated unstaged change must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("blocked publication must not push, remote has %q", remote)
	}
	content, err := os.ReadFile(filepath.Join(root, "workflow/v3/checkpoints/CP144.md"))
	if err != nil || !strings.Contains(string(content), "foreign unstaged edit") {
		t.Fatalf("foreign unstaged change must be preserved untouched: %q, %v", string(content), err)
	}
}

// TestMT19CoherentPublicationPublishes is the positive control: with a fully
// coherent on-disk preparation and an explicit manifest, publication proceeds
// exactly as before — one commit carrying exactly the manifest paths, remote
// SHA equality and a clean exit.
func TestMT19CoherentPublicationPublishes(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	mt19WriteCoherentSuccessor(t, root)

	manifest, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}

	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "MT19 successor", "next action")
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
		t.Fatalf("coherent publication must succeed: %v", err)
	}

	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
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
	if status := strings.TrimSpace(mt07RunGit(t, root, "status", "--porcelain", "--")); status != "" {
		t.Fatalf("publication did not exit clean: %s", status)
	}
}