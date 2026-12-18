package main

// U22 — integrated test run and evidence only (V3-ROAD-001, PLAN work-order
// row 22; contract rows R2,4,5,6,7,8,9; approved plan revision
// 41937210d284dafb3409e33a8473c137321fdccc). Test harness only: no production
// implementation edits.
//
// This file chains the U02–U04 A–F scenarios with their post-fix event
// barriers and the U20–U21 restart controls into one integrated witness run
// against the unmodified production binary, then records six paired red/green
// observations: each finding's archived red baseline (CP166/CP167/CP168) is
// cited next to a fresh green observation produced in this run. Every green
// observation below is driven through the real executable path
// (mt11BuildCLI + exec of the production CLI) or the documented production
// API probe for finding E — no helper-only closure: no green observation is
// closed by test-local reimplementation of production logic.
//
// Red baselines are historical witnesses archived at CP166 (A/B), CP167 (C/D)
// and CP168 (E/F); they are cited, not re-executed against the pinned CP163
// runtime, because the current tree carries the named corrections. The
// equivalent-boundary rule applies: a vanished hook is a test failure until
// the equivalent boundary is demonstrated, and each green control below
// demonstrates its finding's corrected boundary explicitly.

import "testing"

// u22Pair is one finding's red/green witness pair.
type u22Pair struct {
	finding string
	red     string // archived red baseline observation (evidence citation)
	green   []func(*testing.T)
}

// TestU22IntegratedRedGreenPairs runs the six A–F scenario pairs as one
// integrated witness run. Each subtest logs the archived red baseline and then
// executes the named corrected controls with their post-fix event barriers:
// A/B use the U02 distinct-writer FIFO release barrier and held-first-export
// barrier; C/D use the U03 sealed-manifest boundary on fresh fixtures; E/F use
// the U04 publication-store claim race and push/ls-remote kill recovery.
func TestU22IntegratedRedGreenPairs(t *testing.T) {
	pairs := []u22Pair{
		{
			finding: "A",
			red:     "CP166 red baseline: twelve distinct writers alternating root/nested cwd released together at a common FIFO on the real git rev-parse HEAD; baseline admitted three in one run (finding A, R2/R8).",
			green: []func(*testing.T){
				TestU02A_DistinctWriterReleaseBarrierRedBaseline,
				TestU02A_SerialSameAndConflictingIdentityControls,
			},
		},
		{
			finding: "B",
			red:     "CP166 red baseline: two worker markers, two managed edits, both invocations reached Phase 4, exits 1 and 0, zero forbidden calls (finding B, R2/R9).",
			green: []func(*testing.T){
				TestU02BHeldFirstExportDuplicateExecutionRedBaseline,
			},
		},
		{
			finding: "C",
			red:     "CP167 red baseline: late implementation marker appended after preparation was published in committed impl.go and consumed next-task:MT14-SUCCESSOR — manifest hashed fresh content after scope comparison (finding C, R4/R5).",
			green: []func(*testing.T){
				TestU03CFindEarlyDriftRejection,
				TestU03CLateEditPublishedRedBaseline,
			},
		},
		{
			finding: "D",
			red:     "CP167 red baseline: prepared checkpoint replaced with \"Exit: 42\" before manifest capture was published and consumed — prepared checkpoint accepted on nonemptiness alone, evidence lost (finding D, R5/R9).",
			green: []func(*testing.T){
				TestU03DReplacedCheckpointPublishedRedBaseline,
				TestU03CleanControlNormalPublication,
			},
		},
		{
			finding: "E",
			red:     "CP168 red baseline: eight independent consumers released together against one PUBLISHED record archived exits [1 1 1 1 0 1 0 1] with two successes and duplicate consumption acknowledgements (review baseline [0,1,1,1,1,1,0,1]) — read/check/overwrite separate, shared temporary filename (finding E, R7).",
			green: []func(*testing.T){
				TestU04EDuplicateConsumptionBarrierGreenControl,
				TestU04ESerialReplayRejectionControl,
			},
		},
		{
			finding: "F",
			red:     "CP168 red baseline: repeated MT21 push and ls-remote kills left records retaining phase COMMITTED, empty remote_sha and consumed_action next-task:MT14-SUCCESSOR across restarts despite remote equal to HEAD; a single consumer against a PENDING blank record was accepted instead of rejected (finding F, R6/R7).",
			green: []func(*testing.T){
				TestU04FPushKillRecoveryRecordsPublishedBoundary,
				TestU04FLsRemoteKillRecoveryRecordsPublishedBoundary,
				TestU04FPendingConsumptionRejectedGreenControl,
			},
		},
	}

	for _, pair := range pairs {
		t.Run(pair.finding, func(t *testing.T) {
			t.Logf("U22 %s RED (archived): %s", pair.finding, pair.red)
			for _, control := range pair.green {
				control(t)
			}
			t.Logf("U22 %s GREEN: corrected boundary demonstrated in this integrated run through the production executable path; red baseline preserved as archived evidence above.", pair.finding)
		})
	}
}

// TestU22RestartControlsIntegrated chains the U20–U21 paired-restart process
// controls into the same integrated witness run: PLAN lines 48–50 through
// unvalidated commit (U20) and lines 51–53 from durable COMMITTED through
// claim plus external faults with the remote query distinguished before and
// after push (U21). Each cut interrupts one armed invocation at a durable
// boundary on a fresh fixture and runs paired fresh-process restarts.
func TestU22RestartControlsIntegrated(t *testing.T) {
	t.Run("lines48to50", TestU20RestartPairedCoversLines48To50)
	t.Run("lines51to53", TestU21RestartPairedCoversLines51To53)
}

// TestU22NormalExecutableAndPacketControl is the required normal control: the
// unmodified production executable reaches Phase 4 with clean success and no
// forbidden calls (MT21 process control), and the bootstrap READY packet
// control passes. The deliberate fake sentinel remains detected by the guard
// instrumentation, so a passing normal run cannot mask a forbidden invocation.
func TestU22NormalExecutableAndPacketControl(t *testing.T) {
	t.Run("normal-executable", TestMT21Process)
	t.Run("ready-packet", TestBootstrapIntegrationReady)
}