package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT08 — CLI publication identity wiring tests: checkpointAndPublish persists
// the MT07 publication and consumption identity in the existing .cwal store,
// reconciles it on restart, resumes only proven pending work and rejects
// duplicate dispatch, unknown remotes and divergence without mutation or
// inferred success.

const mt08CLIKey = "CP145/MT07-CLI-TASK"

// mt08RecordPath returns the persisted publication identity record path.
func mt08RecordPath(root string) string {
	return filepath.Join(root, ".cwal", "publications", "CP145__MT07-CLI-TASK.json")
}

// mt08ReadRecord reads the raw persisted record bytes for mutation checks.
func mt08ReadRecord(t *testing.T, root string) string {
	t.Helper()
	content, err := os.ReadFile(mt08RecordPath(root))
	if err != nil {
		t.Fatalf("read publication identity record: %v", err)
	}
	return string(content)
}

// mt08WriteSuccessorChanges writes the successor records and an implementation
// change so a manifest-gated publication is possible.
func mt08WriteSuccessorChanges(t *testing.T, root string) {
	t.Helper()
	mt07WriteFile(t, root, "workflow/v3/state.md", strings.Replace(mt07CLIState, "Status: IN_PROGRESS", "Status: COMPLETE\nNext: MT07-SUCCESSOR", 1))
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-CLI-TASK.md", "# Current\nStatus: COMPLETE\nPackage: test-package\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP146.md", "# CP146 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT08 change\n")
}

// TestMT08CLIPublicationPersistsIdentityAndConsumesOnce is the positive
// end-to-end control: a fresh publication persists parent, local commit,
// trusted remote, manifest fingerprint and the consumed successor action in
// the existing .cwal store.
func TestMT08CLIPublicationPersistsIdentityAndConsumesOnce(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	mt08WriteSuccessorChanges(t, root)

	runtime := mt07CLIRuntime(t, root)
	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("checkpointAndPublish: %v", err)
	}

	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	remoteOut := mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation")
	if fields := strings.Fields(remoteOut); len(fields) == 0 || fields[0] != head {
		t.Fatalf("remote SHA = %q, want published HEAD %q", remoteOut, head)
	}

	record, err := v3.LoadPublicationIdentity(root, mt08CLIKey)
	if err != nil {
		t.Fatalf("load publication identity: %v", err)
	}
	if record == nil {
		t.Fatal("publication identity not persisted")
	}
	if record.TransitionKey != mt08CLIKey || record.PackageID != "test-package" ||
		record.CheckpointNumber != 146 || record.TaskID != "MT07-CLI-TASK" {
		t.Fatalf("record identity mismatch: %+v", record)
	}
	if record.ParentSHA != baseline {
		t.Fatalf("parent SHA = %q, want baseline %q", record.ParentSHA, baseline)
	}
	if record.LocalCommitSHA != head || record.RemoteSHA != head {
		t.Fatalf("record SHAs = local %q remote %q, want published HEAD %q", record.LocalCommitSHA, record.RemoteSHA, head)
	}
	if strings.TrimSpace(record.ManifestFingerprint) == "" {
		t.Fatal("manifest fingerprint missing from persisted identity")
	}
	if record.ConsumedAction != "next-task:MT07-SUCCESSOR" || record.ConsumedAt.IsZero() {
		t.Fatalf("successor action not consumed exactly once: %+v", record)
	}
}

// TestMT08CLIReplayRejectsDuplicateDispatchWithoutMutation proves the replay
// controls: the same request in-process and in a fresh process both reject
// duplicate dispatch explicitly, leaving HEAD, the remote and the persisted
// record exactly as found — no mutation and no inferred success.
func TestMT08CLIReplayRejectsDuplicateDispatchWithoutMutation(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	mt08WriteSuccessorChanges(t, root)

	runtime := mt07CLIRuntime(t, root)
	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("first checkpointAndPublish: %v", err)
	}

	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	remote := strings.TrimSpace(mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation"))
	recordBefore := mt08ReadRecord(t, root)

	// In-process replay: rejected without mutation.
	err := runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("in-process replay must reject duplicate dispatch, got %v", err)
	}

	// Fresh process simulation: release this invocation's ownership so a new
	// invocation acquires the lock anew (as a real fresh process would), then
	// a new Runtime over the same repository and state rejects the same
	// request without mutation.
	runtime.releaseOwnership()
	fresh := mt07CLIRuntime(t, root)
	err = fresh.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "already consumed") {
		t.Fatalf("fresh-process replay must reject duplicate dispatch, got %v", err)
	}

	if now := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); now != head {
		t.Fatalf("replay must not mutate HEAD: %s -> %s", head, now)
	}
	if now := strings.TrimSpace(mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation")); now != remote {
		t.Fatalf("replay must not mutate the remote: %s -> %s", remote, now)
	}
	if after := mt08ReadRecord(t, root); after != recordBefore {
		t.Fatal("replay must not mutate the persisted identity record")
	}
}

// TestMT08CLIResumePublishedPublicationConsumesOnceWithoutRecommit proves the
// resume path: a publication recorded but not consumed (crash before
// consumption) resumes by publishing the proven pending work and consuming the
// successor exactly once, without creating a new commit or checkpoint.
func TestMT08CLIResumePublishedPublicationConsumesOnceWithoutRecommit(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	// Publish the baseline so the trusted remote branch exists.
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07RunGit(t, root, "push", "origin", "v3-preparation")

	// The successor commit exists locally but was never pushed: simulate a
	// crash after commit, before publication completed.
	mt08WriteSuccessorChanges(t, root)
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "MT08 successor")
	local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	record := &v3.PublicationIdentityRecord{
		TransitionKey:       mt08CLIKey,
		PackageID:           "test-package",
		CheckpointNumber:    146,
		TaskID:              "MT07-CLI-TASK",
		ParentSHA:           baseline,
		LocalCommitSHA:      local,
		RemoteSHA:           local,
		ManifestFingerprint: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	if err := v3.PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist publication identity: %v", err)
	}

	runtime := mt07CLIRuntime(t, root)
	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("resume checkpointAndPublish: %v", err)
	}

	// No new commit: HEAD is still the recorded publication commit.
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != local {
		t.Fatalf("resume must not commit: HEAD moved %s -> %s", local, head)
	}
	// The proven pending work (the push) completed and verified.
	if remote := mt08RemoteSHAForMT08(t, root); remote != local {
		t.Fatalf("resume must publish the recorded commit, remote = %q, want %q", remote, local)
	}

	consumed, err := v3.LoadPublicationIdentity(root, mt08CLIKey)
	if err != nil || consumed == nil {
		t.Fatalf("load consumed record: %v", err)
	}
	if consumed.ConsumedAction != "next-task:MT07-SUCCESSOR" || consumed.ConsumedAt.IsZero() {
		t.Fatalf("successor not consumed exactly once on resume: %+v", consumed)
	}
}

// TestMT08CLIUnknownRemoteBlocksResumeWithoutMutation proves the unknown
// remote control: a recorded publication whose trusted remote branch is absent
// blocks before any mutation — no push, no commit, record untouched.
func TestMT08CLIUnknownRemoteBlocksResumeWithoutMutation(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	// Local successor commit; the remote branch is never published.
	mt08WriteSuccessorChanges(t, root)
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "MT08 successor")
	local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	record := &v3.PublicationIdentityRecord{
		TransitionKey:       mt08CLIKey,
		PackageID:           "test-package",
		CheckpointNumber:    146,
		TaskID:              "MT07-CLI-TASK",
		ParentSHA:           baseline,
		LocalCommitSHA:      local,
		RemoteSHA:           local,
		ManifestFingerprint: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	if err := v3.PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist publication identity: %v", err)
	}
	recordBefore := mt08ReadRecord(t, root)

	runtime := mt07CLIRuntime(t, root)
	err := runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "unknown trusted remote") {
		t.Fatalf("missing remote branch must block as unknown remote, got %v", err)
	}

	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != local {
		t.Fatalf("blocked resume must not commit: HEAD moved %s -> %s", local, head)
	}
	if remote := mt08RemoteSHAForMT08(t, root); remote != "" {
		t.Fatalf("blocked resume must not push, remote has %q", remote)
	}
	if after := mt08ReadRecord(t, root); after != recordBefore {
		t.Fatal("blocked resume must not mutate the persisted identity record")
	}
}

// TestMT08CLIDivergedPublicationBlocksResumeWithoutMutation proves the
// divergence control: a remote advanced independently of the recorded local
// publication blocks reconciliation explicitly, without mutation or inferred
// success.
func TestMT08CLIDivergedPublicationBlocksResumeWithoutMutation(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07RunGit(t, root, "push", "origin", "v3-preparation")

	// Local successor commit, not pushed.
	mt08WriteSuccessorChanges(t, root)
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "MT08 successor")
	local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	record := &v3.PublicationIdentityRecord{
		TransitionKey:       mt08CLIKey,
		PackageID:           "test-package",
		CheckpointNumber:    146,
		TaskID:              "MT07-CLI-TASK",
		ParentSHA:           baseline,
		LocalCommitSHA:      local,
		RemoteSHA:           baseline,
		ManifestFingerprint: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	if err := v3.PersistPublicationIdentity(root, record); err != nil {
		t.Fatalf("persist publication identity: %v", err)
	}
	recordBefore := mt08ReadRecord(t, root)

	// The remote advances independently.
	base := filepath.Dir(root)
	clone := filepath.Join(base, "diverge-clone")
	mt07RunGit(t, base, "clone", filepath.Join(base, "tamzrod", "operation_cwal.git"), clone)
	mt07RunGit(t, clone, "fetch", "origin")
	mt07RunGit(t, clone, "checkout", "-b", "v3-preparation", "origin/v3-preparation")
	mt07WriteFile(t, clone, "runtime/v3/impl.go", "package v3\n\n// remote side\n")
	mt07RunGit(t, clone, "config", "user.email", "test@example.com")
	mt07RunGit(t, clone, "config", "user.name", "test")
	mt07RunGit(t, clone, "add", "-A")
	mt07RunGit(t, clone, "commit", "-m", "remote successor")
	mt07RunGit(t, clone, "push", "origin", "v3-preparation")
	divergedRemote := strings.TrimSpace(mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation"))

	runtime := mt07CLIRuntime(t, root)
	err := runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "diverged") {
		t.Fatalf("diverged remote must block resume, got %v", err)
	}

	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != local {
		t.Fatalf("blocked resume must not commit: HEAD moved %s -> %s", local, head)
	}
	if remote := strings.TrimSpace(mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation")); remote != divergedRemote {
		t.Fatalf("blocked resume must not mutate the remote: %s -> %s", divergedRemote, remote)
	}
	if after := mt08ReadRecord(t, root); after != recordBefore {
		t.Fatal("blocked resume must not mutate the persisted identity record")
	}
}

// mt08RemoteSHAForMT08 returns the remote branch SHA, or "" when absent.
func mt08RemoteSHAForMT08(t *testing.T, root string) string {
	t.Helper()
	out := mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation")
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}
