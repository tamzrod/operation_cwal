package v3

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// MT04 — Use the MT03 selector in both bootstrap paths and controller completion.
// Fresh processes must agree on the next identity from validated state and
// concrete records; exhaustion persists a bounded planning action or explicit
// blocker that reloads unchanged. Negative controls: completed CURRENT plus
// blocked R1 never dispatch either; repeats across restarts show no R1/R2
// oscillation, no empty executable READY and no duplicate promotion.

// mt04FixtureRunner builds the deterministic bootstrap runner for a fixture
// rooted at root with the given state content.
func mt04FixtureRunner(t *testing.T, root, stateContent string) *fixtureBootstrapRunner {
	t.Helper()

	runner := newFixtureBootstrapRunner()
	runner.set(root+"\n", "git", "rev-parse", "--show-toplevel")
	runner.set("https://github.com/tamzrod/operation_cwal.git\n", "git", "config", "--get", "remote.origin.url")
	runner.set("v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "HEAD")
	runner.set("origin/v3-preparation\n", "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	runner.set("", "git", "status", "--short")
	// MT10: the trusted upstream is fetched exactly once during initialization.
	runner.set("", "git", "fetch", "origin")
	runner.set("0\t0\n", "git", "rev-list", "--left-right", "--count", "origin/v3-preparation...HEAD")
	runner.set(stateContent, "cat", filepath.Join(root, "workflow", "v3", "state.md"))
	runner.set("fixture-baseline-sha\n", "git", "rev-parse", "HEAD")
	return runner
}

// mt04WriteTaskRecord writes a concrete task record under the fixture root.
func mt04WriteTaskRecord(t *testing.T, root, taskID, content string) {
	t.Helper()
	path := filepath.Join(root, "workflow", "v3", "tasks", taskID+".md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir task record dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write task record %s: %v", path, err)
	}
}

// mt04BootstrapConfig returns the armed bootstrap configuration for fixtures.
func mt04BootstrapConfig(attemptID string) *BootstrapConfig {
	return &BootstrapConfig{TrustedRepository: "tamzrod/operation_cwal",
		PackageID:       "V3-P001",
		Branch:          "v3-preparation",
		TrustedUpstream: "origin/v3-preparation",
		TargetTokens:    20000,
		WarningTokens:   16000,
		WriterID:        "test-writer",
		AttemptID:       attemptID,
	}
}

// TestMT04FreshProcessesAgreeOnNextIdentity verifies that two fresh bootstrap
// processes over the same validated state and concrete records agree on the
// next identity, selected by explicit priority rather than queue order.
func TestMT04FreshProcessesAgreeOnNextIdentity(t *testing.T) {
	root := t.TempDir()

	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 142

## CURRENT
Task: CURRENT-TASK

## Queued objectives
- ALPHA-TASK Lower priority queued objective
- BETA-TASK Higher priority queued objective
`
	writeContextFixture(t, root, "CURRENT-TASK")
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "ALPHA-TASK", "# Alpha\nStatus: PROMOTED\nPackage: V3-P001\nPriority: 2\n")
	mt04WriteTaskRecord(t, root, "BETA-TASK", "# Beta\nStatus: IN_PROGRESS\nPackage: V3-P001\nPriority: 1\n")

	// First fresh process.
	runner1 := mt04FixtureRunner(t, root, stateContent)
	packet1, err := bootstrapWithRunner(context.Background(), mt04BootstrapConfig("mt04-attempt-1"), runner1)
	if err != nil {
		t.Fatalf("first bootstrap failed: %v", err)
	}
	if packet1.Status != "READY" {
		t.Fatalf("first packet status=%q reason=%q", packet1.Status, packet1.Reason)
	}
	if packet1.NextTask != "BETA-TASK" {
		t.Fatalf("first process selected %q, want BETA-TASK (highest explicit priority)", packet1.NextTask)
	}
	if packet1.PlanningAction != nil {
		t.Fatalf("eligible selection must not persist a planning action, got %+v", packet1.PlanningAction)
	}

	// Second fresh process with a reordered queue: identity must be unchanged.
	// A fresh process resumes the same registered attempt identity (MT16
	// writer exclusion: a distinct attempt ID cannot register while active).
	reordered := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 142

## CURRENT
Task: CURRENT-TASK

## Queued objectives
- BETA-TASK Higher priority queued objective
- ALPHA-TASK Lower priority queued objective
`
	runner2 := mt04FixtureRunner(t, root, reordered)
	packet2, err := bootstrapWithRunner(context.Background(), mt04BootstrapConfig("mt04-attempt-1"), runner2)
	if err != nil {
		t.Fatalf("second bootstrap failed: %v", err)
	}
	if packet2.Status != "READY" {
		t.Fatalf("second packet status=%q reason=%q", packet2.Status, packet2.Reason)
	}
	if packet2.NextTask != packet1.NextTask {
		t.Fatalf("fresh processes disagree: %q vs %q", packet1.NextTask, packet2.NextTask)
	}
}

// TestMT04CompletedCurrentBlockedR1NeverDispatches is the core negative
// control: a completed CURRENT plus a blocked R1 must never dispatch either.
// Repeating across restarts must not oscillate between queued objectives and
// must persist one explicit blocker that reloads unchanged.
func TestMT04CompletedCurrentBlockedR1NeverDispatches(t *testing.T) {
	root := t.TempDir()

	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 142

## CURRENT
Task: CURRENT-TASK

## Queued objectives
- R1 Deterministic task state and authority
- R2 OpenCode API adapter
`
	writeContextFixture(t, root, "CURRENT-TASK")
	// CURRENT itself is completed: it must never be dispatched as next.
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: COMPLETED\nPackage: V3-P001\n")
	// R1 is blocked; R2 has no concrete record (roadmap label only).
	mt04WriteTaskRecord(t, root, "R1", "# R1\nStatus: BLOCKED\nPackage: V3-P001\n")

	var firstBytes []byte
	for run := 1; run <= 3; run++ {
		runner := mt04FixtureRunner(t, root, stateContent)
		// Restarts resume the same registered attempt identity (MT16 writer
		// exclusion); the selector behavior under test is unchanged.
		packet, err := bootstrapWithRunner(context.Background(), mt04BootstrapConfig("mt04-attempt-1"), runner)
		if err != nil {
			t.Fatalf("run %d bootstrap failed: %v", run, err)
		}

		if packet.Status != "BLOCKED" {
			t.Fatalf("completed CURRENT status = %s", packet.Status)
		}
		// Neither the completed CURRENT nor the blocked R1 (nor the recordless
		// R2 label) may ever be dispatched.
		if packet.NextTask != "" {
			t.Fatalf("run %d dispatched %q; completed CURRENT plus blocked R1 must never dispatch", run, packet.NextTask)
		}
		if packet.PlanningAction == nil {
			t.Fatalf("run %d: exhausted selection must carry a persisted planning action or blocker", run)
		}
		if packet.PlanningAction.Kind != PlanningActionKindBlocker {
			t.Fatalf("run %d: expected explicit BLOCKER, got %q", run, packet.PlanningAction.Kind)
		}

		// The persisted record must reload unchanged across restarts.
		recordBytes, err := os.ReadFile(filepath.Join(root, ".cwal", "planning-action.json"))
		if err != nil {
			t.Fatalf("run %d: read planning action file: %v", run, err)
		}
		if run == 1 {
			firstBytes = recordBytes
		} else if string(recordBytes) != string(firstBytes) {
			t.Fatalf("run %d: planning action record changed across restarts (oscillation or regeneration):\n%s\nvs\n%s", run, recordBytes, firstBytes)
		}

		// The blocker must name every excluded queued objective with its
		// concrete blockers: R1 (blocked record) and R2 (recordless label).
		if len(packet.PlanningAction.Excluded) != 2 {
			t.Fatalf("run %d: expected R1 and R2 excluded, got %+v", run, packet.PlanningAction.Excluded)
		}
		if packet.PlanningAction.Excluded[0].TaskID != "R1" || packet.PlanningAction.Excluded[1].TaskID != "R2" {
			t.Fatalf("run %d: excluded list not deterministically sorted: %+v", run, packet.PlanningAction.Excluded)
		}
		found := false
		for _, b := range packet.PlanningAction.Excluded[0].Blockers {
			if b == "task is blocked" {
				found = true
			}
		}
		if !found {
			t.Fatalf("run %d: R1 blockers lack concrete reason: %+v", run, packet.PlanningAction.Excluded[0].Blockers)
		}
		found = false
		for _, b := range packet.PlanningAction.Excluded[1].Blockers {
			if b == "no concrete task record" {
				found = true
			}
		}
		if !found {
			t.Fatalf("run %d: R2 blockers lack concrete reason: %+v", run, packet.PlanningAction.Excluded[1].Blockers)
		}
	}
}

// TestMT04ExhaustionReloadUnchanged verifies the persisted exhaustion record is
// reloaded byte-identically by a fresh process and that no duplicate promotion
// or second record is produced.
func TestMT04ExhaustionReloadUnchanged(t *testing.T) {
	root := t.TempDir()

	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 142

## CURRENT
Task: CURRENT-TASK

## Queued objectives
- R1 Deterministic task state and authority
`
	writeContextFixture(t, root, "CURRENT-TASK")
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	// R1 exists but is deferred: exhaustion with a concrete blocker.
	mt04WriteTaskRecord(t, root, "R1", "# R1\nStatus: DEFERRED\nPackage: V3-P001\n")

	runner1 := mt04FixtureRunner(t, root, stateContent)
	packet1, err := bootstrapWithRunner(context.Background(), mt04BootstrapConfig("mt04-reload-1"), runner1)
	if err != nil {
		t.Fatalf("first bootstrap failed: %v", err)
	}
	if packet1.NextTask != "" || packet1.PlanningAction == nil {
		t.Fatalf("expected exhausted selection with persisted record, got next=%q action=%+v", packet1.NextTask, packet1.PlanningAction)
	}

	recordPath := filepath.Join(root, ".cwal", "planning-action.json")
	firstBytes, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("read planning action file: %v", err)
	}

	// Fresh process reloads the record unchanged (same attempt identity, MT16).
	runner2 := mt04FixtureRunner(t, root, stateContent)
	packet2, err := bootstrapWithRunner(context.Background(), mt04BootstrapConfig("mt04-reload-1"), runner2)
	if err != nil {
		t.Fatalf("second bootstrap failed: %v", err)
	}
	if packet2.PlanningAction == nil {
		t.Fatal("second process lost the persisted planning action")
	}
	if !packet2.PlanningAction.CreatedAt.Equal(packet1.PlanningAction.CreatedAt) {
		t.Fatalf("reloaded record regenerated timestamp: %v vs %v", packet2.PlanningAction.CreatedAt, packet1.PlanningAction.CreatedAt)
	}

	secondBytes, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatalf("read planning action file after reload: %v", err)
	}
	if string(secondBytes) != string(firstBytes) {
		t.Fatal("planning action record was rewritten on reload; expected unchanged persistence")
	}

	// Exactly one record exists: no duplicate promotion artifacts.
	entries, err := os.ReadDir(filepath.Join(root, ".cwal"))
	if err != nil {
		t.Fatalf("read .cwal store: %v", err)
	}
	recordCount := 0
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" || e.Name() == "planning-action.json" {
			recordCount++
		}
	}
	if recordCount != 1 {
		t.Fatalf("expected exactly one persisted record, found %d in .cwal", recordCount)
	}
}

// TestMT04EmptyQueuePersistsPlanningAction verifies that exhaustion with an
// empty queue persists a bounded planning action (not a blocker) and reloads
// it unchanged.
func TestMT04EmptyQueuePersistsPlanningAction(t *testing.T) {
	root := t.TempDir()

	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 142

## CURRENT
Task: CURRENT-TASK

## Queued objectives
Queue is not execution authority.
`
	writeContextFixture(t, root, "CURRENT-TASK")
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")

	runner := mt04FixtureRunner(t, root, stateContent)
	packet, err := bootstrapWithRunner(context.Background(), mt04BootstrapConfig("mt04-empty-1"), runner)
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}
	if packet.Status != "READY" {
		t.Fatalf("status=%q reason=%q", packet.Status, packet.Reason)
	}
	if packet.NextTask != "" {
		t.Fatalf("expected empty next task, got %q", packet.NextTask)
	}
	if packet.PlanningAction == nil || packet.PlanningAction.Kind != PlanningActionKindPlanning {
		t.Fatalf("expected persisted PLANNING_ACTION, got %+v", packet.PlanningAction)
	}

	// Reload unchanged in a fresh process (same attempt identity, MT16).
	runner2 := mt04FixtureRunner(t, root, stateContent)
	packet2, err := bootstrapWithRunner(context.Background(), mt04BootstrapConfig("mt04-empty-1"), runner2)
	if err != nil {
		t.Fatalf("second bootstrap failed: %v", err)
	}
	if packet2.PlanningAction == nil || !packet2.PlanningAction.CreatedAt.Equal(packet.PlanningAction.CreatedAt) {
		t.Fatalf("planning action not reloaded unchanged: %+v vs %+v", packet2.PlanningAction, packet.PlanningAction)
	}
}

// TestMT04SelectionFailureBlocksPacket verifies fail-closed behavior: a task
// record whose checked dependency resolves to an unreadable path (a directory)
// produces a selection error, and the packet must block instead of claiming an
// unvalidated next identity.
func TestMT04SelectionFailureBlocksPacket(t *testing.T) {
	root := t.TempDir()

	stateContent := `# Test State
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 142

## CURRENT
Task: CURRENT-TASK

## Queued objectives
- DEP-TASK Claims a checked dependency
`
	writeContextFixture(t, root, "CURRENT-TASK")
	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "DEP-TASK", "# Dep\nStatus: IN_PROGRESS\nPackage: V3-P001\n\n## Dependencies\n- [x] DIR-DEP\n")
	// The checked dependency resolves to a directory at the record path:
	// reading it fails with a non-existence error, which must fail closed.
	if err := os.MkdirAll(filepath.Join(root, "workflow", "v3", "tasks", "DIR-DEP.md"), 0o755); err != nil {
		t.Fatalf("create dependency directory: %v", err)
	}

	runner := mt04FixtureRunner(t, root, stateContent)
	packet, err := bootstrapWithRunner(context.Background(), mt04BootstrapConfig("mt04-fail-1"), runner)
	if err != nil {
		t.Fatalf("bootstrap returned error: %v", err)
	}
	if packet.Status != "BLOCKED" {
		t.Fatalf("expected BLOCKED on selection failure, got status=%q reason=%q", packet.Status, packet.Reason)
	}
	if packet.NextTask != "" {
		t.Fatalf("blocked packet must not carry a next task, got %q", packet.NextTask)
	}
}

// TestMT04ControllerUsesEligibleSelector verifies controller completion uses
// the MT03 selector: concrete records with promotion, status and priority are
// enforced, and selection fails closed without an anchored repository root.
func TestMT04ControllerUsesEligibleSelector(t *testing.T) {
	root := t.TempDir()

	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "R1", "# R1\nStatus: IN_PROGRESS\nPackage: V3-P001\nPriority: 2\n")
	mt04WriteTaskRecord(t, root, "R2", "# R2\nStatus: PROMOTED\nPackage: V3-P001\nPriority: 1\n")
	mt04WriteTaskRecord(t, root, "R3", "# R3\nStatus: BLOCKED\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "R4", "# R4\nStatus: COMPLETED\nPackage: V3-P001\n")

	newAdvancingController := func() *Controller {
		c := NewController("V3-P001")
		if err := c.Reconcile(); err != nil {
			t.Fatalf("reconcile: %v", err)
		}
		c.SetAuthority(AuthorityArmedAutonomous)
		if err := c.LoadCurrent("CURRENT-TASK"); err != nil {
			t.Fatalf("load current: %v", err)
		}
		if err := c.CheckAuthority(AuthorityArmedAutonomous); err != nil {
			t.Fatalf("check authority: %v", err)
		}
		if err := c.ExecuteMicrotask(); err != nil {
			t.Fatalf("execute microtask: %v", err)
		}
		return c
	}

	// Blocked and completed records are excluded even when queued; the highest
	// explicit priority wins regardless of queue order.
	c := newAdvancingController()
	c.SetRepositoryRoot(root)
	c.SetQueuedObjectives([]string{"R1", "R3", "R4", "R2"})
	next, err := c.SelectNextTask()
	if err != nil {
		t.Fatalf("select next task: %v", err)
	}
	if next != "R2" {
		t.Fatalf("controller selected %q, want R2 (priority 1; blocked/completed excluded)", next)
	}

	// Reordered input yields the same identity.
	c2 := newAdvancingController()
	c2.SetRepositoryRoot(root)
	c2.SetQueuedObjectives([]string{"R4", "R2", "R3", "R1"})
	next2, err := c2.SelectNextTask()
	if err != nil {
		t.Fatalf("select next task (reordered): %v", err)
	}
	if next2 != next {
		t.Fatalf("controller selection not order-invariant: %q vs %q", next2, next)
	}

	// Without an anchored repository root, candidates fail closed.
	c3 := newAdvancingController()
	c3.SetQueuedObjectives([]string{"R1"})
	if _, err := c3.SelectNextTask(); err == nil {
		t.Fatal("expected fail-closed error when repository root is not anchored")
	}

	// Without queued objectives, selection stays empty without a root.
	c4 := newAdvancingController()
	next4, err := c4.SelectNextTask()
	if err != nil || next4 != "" {
		t.Fatalf("expected empty selection without queue, got %q, err=%v", next4, err)
	}
}

// TestMT04ControllerResolveNextActionExhaustion verifies controller completion
// persistence: exhaustion persists an explicit blocker that a fresh controller
// reloads unchanged.
func TestMT04ControllerResolveNextActionExhaustion(t *testing.T) {
	root := t.TempDir()

	mt04WriteTaskRecord(t, root, "CURRENT-TASK", "# Current\nStatus: IN_PROGRESS\nPackage: V3-P001\n")
	mt04WriteTaskRecord(t, root, "R1", "# R1\nStatus: BLOCKED\nPackage: V3-P001\n")

	newAdvancingController := func() *Controller {
		c := NewController("V3-P001")
		if err := c.Reconcile(); err != nil {
			t.Fatalf("reconcile: %v", err)
		}
		c.SetAuthority(AuthorityArmedAutonomous)
		if err := c.LoadCurrent("CURRENT-TASK"); err != nil {
			t.Fatalf("load current: %v", err)
		}
		if err := c.CheckAuthority(AuthorityArmedAutonomous); err != nil {
			t.Fatalf("check authority: %v", err)
		}
		if err := c.ExecuteMicrotask(); err != nil {
			t.Fatalf("execute microtask: %v", err)
		}
		c.SetRepositoryRoot(root)
		c.SetQueuedObjectives([]string{"R1"})
		return c
	}

	c1 := newAdvancingController()
	next1, record1, err := c1.ResolveNextAction()
	if err != nil {
		t.Fatalf("resolve next action: %v", err)
	}
	if next1 != "" {
		t.Fatalf("blocked R1 must never dispatch, got %q", next1)
	}
	if record1 == nil || record1.Kind != PlanningActionKindBlocker {
		t.Fatalf("expected persisted BLOCKER record, got %+v", record1)
	}

	// A fresh controller reloads the same record unchanged.
	c2 := newAdvancingController()
	next2, record2, err := c2.ResolveNextAction()
	if err != nil {
		t.Fatalf("fresh resolve next action: %v", err)
	}
	if next2 != "" || record2 == nil {
		t.Fatalf("fresh controller lost exhaustion resolution: next=%q record=%+v", next2, record2)
	}
	if !record2.CreatedAt.Equal(record1.CreatedAt) {
		t.Fatalf("record regenerated across controllers: %v vs %v", record2.CreatedAt, record1.CreatedAt)
	}
}
