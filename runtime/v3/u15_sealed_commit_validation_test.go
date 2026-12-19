package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// U15: sealed commit validation binds scoped staging, actual committed parent
// and committed tree to one sealed expectation proof.

func u15CoherentFixture(t *testing.T) (string, *AtomicCheckpoint, *CheckpointData, *PublicationManifest) {
	t.Helper()
	root, _ := mt07FixtureRepo(t)
	mt07WriteFile(t, root, "workflow/v3/state.md", "# State\nCheckpoint: 145\nTask: MT07-TASK\n")
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-TASK.md", "# Task\nStatus: COMPLETE\nPackage: V3-P001\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP145.md", "# CP145 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U15 change\n")
	manifest, err := BuildPublicationManifest(root, 145, "MT07-TASK", []string{"runtime/v3/impl.go"})
	if err != nil {
		t.Fatalf("build manifest: %v", err)
	}
	ac := mt07NewCheckpointManager(root)
	data, err := ac.CreateAtomicCheckpoint(145, "MT07-TASK", "TASK_IN_PROGRESS", "U15 successor", "next action")
	if err != nil {
		t.Fatalf("create checkpoint: %v", err)
	}
	data.Manifest = manifest
	return root, ac, data, manifest
}


func TestU15MissingProofRejected(t *testing.T) {
	root, ac, data, _ := u15CoherentFixture(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = nil
	err := ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "sealed publication proof required") {
		t.Fatalf("missing proof must be rejected, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("rejected publish must not commit: %s -> %s", baseline, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("rejected publish must not push, remote has %q", remote)
	}
}

func TestU15ParentMismatchRejected(t *testing.T) {
	root, ac, data, manifest := u15CoherentFixture(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = &PublicationIdentityRecord{
		TransitionKey:       "CP144/MT07-TASK",
		PackageID:           "V3-P001",
		CheckpointNumber:    145,
		TaskID:              "MT07-TASK",
		ParentSHA:           strings.Repeat("0", 40),
		Phase:               PublicationPhasePending,
		ManifestFingerprint: manifest.Fingerprint(),
	}
	err := ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "parent mismatch") {
		t.Fatalf("wrong parent must be rejected, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("rejected publish must not commit: %s -> %s", baseline, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("rejected publish must not push, remote has %q", remote)
	}
}

func TestU15ManifestFingerprintMismatchRejected(t *testing.T) {
	root, ac, data, _ := u15CoherentFixture(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = &PublicationIdentityRecord{
		TransitionKey:       "CP144/MT07-TASK",
		PackageID:           "V3-P001",
		CheckpointNumber:    145,
		TaskID:              "MT07-TASK",
		ParentSHA:           parent,
		Phase:               PublicationPhasePending,
		ManifestFingerprint: strings.Repeat("f", 64),
	}
	err := ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "manifest fingerprint mismatch") {
		t.Fatalf("fingerprint mismatch must be rejected, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("rejected publish must not commit: %s -> %s", baseline, head)
	}
}

func TestU15TamperedIndexBlocksBeforePush(t *testing.T) {
	root, ac, data, manifest := u15CoherentFixture(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	parent := baseline
	data.Publication = &PublicationIdentityRecord{
		TransitionKey:       "CP144/MT07-TASK",
		PackageID:           "V3-P001",
		CheckpointNumber:    145,
		TaskID:              "MT07-TASK",
		ParentSHA:           parent,
		Phase:               PublicationPhasePending,
		ManifestFingerprint: manifest.Fingerprint(),
	}
	// Tamper the index before publish: stage an unrelated file.
	if err := os.WriteFile(filepath.Join(root, "foreign.txt"), []byte("foreign"), 0644); err != nil {
		t.Fatal(err)
	}
	mt07RunGit(t, root, "add", "foreign.txt")
	err := ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "unrelated staged file(s) block publication") {
		t.Fatalf("tampered index must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publish must not commit: %s -> %s", baseline, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("blocked publish must not push, remote has %q", remote)
	}
	// Foreign index entry remains untouched.
	staged := mt07RunGit(t, root, "diff", "--cached", "--name-only")
	if !strings.Contains(staged, "foreign.txt") {
		t.Fatalf("foreign staged file must remain untouched, index=%q", staged)
	}
}

func TestU15DirectCoherentPositive(t *testing.T) {
	root, ac, data, manifest := u15CoherentFixture(t)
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
		t.Fatalf("coherent direct publish must succeed: %v", err)
	}
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	if data.GitSHA != head || data.RemoteSHA != head {
		t.Fatalf("publication SHAs = local %q remote %q want %q", data.GitSHA, data.RemoteSHA, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != head {
		t.Fatalf("remote SHA = %q want %q", remote, head)
	}
	commitParent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", head+"^"))
	if commitParent != parent {
		t.Fatalf("commit parent = %s want sealed parent %s", commitParent, parent)
	}
	// Committed tree is exactly the manifest.
	got := mt07CommitPaths(t, root, head)
	if strings.Join(got, ",") != strings.Join(manifest.Paths, ",") {
		t.Fatalf("commit paths = %v want %v", got, manifest.Paths)
	}
	if status := strings.TrimSpace(mt07RunGit(t, root, "status", "--porcelain", "--")); status != "" {
		t.Fatalf("publish must exit clean: %s", status)
	}
}
