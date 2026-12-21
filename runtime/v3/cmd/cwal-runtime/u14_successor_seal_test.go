package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// U14 (V3-ROAD-001): the sealed successor expectation joins the rendered
// workflow outputs to the frozen tree at preparation time, and the durable
// PENDING publication intent is persisted before the first workflow output.
// These controls prove: a fault at the first persistence leaves the workflow
// unchanged; a kill after any later file preserves the intent; post-verification
// implementation mutations and post-preparation workflow mutations can never
// replace an expected input; and the clean MT21 path remains usable end to end.

// u14TransitionKey is the pre-advance hydrated identity key of the U13/U14
// fixture (checkpoint 152, CURRENT MT14-PREV-TASK).
const u14TransitionKey = "CP152/" + u13Current

// u14FixtureRuntime anchors a Runtime at the U13 fixture repository with fresh
// verification time so the sealed publication path can resolve the successor.
func u14FixtureRuntime(t *testing.T, root, state string) *Runtime {
	t.Helper()
	runtime := u13FixtureRuntime(t, root, state)
	runtime.pendingVerification.VerifiedAt = time.Now().UnixMilli()

	// U18: publication claims are owned — mirror the production bootstrap,
	// which retains invocation ownership through publication (U06).
	owner, err := v3.AcquireInvocationOwnership(root)
	if err != nil {
		t.Fatalf("acquire invocation ownership: %v", err)
	}
	runtime.ownership = owner
	t.Cleanup(runtime.releaseOwnership)
	return runtime
}

// TestU14_FaultedIntentPersistenceLeavesWorkflowUnchanged proves the first
// durability boundary: a fault at the PENDING intent persistence leaves the
// workflow byte-identical — no checkpoint record, no state or task mutation and
// no publication record — because the intent is persisted before the first
// workflow output.
func TestU14_FaultedIntentPersistenceLeavesWorkflowUnchanged(t *testing.T) {
	root, state := u13FixtureRepo(t)
	runtime := u13FixtureRuntime(t, root, state)

	// Fault the intent persistence: the temporary record sibling cannot be
	// written because its path is occupied by a directory. The record file
	// itself does not exist, so the load path still sees no record and the
	// fault lands exactly on the first persistence.
	tmpDir := filepath.Join(root, ".cwal", "publications", "CP152__MT14-PREV-TASK.json.tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		t.Fatalf("create fault directory: %v", err)
	}

	stateBefore := mustRead(t, filepath.Join(root, v3.ManifestStatePath))
	taskBefore := mustRead(t, filepath.Join(root, "workflow/v3/tasks", u13Current+".md"))

	err := runtime.prepareSuccessor()
	if err == nil || !strings.Contains(err.Error(), "persist pending publication intent") {
		t.Fatalf("faulted intent persistence must block successor materialization, got %v", err)
	}

	// The workflow is byte-identical: no checkpoint record, no state or task
	// mutation, and no publication record was created.
	if got := mustRead(t, filepath.Join(root, v3.ManifestStatePath)); string(got) != string(stateBefore) {
		t.Fatal("state was mutated despite faulted intent persistence")
	}
	if got := mustRead(t, filepath.Join(root, "workflow/v3/tasks", u13Current+".md")); string(got) != string(taskBefore) {
		t.Fatal("prior task was mutated despite faulted intent persistence")
	}
	if _, err := os.Stat(filepath.Join(root, "workflow/v3/checkpoints", "CP153.md")); !os.IsNotExist(err) {
		t.Fatalf("checkpoint record written despite faulted intent persistence: %v", err)
	}
	record, loadErr := v3.LoadPublicationIdentity(root, u14TransitionKey)
	if loadErr != nil || record != nil {
		t.Fatalf("no publication record may exist after faulted persistence: %+v %v", record, loadErr)
	}
}

// TestU14_KillAfterFirstFilePreservesIntent proves the second durability
// boundary: a kill after the first workflow output (the checkpoint record) but
// before the state write preserves the durable PENDING intent with exactly the
// sealed identity, while the remaining workflow records stay unchanged.
func TestU14_KillAfterFirstFilePreservesIntent(t *testing.T) {
	root, state := u13FixtureRepo(t)
	runtime := u13FixtureRuntime(t, root, state)

	// Simulate the kill boundary: the prior task record cannot be written, so
	// preparation fails after the first workflow output (CP153.md) and before
	// the state write.
	taskPath := filepath.Join(root, "workflow/v3/tasks", u13Current+".md")
	if err := os.Chmod(taskPath, 0o444); err != nil {
		t.Fatalf("chmod prior task: %v", err)
	}
	defer func() { _ = os.Chmod(taskPath, 0o644) }()

	stateBefore := mustRead(t, filepath.Join(root, v3.ManifestStatePath))
	taskBefore := mustRead(t, taskPath)
	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	if err := runtime.prepareSuccessor(); err == nil {
		t.Fatal("write failure after the first workflow output must surface")
	}

	// The first workflow output exists with the rendered checkpoint content.
	cpContent := string(mustRead(t, filepath.Join(root, "workflow/v3/checkpoints", "CP153.md")))
	if !strings.HasPrefix(cpContent, "# CP153 — "+u13Current+" completed\n") {
		t.Fatalf("checkpoint record does not carry the rendered content:\n%s", cpContent)
	}

	// The durable PENDING intent carries exactly the sealed identity.
	record, err := v3.LoadPublicationIdentity(root, u14TransitionKey)
	if err != nil || record == nil {
		t.Fatalf("load publication identity: %v %+v", err, record)
	}
	if record.TransitionKey != u14TransitionKey || record.PackageID != "V3-P001" ||
		record.CheckpointNumber != u13CP || record.TaskID != u13Current || record.ParentSHA != head {
		t.Fatalf("durable intent identity mismatch: %+v", record)
	}
	if record.Phase != v3.PublicationPhasePending {
		t.Fatalf("durable intent phase = %q, want PENDING", record.Phase)
	}
	if strings.TrimSpace(record.LocalCommitSHA) != "" || strings.TrimSpace(record.RemoteSHA) != "" ||
		strings.TrimSpace(record.ConsumedAction) != "" {
		t.Fatalf("pending intent must not carry commit or consumption identity: %+v", record)
	}
	if len(record.ManifestFingerprint) != 64 {
		t.Fatalf("durable intent manifest fingerprint malformed: %q", record.ManifestFingerprint)
	}

	// The remaining workflow records are unchanged: the state still carries the
	// previous identity and the prior task is not completed.
	if got := mustRead(t, filepath.Join(root, v3.ManifestStatePath)); string(got) != string(stateBefore) {
		t.Fatal("state was mutated after the kill boundary")
	}
	if got := mustRead(t, taskPath); string(got) != string(taskBefore) {
		t.Fatal("prior task was mutated after the kill boundary")
	}
}

// TestU14_MutatedInputsCannotReplaceExpected proves the sealed expectation is
// immutable: a post-verification implementation mutation blocks sealing (C),
// and a post-preparation workflow mutation cannot replace an expected input at
// publication (D).
func TestU14_MutatedInputsCannotReplaceExpected(t *testing.T) {
	t.Run("implementation mutation after verification blocks sealing", func(t *testing.T) {
		root, state := u13FixtureRepo(t)
		runtime := u13FixtureRuntime(t, root, state)

		// Mutate the implementation input after the evidence was bound.
		mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// post-verification mutation\n")

		stateBefore := mustRead(t, filepath.Join(root, v3.ManifestStatePath))
		err := runtime.prepareSuccessor()
		if err == nil || !strings.Contains(err.Error(), "frozen implementation inputs changed after verification") {
			t.Fatalf("post-verification implementation mutation must block sealing, got %v", err)
		}
		if got := mustRead(t, filepath.Join(root, v3.ManifestStatePath)); string(got) != string(stateBefore) {
			t.Fatal("state was mutated despite blocked sealing")
		}
		if _, err := os.Stat(filepath.Join(root, "workflow/v3/checkpoints", "CP153.md")); !os.IsNotExist(err) {
			t.Fatalf("checkpoint record written despite blocked sealing: %v", err)
		}
		record, loadErr := v3.LoadPublicationIdentity(root, u14TransitionKey)
		if loadErr != nil || record != nil {
			t.Fatalf("no publication record may exist after blocked sealing: %+v %v", record, loadErr)
		}
	})

	t.Run("workflow mutation after preparation cannot replace expected input", func(t *testing.T) {
		root, state := u13FixtureRepo(t)
		runtime := u14FixtureRuntime(t, root, state)
		runtime.checkpoint = v3.NewAtomicCheckpoint(runtime.controller, nil, nil, nil)
		if err := runtime.checkpoint.SetPublicationTarget("origin", "v3-preparation"); err != nil {
			panic(err)
		}

		// The real lifecycle verifies before preparation: the controller
		// advances to VERIFY so publication can transition onward.
		if err := runtime.controller.Verify(); err != nil {
			t.Fatalf("verify transition: %v", err)
		}
		if err := runtime.prepareSuccessor(); err != nil {
			t.Fatalf("prepareSuccessor: %v", err)
		}

		// Mutate the sealed checkpoint record after preparation: publication
		// must block at manifest validation instead of publishing the mutation.
		cpPath := filepath.Join(root, "workflow/v3/checkpoints", "CP153.md")
		mutated := string(mustRead(t, cpPath)) + "\nmutated after sealing\n"
		if err := os.WriteFile(cpPath, []byte(mutated), 0o644); err != nil {
			t.Fatalf("mutate checkpoint: %v", err)
		}

		err := runtime.checkpointAndPublish()
		if err == nil || !strings.Contains(err.Error(), "does not match manifest fingerprint") {
			t.Fatalf("post-preparation mutation must block publication, got %v", err)
		}

		// The durable intent never advanced to a committed boundary.
		record, loadErr := v3.LoadPublicationIdentity(root, u14TransitionKey)
		if loadErr != nil || record == nil {
			t.Fatalf("load publication identity: %v %+v", err, record)
		}
		if record.Phase != v3.PublicationPhasePending || strings.TrimSpace(record.LocalCommitSHA) != "" {
			t.Fatalf("blocked publication must not advance the durable intent: %+v", record)
		}
	})
}

// u14FixtureRepoWithRemote builds the U13 fixture repository against a bare
// origin remote so the clean publication path can push and verify remote SHA
// equality. .cwal is ignored so publication identities never dirty the checkout.
func u14FixtureRepoWithRemote(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	remote := filepath.Join(base, "tamzrod", "operation_cwal.git")

	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	mt11RunGit(t, base, "init", "--bare", remote)
	mt11RunGit(t, base, "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/v3-preparation")
	mt11RunGit(t, root, "init")
	mt11RunGit(t, root, "checkout", "-b", "v3-preparation")
	mt11RunGit(t, root, "config", "user.email", "u14@example.com")
	mt11RunGit(t, root, "config", "user.name", "U14")
	mt11RunGit(t, root, "remote", "add", "origin", remote)

	state := u13GoldenState()
	mt11WriteFile(t, root, ".gitignore", ".cwal/\n")
	mt11WriteFile(t, root, v3.ManifestStatePath, state)
	mt11WriteFile(t, root, "workflow/v3/tasks/"+u13Current+".md", "# MT14 previous task record\nPackage: V3-P001\nStatus: IN_PROGRESS\n")
	mt11WriteFile(t, root, "workflow/v3/tasks/"+u13Successor+".md", "# MT14 successor record\nPackage: V3-P001\nStatus: PROMOTED\n")
	mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n")
	mt11RunGit(t, root, "add", "-A")
	mt11RunGit(t, root, "commit", "-m", "u14 baseline")
	mt11RunGit(t, root, "push", "-u", "origin", "v3-preparation")
	// Uncommitted implementation change: publication requires a concrete
	// implementation path and the workflow tree must stay clean.
	mt11WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// U14 fixture change\n")
	return root, remote
}

// TestU14_CleanPathRemainsUsable proves the clean MT21 path remains usable end
// to end: preparation seals and persists the intent before any workflow write,
// publication commits exactly the sealed expectation, pushes it and verifies
// remote SHA equality, and the successor is consumed exactly once.
func TestU14_CleanPathRemainsUsable(t *testing.T) {
	root, _ := u14FixtureRepoWithRemote(t)
	state := u13GoldenState()
	runtime := u14FixtureRuntime(t, root, state)
	runtime.checkpoint = v3.NewAtomicCheckpoint(runtime.controller, nil, nil, nil)
	if err := runtime.checkpoint.SetPublicationTarget("origin", "v3-preparation"); err != nil {
		panic(err)
	}

	// The real lifecycle verifies before preparation: the controller advances
	// to VERIFY so publication can transition onward.
	if err := runtime.controller.Verify(); err != nil {
		t.Fatalf("verify transition: %v", err)
	}

	baseline := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	if err := runtime.prepareSuccessor(); err != nil {
		t.Fatalf("prepareSuccessor: %v", err)
	}
	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("checkpointAndPublish: %v", err)
	}

	head := strings.TrimSpace(mt11RunGit(t, root, "rev-parse", "HEAD"))

	// Remote SHA equality and a clean tree.
	rsOut := strings.TrimSpace(mt11RunGit(t, root, "ls-remote", "origin", "v3-preparation"))
	rs := ""
	if fields := strings.Fields(rsOut); len(fields) > 0 {
		rs = fields[0]
	}
	if rs != head {
		t.Fatalf("remote SHA = %q, want published HEAD %q", rs, head)
	}
	if status := strings.TrimSpace(mt11RunGit(t, root, "status", "--porcelain")); status != "" {
		t.Fatalf("publication did not exit clean: %s", status)
	}

	// The commit carries exactly the sealed expectation.
	out := mt11RunGit(t, root, "show", "--pretty=format:", "--name-only", head)
	var committed []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			committed = append(committed, line)
		}
	}
	want := []string{
		"runtime/v3/impl.go",
		fmt.Sprintf("workflow/v3/checkpoints/CP%d.md", u13CP),
		v3.ManifestStatePath,
		"workflow/v3/tasks/" + u13Current + ".md",
	}
	if strings.Join(committed, ",") != strings.Join(want, ",") {
		t.Fatalf("commit paths = %v, want exactly sealed manifest %v", committed, want)
	}

	// The durable record advanced through every boundary and consumed exactly
	// one successor action.
	record, err := v3.LoadPublicationIdentity(root, u14TransitionKey)
	if err != nil || record == nil {
		t.Fatalf("load publication identity: %v %+v", err, record)
	}
	if record.TransitionKey != u14TransitionKey || record.PackageID != "V3-P001" ||
		record.CheckpointNumber != u13CP || record.TaskID != u13Current {
		t.Fatalf("record identity mismatch: %+v", record)
	}
	if record.ParentSHA != baseline || record.LocalCommitSHA != head || record.RemoteSHA != head {
		t.Fatalf("record SHAs = parent %q local %q remote %q, want %q/%q/%q",
			record.ParentSHA, record.LocalCommitSHA, record.RemoteSHA, baseline, head, head)
	}
	if record.Phase != v3.PublicationPhasePublished {
		t.Fatalf("record phase = %q, want PUBLISHED", record.Phase)
	}
	if record.ConsumedAction != "next-task:"+u13Successor || record.ConsumedAt.IsZero() {
		t.Fatalf("successor action not consumed exactly once: %+v", record)
	}

	// The published state carries the single incremented checkpoint and the
	// successor CURRENT.
	publishedState := mt11RunGit(t, root, "show", head+":"+v3.ManifestStatePath)
	if !strings.Contains(publishedState, "Checkpoint: 153") || !strings.Contains(publishedState, "Task: "+u13Successor) {
		t.Fatalf("published state does not carry the successor identity:\n%s", publishedState)
	}
}