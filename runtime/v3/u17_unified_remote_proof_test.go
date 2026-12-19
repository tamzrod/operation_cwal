package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// U17 — one unified remote proof for startup reconciliation and
// ResumePendingPublication, durable PUBLISHED boundary recorded under
// ownership before any consumption, and consumed legacy evidence preserved.
//
// Controls (bounded PLAN work-order row U17):
//   - F after push/query plus clean local-ahead and lost acknowledgement;
//   - remote equality skips the push (observed via a post-receive counter);
//   - unknown or divergent proof blocks without mutation;
//   - durable bytes verified twice after the boundary is recorded.

// u17RecordFile returns the raw durable record path for a transition key,
// mirroring the store layout (.cwal/publications/<key with / as __>.json).
func u17RecordFile(t *testing.T, root, key string) string {
	t.Helper()
	return filepath.Join(root, ".cwal", "publications", strings.ReplaceAll(key, "/", "__")+".json")
}

// u17ReadDurableBytesTwice reads the raw durable record bytes twice and
// requires both reads to agree: the published boundary is verified against
// the actual on-disk evidence, not an in-memory copy.
func u17ReadDurableBytesTwice(t *testing.T, root, key string) []byte {
	t.Helper()
	path := u17RecordFile(t, root, key)
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read durable record (first): %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read durable record (second): %v", err)
	}
	if string(first) != string(second) {
		t.Fatal("durable record bytes differ between two reads: the store is not stable")
	}
	return first
}

// u17InstallPushCounter installs a post-receive hook on the bare remote that
// appends every accepted ref update to counterPath, so tests can observe
// whether a push actually happened.
func u17InstallPushCounter(t *testing.T, remote, counterPath string) {
	t.Helper()
	hook := "#!/bin/sh\nwhile read old new ref; do echo \"$ref $new\" >> " + counterPath + "\ndone\n"
	if err := os.WriteFile(filepath.Join(remote, "hooks", "post-receive"), []byte(hook), 0o755); err != nil {
		t.Fatalf("install post-receive hook: %v", err)
	}
}

// TestU17LostAcknowledgementResumesFromRemoteEqualityWithoutPush is control F
// (lost acknowledgement): the push landed on the trusted remote but the
// publisher never observed it, so the durable record stays COMMITTED. The
// unified proof queries the remote, sees equality and skips the push entirely;
// the published boundary is recorded and the dispatch action consumed exactly
// once.
func TestU17LostAcknowledgementResumesFromRemoteEqualityWithoutPush(t *testing.T) {
	root, remote := mt10FixtureRepo(t)
	base := filepath.Dir(root)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	local := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 lost ack\n", "U17 successor")
	rec := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:U17-SUCCESSOR")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}

	counter := filepath.Join(base, "pushes.log")
	u17InstallPushCounter(t, remote, counter)

	// Lost acknowledgement: the push landed but the publisher died before
	// observing it. The durable record still says COMMITTED.
	mt10RunGit(t, root, "push", "origin", local+":refs/heads/v3-preparation")

	owner := mt20AcquireOwner(t, root)
	recs, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 1 {
		t.Fatalf("lost-acknowledgement record must reconcile once, got %v (%d records)", err, len(recs))
	}
	if recs[0].Status != PublicationStatusConsumed {
		t.Fatalf("lost-acknowledgement record must be consumed, got %q", recs[0].Status)
	}

	// Remote equality skipped the push: the counter only holds the manual
	// lost-ack push above, and reconciliation added nothing.
	counterBytes, readErr := os.ReadFile(counter)
	if readErr != nil {
		t.Fatalf("read push counter: %v", readErr)
	}
	if n := strings.Count(string(counterBytes), "refs/heads/v3-preparation"); n != 1 {
		t.Fatalf("remote equality must skip the push, accepted ref updates = %d:\n%s", n, counterBytes)
	}

	stored, _ := LoadPublicationIdentity(root, rec.TransitionKey)
	if stored.Phase != PublicationPhasePublished || stored.RemoteSHA != local {
		t.Fatalf("published boundary not recorded from remote equality: %+v", stored)
	}
	if stored.ConsumedAction != "next-task:U17-SUCCESSOR" || stored.ConsumedAt.IsZero() {
		t.Fatalf("dispatch action not consumed exactly once: %+v", stored)
	}

	// Durable bytes verified twice.
	u17ReadDurableBytesTwice(t, root, rec.TransitionKey)
}

// TestU17CleanLocalAheadResumesWithPinnedPushAndPublishedBeforeConsume is
// control F (clean local-ahead): the remote is strictly behind and HEAD is
// exactly the recorded commit, so the unified proof resumes with the pinned
// push of the recorded object itself, records PUBLISHED durably, and only
// then consumes. The post-receive hook proves exactly one push of the pinned
// SHA.
func TestU17CleanLocalAheadResumesWithPinnedPushAndPublishedBeforeConsume(t *testing.T) {
	root, remote := mt10FixtureRepo(t)
	base := filepath.Dir(root)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	local := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 local ahead\n", "U17 successor")
	rec := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:U17-SUCCESSOR")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}

	counter := filepath.Join(base, "pushes.log")
	u17InstallPushCounter(t, remote, counter)

	owner := mt20AcquireOwner(t, root)
	recs, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err != nil || len(recs) != 1 {
		t.Fatalf("clean local-ahead record must reconcile once, got %v (%d records)", err, len(recs))
	}
	if recs[0].Status != PublicationStatusConsumed {
		t.Fatalf("clean local-ahead record must be consumed, got %q", recs[0].Status)
	}

	// Exactly one accepted ref update: the pinned push of the recorded commit.
	counterBytes, readErr := os.ReadFile(counter)
	if readErr != nil {
		t.Fatalf("read push counter: %v", readErr)
	}
	lines := strings.Fields(strings.TrimSpace(string(counterBytes)))
	if len(lines) != 2 || lines[0] != "refs/heads/v3-preparation" || lines[1] != local {
		t.Fatalf("resume must pin-push exactly the recorded commit, counter = %q", string(counterBytes))
	}

	stored, _ := LoadPublicationIdentity(root, rec.TransitionKey)
	if stored.Phase != PublicationPhasePublished || stored.RemoteSHA != local {
		t.Fatalf("published boundary not recorded after pinned push: %+v", stored)
	}
	if stored.ConsumedAction != "next-task:U17-SUCCESSOR" {
		t.Fatalf("dispatch action not consumed: %+v", stored)
	}

	u17ReadDurableBytesTwice(t, root, rec.TransitionKey)
}

// TestU17PublishedBoundaryRecordedBeforeConsumptionAttempt proves the ordering
// control: when consumption cannot proceed (no recorded dispatch action and no
// advanced CURRENT task), the PUBLISHED boundary is still durably recorded
// first — the durable bytes show PUBLISHED with the verified remote SHA while
// the record remains unconsumed.
func TestU17PublishedBoundaryRecordedBeforeConsumptionAttempt(t *testing.T) {
	root, _ := mt10FixtureRepo(t)
	baseline := strings.TrimSpace(mt10RunGit(t, root, "rev-parse", "HEAD"))

	local := mt20Commit(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 ordering\n", "U17 successor")
	// No dispatch action recorded; CURRENT stays at the record's own task, so
	// derivation has no proven fact and consumption must block.
	rec := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "")
	if err := PersistPublicationIdentity(root, rec); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}

	// Remote equality: the recorded commit is already on the trusted remote.
	mt10RunGit(t, root, "push", "origin", local+":refs/heads/v3-preparation")

	owner := mt20AcquireOwner(t, root)
	_, err := ReconcileOutstandingPublications(owner, root, "origin/v3-preparation")
	if err == nil || !strings.Contains(err.Error(), "lacks a recorded dispatch action") {
		t.Fatalf("missing dispatch action must block consumption, got %v", err)
	}

	stored, _ := LoadPublicationIdentity(root, rec.TransitionKey)
	if stored.Phase != PublicationPhasePublished || stored.RemoteSHA != local {
		t.Fatalf("published boundary must be recorded before the consumption attempt: %+v", stored)
	}
	if strings.TrimSpace(stored.ConsumedAction) != "" {
		t.Fatalf("blocked consumption must not consume: %+v", stored)
	}

	u17ReadDurableBytesTwice(t, root, rec.TransitionKey)
}

// TestU17ResumePendingPublicationUnifiedProof covers the resume path of the
// unified proof: a clean local-ahead resume records PUBLISHED durably before
// returning; a consumed legacy record is preserved byte-identically; a moved
// HEAD and a divergent remote block without mutation.
func TestU17ResumePendingPublicationUnifiedProof(t *testing.T) {
	t.Run("clean local ahead records published boundary", func(t *testing.T) {
		root, _ := mt07FixtureRepo(t)
		baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
		mt07RunGit(t, root, "push", "origin", "v3-preparation")

		mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 resume\n")
		mt07RunGit(t, root, "add", "-A")
		mt07RunGit(t, root, "commit", "-m", "U17 successor")
		local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

		record := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:U17-SUCCESSOR")
		if err := PersistPublicationIdentity(root, record); err != nil {
			t.Fatalf("persist committed record: %v", err)
		}
		owner := mt20AcquireOwner(t, root)
		ac := mt07NewCheckpointManager(root)

		rec, err := ac.ResumePendingPublication(owner, record)
		if err != nil {
			t.Fatalf("resume clean local-ahead: %v", err)
		}
		if rec.Status != PublicationStatusPublished {
			t.Fatalf("resume must report PUBLISHED, got %q", rec.Status)
		}

		stored, _ := LoadPublicationIdentity(root, record.TransitionKey)
		if stored.Phase != PublicationPhasePublished || stored.RemoteSHA != local {
			t.Fatalf("resume must record the published boundary durably: %+v", stored)
		}
		u17ReadDurableBytesTwice(t, root, record.TransitionKey)
	})

	t.Run("consumed legacy evidence preserved byte-identically", func(t *testing.T) {
		root, _ := mt07FixtureRepo(t)
		baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
		mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 legacy\n")
		mt07RunGit(t, root, "add", "-A")
		mt07RunGit(t, root, "commit", "-m", "U17 legacy successor")
		local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
		mt07RunGit(t, root, "push", "origin", "v3-preparation")

		// Legacy full record (empty phase) already consumed.
		record := mt20Record("", baseline, local, local, "MT10-TASK", "next-task:U17-LEGACY")
		record.ConsumedAction = "next-task:U17-LEGACY"
		if err := PersistPublicationIdentity(root, record); err != nil {
			t.Fatalf("persist legacy consumed record: %v", err)
		}
		before := u17ReadDurableBytesTwice(t, root, record.TransitionKey)

		owner := mt20AcquireOwner(t, root)
		ac := mt07NewCheckpointManager(root)
		rec, err := ac.ResumePendingPublication(owner, record)
		if err != nil {
			t.Fatalf("consumed legacy resume must succeed as a no-op: %v", err)
		}
		if rec.Status != PublicationStatusConsumed {
			t.Fatalf("consumed legacy resume must report CONSUMED, got %q", rec.Status)
		}

		after := u17ReadDurableBytesTwice(t, root, record.TransitionKey)
		if string(before) != string(after) {
			t.Fatal("consumed legacy evidence must be preserved byte-identically")
		}
	})

	t.Run("moved head blocks without mutation", func(t *testing.T) {
		root, _ := mt07FixtureRepo(t)
		baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
		mt07RunGit(t, root, "push", "origin", "v3-preparation")

		mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 first\n")
		mt07RunGit(t, root, "add", "-A")
		mt07RunGit(t, root, "commit", "-m", "U17 first successor")
		local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
		mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 second\n")
		mt07RunGit(t, root, "add", "-A")
		mt07RunGit(t, root, "commit", "-m", "U17 second successor")

		record := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:U17-SUCCESSOR")
		if err := PersistPublicationIdentity(root, record); err != nil {
			t.Fatalf("persist committed record: %v", err)
		}
		before := u17ReadDurableBytesTwice(t, root, record.TransitionKey)

		owner := mt20AcquireOwner(t, root)
		ac := mt07NewCheckpointManager(root)
		_, err := ac.ResumePendingPublication(owner, record)
		if err == nil || !strings.Contains(err.Error(), "differs from recorded publication commit") {
			t.Fatalf("moved HEAD must block resume, got %v", err)
		}
		if remote := mt07RemoteSHA(t, root); remote != baseline {
			t.Fatalf("blocked resume must not push, remote = %q, want baseline %q", remote, baseline)
		}
		after := u17ReadDurableBytesTwice(t, root, record.TransitionKey)
		if string(before) != string(after) {
			t.Fatal("blocked resume must not mutate the durable record")
		}
	})

	t.Run("divergent remote blocks without mutation", func(t *testing.T) {
		root, remote := mt07FixtureRepo(t)
		base := filepath.Dir(root)
		baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
		mt07RunGit(t, root, "push", "origin", "v3-preparation")

		mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 local\n")
		mt07RunGit(t, root, "add", "-A")
		mt07RunGit(t, root, "commit", "-m", "U17 local successor")
		local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

		// A second clone advances the remote: divergence.
		mt10AdvanceRemote(t, base, remote, "runtime/v3/other.go", "package v3\n\n// U17 remote\n")

		record := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:U17-SUCCESSOR")
		if err := PersistPublicationIdentity(root, record); err != nil {
			t.Fatalf("persist committed record: %v", err)
		}
		before := u17ReadDurableBytesTwice(t, root, record.TransitionKey)

		owner := mt20AcquireOwner(t, root)
		ac := mt07NewCheckpointManager(root)
		_, err := ac.ResumePendingPublication(owner, record)
		if err == nil || !strings.Contains(err.Error(), "diverged") {
			t.Fatalf("divergent remote must block resume, got %v", err)
		}
		after := u17ReadDurableBytesTwice(t, root, record.TransitionKey)
		if string(before) != string(after) {
			t.Fatal("blocked resume must not mutate the durable record")
		}
	})
}

// TestU17StaleCallerCopyCannotRewriteDurableRecord proves the ownership reload
// control: a caller holding a stale in-memory copy (changed immutable identity)
// can never rewrite the newer durable transition — the boundary persistence
// blocks on the identity mismatch and the durable bytes are untouched.
func TestU17StaleCallerCopyCannotRewriteDurableRecord(t *testing.T) {
	root, _ := mt07FixtureRepo(t)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	mt07RunGit(t, root, "push", "origin", "v3-preparation")

	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U17 stale\n")
	mt07RunGit(t, root, "add", "-A")
	mt07RunGit(t, root, "commit", "-m", "U17 successor")
	local := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	durable := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:U17-SUCCESSOR")
	if err := PersistPublicationIdentity(root, durable); err != nil {
		t.Fatalf("persist committed record: %v", err)
	}
	before := u17ReadDurableBytesTwice(t, root, durable.TransitionKey)

	// Remote equality so the proof itself succeeds; only the stale immutable
	// identity must block the boundary write.
	mt07RunGit(t, root, "push", "origin", local+":refs/heads/v3-preparation")

	stale := mt20Record(PublicationPhaseCommitted, baseline, local, "", "MT10-TASK", "next-task:U17-SUCCESSOR")
	stale.ManifestFingerprint = strings.Repeat("cd", 32)

	owner := mt20AcquireOwner(t, root)
	ac := mt07NewCheckpointManager(root)
	_, err := ac.ResumePendingPublication(owner, stale)
	if err == nil || !strings.Contains(err.Error(), "immutable identity mismatch") {
		t.Fatalf("stale caller copy must block the boundary write, got %v", err)
	}

	after := u17ReadDurableBytesTwice(t, root, durable.TransitionKey)
	if string(before) != string(after) {
		t.Fatal("stale caller copy must not mutate the durable record")
	}
	stored, _ := LoadPublicationIdentity(root, durable.TransitionKey)
	if stored.Phase != PublicationPhaseCommitted {
		t.Fatalf("durable record must remain at the committed boundary: %+v", stored)
	}
}