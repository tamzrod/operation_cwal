# V2 latest handoff
Package reference: ICC-RESEARCH-PILOT-001
Checkpoint reference: 10
Original intent / constraints: Universal repository-native ICC pilot. Owner intends separate OpenHands and OpenCode runs. Local-only except this owner-authorized maintenance commit/push.
Significant progress / verified findings: ICC-P001 attempt A2 completed successfully in fresh checkout. Both initial and stale stages PASS with VERIFIED provenance. Initial stage: retry=3 timeout=17 from fixture nodes. Stale stage: retry=7 timeout=17 after controlled mutation, demonstrating source fallback for transport node and reuse of unaffected storage node.
Decisions and rationale: ICC-P001 A2 executed in clean checkout with new run ID as required. Navigation followed ICC index to relevant nodes. After mutation, manifest.json mapped sources to nodes, git diff identified changed files, source fallback used for stale transport node, unaffected storage node reused. Both checker stages PASS.
Relevant ICC/source references / changed paths: research/icc/.local/ICC-P001-A2/ (observations.json, checks.jsonl, fixture/), workflow/v2/state.md, workflow/v2/handoff.md.
Test results / evidence / source and environment provenance: Initial check PASS exit 0 (VERIFIED); stale check PASS exit 0 (VERIFIED). Python 3.14.4, Git 2.53.0. Evidence at research/icc/.local/ICC-P001-A2/.
Unresolved issues: None. Pilot collection acceptance met.
Next exact safe action: Stop this session. Independent review and fresh-session comparative design remain future authorized work.
Observed Git HEAD / local overlay / last verified remote checkpoint: Fixture HEAD 8372c87c5b612cca6a957c6a6d2e906e8a0640fd; outer repository HEAD 197a7470f63ab5a1e533397e7aac8d6578713193 on proposal/icc-validation-and-utilization.
Latest unsuccessful attempt / reason / evidence: ICC-P001-A1 preserved in workflow/v2/archive/ICC-P001-A1/; not resumed.
Split decision / parent-child references / preserved progress: No split. ICC-P001 A2 completed WORK_PACKAGE_READY.
Failure threshold / retry-or-split decision / rationale: Package count 1; ICC-P001 count 1 (A1); ICC-MAINT-001 count 0; threshold 3. A2 completed successfully.
