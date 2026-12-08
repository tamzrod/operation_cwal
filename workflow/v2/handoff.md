# V2 latest handoff
Package reference: ICC-RESEARCH-PILOT-001
Checkpoint reference: 7
Original intent / constraints: Universal repository-native ICC pilot. Owner intends separate OpenHands and OpenCode runs. Local-only except this owner-authorized maintenance commit/push.
Significant progress / verified findings: ICC-MAINT-001 complete and archived PASS. Three timestamp defects fixed; bounded audit clean; instrument smoke tests PASS; JSON/JSONL validation PASS; isolated stdlib-only flow PASS. Failed ICC-P001-A1 run preserved locally and in sanitized archive. Fresh-session state restored to ICC-P001 attempt A2 with historical counters intact.
Decisions and rationale: Maintenance closes as PASS because instrument mechanics are verified, not because ICC effectiveness was tested. ICC-P001 remains the authorized fresh-session CURRENT; attempt A2 must use a new run ID in a clean checkout. This maintenance checkout and its .local evidence are excluded from the blind trial.
Relevant ICC/source references / changed paths: research/icc/pilot.py (three lines), research/icc/MAINTENANCE.md (new), research/icc/README.md (pointer), workflow/v2/archive/ICC-MAINT-001.md, workflow/v2/archive/ICC-P001-A1/, workflow/v2/tasks/ICC-MAINT-001.md, workflow/v2/state.md, workflow/v2/handoff.md.
Test results / evidence / source and environment provenance: smoke-pass-20261208T031500Z init/initial/mutate/stale PASS exit 0; smoke-fail-20261208T031500Z FAIL exit 1 and corrected PASS exit 0; JSON/JSONL 7 records PASS; smoke-iso-20261208T031500Z isolated flow PASS. Provenance: VERIFIED for checker records, OBSERVED for command exit codes. Smoke tests are instrument validation only.
Unresolved issues: Commit and push to proposal/icc-validation-and-utilization, then verify remote SHA. Fresh pilot run itself is intentionally not executed here.
Next exact safe action: Stage the maintenance changes, commit with the required co-author trailer, push non-force to proposal/icc-validation-and-utilization, and verify the remote SHA with git ls-remote.
Observed Git HEAD / local overlay / last verified remote checkpoint: HEAD 7b53261; overlay research/icc/pilot.py, research/icc/MAINTENANCE.md, research/icc/README.md, workflow/v2/*; remote 7b53261.
Latest unsuccessful attempt / reason / evidence: ICC-P001-A1 preserved; maintenance has no failed attempts.
Split decision / parent-child references / preserved progress: No split. ICC-MAINT-001 archived PASS; ICC-P001 attempt A2 queued as CURRENT.
Failure threshold / retry-or-split decision / rationale: Package count 1; ICC-P001 count 1 (A1); ICC-MAINT-001 count 0; threshold 3. A2 is justified by the completed instrument correction.
