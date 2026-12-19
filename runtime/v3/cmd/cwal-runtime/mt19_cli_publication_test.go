package main

import (
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// MT19 — CLI publication wiring tests for coherent scoped publication: the
// real checkpointAndPublish path verifies the successor preparation on disk
// before commit/push, so externally missing preparation (an uncompleted
// previous record or a state record that does not name the CURRENT task)
// blocks publication even though every manifest path exists.

// TestMT19CLIMissingCompletionRecordBlocksPublication is the S3-06
// reproduction through the real production path: the implementation change and
// checkpoint record are prepared, but the previous task record was never
// completed. The real checkpointAndPublish must block before any mutation — no
// commit, no publication identity record. Against the unmodified
// implementation this publishes successfully (the audit failure).
func TestMT19CLIMissingCompletionRecordBlocksPublication(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	// Successor changes except the completed previous record: the task record
	// is deliberately left at its baseline IN_PROGRESS status.
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP146.md", "# CP146 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT19 change\n")

	runtime := mt07CLIRuntime(t, root)
	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	err := runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "successor preparation incoherent") {
		t.Fatalf("missing completion record must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
	if record, _ := v3.LoadPublicationIdentity(root, mt08CLIKey); record != nil {
		t.Fatal("blocked publication must not persist a publication identity record")
	}
}

// TestMT19CLIStaleStateBlocksPublication extends the S3-06 control through the
// real path: when the state record does not name the CURRENT task carried by
// the hydrated identity, publication blocks even though the completion record
// and checkpoint record are prepared.
func TestMT19CLIStaleStateBlocksPublication(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	// Hydrate the runtime from the baseline state (CURRENT: MT07-CLI-TASK),
	// then rewrite the on-disk state to a stale CURRENT task so the hydrated
	// identity and the prepared records diverge.
	runtime := mt07CLIRuntime(t, root)
	mt07WriteFile(t, root, "workflow/v3/state.md", strings.Replace(mt07CLIState, "Task: MT07-CLI-TASK", "Task: STALE-TASK", 1))
	mt07WriteFile(t, root, "workflow/v3/tasks/MT07-CLI-TASK.md", "# Current\nStatus: COMPLETE\nPackage: test-package\n")
	mt07WriteFile(t, root, "workflow/v3/checkpoints/CP146.md", "# CP146 successor\n")
	mt07WriteFile(t, root, "runtime/v3/impl.go", "package v3\n\n// MT19 change\n")

	baseline := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))

	err := runtime.checkpointAndPublish()
	if err == nil || !strings.Contains(err.Error(), "successor preparation incoherent") {
		t.Fatalf("stale state must block publication, got %v", err)
	}
	if head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD")); head != baseline {
		t.Fatalf("blocked publication must not commit: HEAD moved %s -> %s", baseline, head)
	}
}

// TestMT19CLICoherentPublicationPublishes is the positive control through the
// real path: with the fully coherent successor preparation (completed previous
// record, state naming CURRENT, checkpoint record and implementation change),
// checkpointAndPublish publishes exactly one coherent successor commit with
// remote SHA equality and a clean exit.
func TestMT19CLICoherentPublicationPublishes(t *testing.T) {
	root, _ := mt07CLIFixtureRepo(t)

	mt08WriteSuccessorChanges(t, root)

	runtime := mt07CLIRuntime(t, root)
	if err := runtime.checkpointAndPublish(); err != nil {
		t.Fatalf("checkpointAndPublish with coherent preparation: %v", err)
	}

	head := strings.TrimSpace(mt07RunGit(t, root, "rev-parse", "HEAD"))
	remoteOut := mt07RunGit(t, root, "ls-remote", "origin", "v3-preparation")
	if fields := strings.Fields(remoteOut); len(fields) == 0 || fields[0] != head {
		t.Fatalf("remote SHA = %q, want published HEAD %q", remoteOut, head)
	}
	out := mt07RunGit(t, root, "show", "--pretty=format:", "--name-only", head)
	var committed []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			committed = append(committed, line)
		}
	}
	want := []string{
		"runtime/v3/impl.go",
		"workflow/v3/checkpoints/CP146.md",
		"workflow/v3/state.md",
		"workflow/v3/tasks/MT07-CLI-TASK.md",
	}
	if strings.Join(committed, ",") != strings.Join(want, ",") {
		t.Fatalf("commit paths = %v, want exactly manifest %v", committed, want)
	}
	if status := strings.TrimSpace(mt07RunGit(t, root, "status", "--porcelain", "--")); status != "" {
		t.Fatalf("publication did not exit clean: %s", status)
	}
}