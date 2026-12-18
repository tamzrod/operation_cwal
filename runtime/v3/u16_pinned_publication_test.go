package v3

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// U16: the publication path persists a validated COMMITTED, pushes the pinned
// commit object to the trusted branch, verifies the exact remote ref and
// persists PUBLISHED before success. Existing Git fault points are preserved.

// u16InstallWrapper installs a PATH git wrapper that runs body before every
// real git invocation (observation-only instrumentation per PLAN). The wrapper
// execs the absolute git path so it never recurses.
func u16InstallWrapper(t *testing.T, body string) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("look up git: %v", err)
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nset -e\n" + body + "\nexec " + git + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatalf("write git wrapper: %v", err)
	}
	old := os.Getenv("PATH")
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+old); err != nil {
		t.Fatalf("set PATH: %v", err)
	}
	t.Cleanup(func() { _ = os.Setenv("PATH", old) })
}

func u16PublicationRecord(parent, fingerprint string) *PublicationIdentityRecord {
	return &PublicationIdentityRecord{
		TransitionKey:       "CP144/MT07-TASK",
		PackageID:           "V3-P001",
		CheckpointNumber:    145,
		TaskID:              "MT07-TASK",
		ParentSHA:           parent,
		Phase:               PublicationPhasePending,
		ManifestFingerprint: fingerprint,
		PublishedAt:         u16FixedPublishedAt,
	}
}

var u16FixedPublishedAt = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

// TestU16PinnedPushPositive proves one accepted push of the pinned object,
// remote equality, and a durable PUBLISHED record carrying the actual remote
// SHA before any consumption claim.
func TestU16PinnedPushPositive(t *testing.T) {
	root, ac, data, _ := u15CoherentFixture(t)
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = u16PublicationRecord(parent, data.Manifest.Fingerprint())

	logPath := filepath.Join(t.TempDir(), "pushes.log")
	u16InstallWrapper(t, fmt.Sprintf("if [ \"$1\" = \"push\" ]; then printf '%%s\\n' \"$*\" >> '%s'; fi", logPath))

	if err := ac.PublishAtomicCheckpoint(data); err != nil {
		t.Fatalf("coherent pinned publish must succeed: %v", err)
	}
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read push log: %v", err)
	}
	pushes := 0
	for _, line := range strings.Split(strings.TrimSpace(string(logged)), "\n") {
		if line == "" {
			continue
		}
		pushes++
		want := fmt.Sprintf("push origin %s:refs/heads/v3-preparation", head)
		if line != want {
			t.Fatalf("push invocation = %q, want exactly one pinned push %q", line, want)
		}
	}
	if pushes != 1 {
		t.Fatalf("accepted push count = %d, want 1 (log: %q)", pushes, logged)
	}

	if remote := mt07RemoteSHA(t, root); remote != head {
		t.Fatalf("remote SHA = %q want pinned %q", remote, head)
	}
	rec, err := LoadPublicationIdentity(root, "CP144/MT07-TASK")
	if err != nil || rec == nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if rec.Phase != PublicationPhasePublished || rec.RemoteSHA != head || rec.LocalCommitSHA != head || rec.ParentSHA != parent {
		t.Fatalf("durable record = %+v, want PUBLISHED with pinned identities", rec)
	}
	if strings.TrimSpace(rec.ConsumedAction) != "" {
		t.Fatalf("publication must not claim consumption before the claim step: %+v", rec)
	}
	if !rec.PublishedAt.Equal(u16FixedPublishedAt) {
		t.Fatalf("publication time = %v, want the fixed first-persistence time %v preserved", rec.PublishedAt, u16FixedPublishedAt)
	}
	if status := strings.TrimSpace(mt07RunGit(t, root, "status", "--porcelain", "--")); status != "" {
		t.Fatalf("publish must exit clean: %s", status)
	}
}

// TestU16PushRejectionBlocksPublication diverges the trusted remote with an
// unrelated commit: the pinned push is rejected, publication blocks with the
// COMMITTED record preserved and no PUBLISHED proof.
func TestU16PushRejectionBlocksPublication(t *testing.T) {
	root, ac, data, _ := u15CoherentFixture(t)
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = u16PublicationRecord(parent, data.Manifest.Fingerprint())

	other := t.TempDir()
	mt07RunGit(t, other, "init")
	mt07WriteFile(t, other, "divergent.txt", "divergent\n")
	mt07RunGit(t, other, "add", "-A")
	mt07RunGit(t, other, "-c", "user.email=test@example.com", "-c", "user.name=test", "commit", "-m", "divergent")
	divergent := strings.TrimSpace(mt07RunGit(t, other, "rev-parse", "HEAD"))
	remoteURL := strings.TrimSpace(mt07RunGit(t, root, "remote", "get-url", "origin"))
	mt07RunGit(t, other, "push", remoteURL, "HEAD:refs/heads/v3-preparation")

	err := ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "failed to push pinned publication commit") {
		t.Fatalf("divergent remote must reject the pinned push, got %v", err)
	}
	if remote := mt07RemoteSHA(t, root); remote != divergent {
		t.Fatalf("rejected publish must not change the remote: %q want %q", remote, divergent)
	}
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	if head == parent {
		t.Fatal("local publication commit must be preserved for reconciliation")
	}
	rec, loadErr := LoadPublicationIdentity(root, "CP144/MT07-TASK")
	if loadErr != nil || rec == nil {
		t.Fatalf("load publication identity: %v", loadErr)
	}
	if rec.Phase != PublicationPhaseCommitted || rec.LocalCommitSHA != head || strings.TrimSpace(rec.RemoteSHA) != "" {
		t.Fatalf("rejected publish must leave a COMMITTED record without remote proof: %+v", rec)
	}
}

// TestU16RemoteMismatchRejected rewrites the observed ls-remote ref so the
// verified remote SHA differs from the pinned commit: publication blocks and
// the record stays COMMITTED.
func TestU16RemoteMismatchRejected(t *testing.T) {
	root, ac, data, _ := u15CoherentFixture(t)
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = u16PublicationRecord(parent, data.Manifest.Fingerprint())

	fake := strings.Repeat("a", 40)
	u16InstallWrapper(t, fmt.Sprintf("if [ \"$1\" = \"ls-remote\" ]; then printf '%%s\\trefs/heads/v3-preparation\\n' '%s'; exit 0; fi", fake))

	err := ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "does not match remote SHA") {
		t.Fatalf("remote mismatch must block publication, got %v", err)
	}
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	rec, loadErr := LoadPublicationIdentity(root, "CP144/MT07-TASK")
	if loadErr != nil || rec == nil {
		t.Fatalf("load publication identity: %v", loadErr)
	}
	if rec.Phase != PublicationPhaseCommitted || strings.TrimSpace(rec.RemoteSHA) != "" {
		t.Fatalf("mismatched remote must not persist PUBLISHED: %+v", rec)
	}
	// The push itself succeeded; the bare remote carries the pinned commit.
	remoteURL := strings.TrimSpace(mt07RunGit(t, root, "remote", "get-url", "origin"))
	if got := strings.TrimSpace(mt07RunGit(t, remoteURL, "rev-parse", "refs/heads/v3-preparation")); got != head {
		t.Fatalf("bare remote ref = %q want pinned %q", got, head)
	}
}

// TestU16PublishedPersistenceFailureRejected makes the publication store
// unwritable at the push boundary: the successful push cannot be proven
// durable, so publication fails and the record stays COMMITTED.
func TestU16PublishedPersistenceFailureRejected(t *testing.T) {
	root, ac, data, _ := u15CoherentFixture(t)
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = u16PublicationRecord(parent, data.Manifest.Fingerprint())

	pubdir := filepath.Join(root, ".cwal", "publications")
	if err := os.MkdirAll(pubdir, 0o755); err != nil {
		t.Fatalf("mkdir publication store: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(pubdir, 0o755) })
	u16InstallWrapper(t, fmt.Sprintf("if [ \"$1\" = \"push\" ]; then chmod 0555 '%s'; fi", pubdir))

	err := ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "failed to persist published publication identity") {
		t.Fatalf("failed PUBLISHED persistence must block success, got %v", err)
	}
	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	rec, loadErr := LoadPublicationIdentity(root, "CP144/MT07-TASK")
	if loadErr != nil || rec == nil {
		t.Fatalf("load publication identity: %v", loadErr)
	}
	if rec.Phase != PublicationPhaseCommitted || strings.TrimSpace(rec.RemoteSHA) != "" {
		t.Fatalf("failed PUBLISHED persistence must leave a COMMITTED record: %+v", rec)
	}
	if remote := mt07RemoteSHA(t, root); remote != head {
		t.Fatalf("push had landed on the remote: %q want %q", remote, head)
	}
}

// TestU16PendingPersistenceFailureRejected fails the first durability
// boundary: publication blocks before any mutation, with no commit and no push.
func TestU16PendingPersistenceFailureRejected(t *testing.T) {
	root, ac, data, _ := u15CoherentFixture(t)
	parent := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	data.Publication = u16PublicationRecord(parent, data.Manifest.Fingerprint())

	pubdir := filepath.Join(root, ".cwal", "publications")
	if err := os.MkdirAll(pubdir, 0o755); err != nil {
		t.Fatalf("mkdir publication store: %v", err)
	}
	if err := os.Chmod(pubdir, 0o555); err != nil {
		t.Fatalf("chmod publication store: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(pubdir, 0o755) })

	err := ac.PublishAtomicCheckpoint(data)
	if err == nil || !strings.Contains(err.Error(), "failed to persist pending publication identity") {
		t.Fatalf("failed PENDING persistence must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != parent {
		t.Fatalf("rejected publish must not commit: %s -> %s", parent, head)
	}
	if remote := mt07RemoteSHA(t, root); remote != "" {
		t.Fatalf("rejected publish must not push, remote has %q", remote)
	}
}

// TestU16ExactRemoteRefVerification pins strict ref parsing: a missing branch
// is an error, a same-named tag never substitutes for the branch head, and a
// malformed SHA is rejected. The pinned-push primitive also rejects blank or
// malformed commit identities before any git invocation.
func TestU16ExactRemoteRefVerification(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	ac := mt07NewCheckpointManager(root)

	if _, err := ac.getRemoteGitSHA(); err == nil || !strings.Contains(err.Error(), "no remote SHA found") {
		t.Fatalf("missing trusted ref must be an error, got %v", err)
	}
	if err := ac.pushPinnedCommit(""); err == nil {
		t.Fatal("blank pinned commit must be rejected")
	}
	if err := ac.pushPinnedCommit("not-a-sha"); err == nil {
		t.Fatal("malformed pinned commit must be rejected")
	}

	first := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U16 second\n")
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "U16 second")
	second := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07RunGit(t, root, "push", "origin", "HEAD:refs/heads/v3-preparation")
	mt07RunGit(t, root, "tag", "v3-preparation", first)
	mt07RunGit(t, root, "push", "origin", "refs/tags/v3-preparation")

	got, err := ac.getRemoteGitSHA()
	if err != nil || got != second {
		t.Fatalf("exact ref verification = %q (%v), want branch head %q over tag %q", got, err, second, first)
	}

	u16InstallWrapper(t, "if [ \"$1\" = \"ls-remote\" ]; then printf '%s\\trefs/heads/v3-preparation\\n' 'not-a-sha'; exit 0; fi")
	if _, err := ac.getRemoteGitSHA(); err == nil || !strings.Contains(err.Error(), "invalid remote SHA format") {
		t.Fatalf("malformed remote SHA must be rejected, got %v", err)
	}
}