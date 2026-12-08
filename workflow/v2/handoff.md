# V2 latest handoff
Package reference: ICC-RESEARCH-PILOT-001
Checkpoint reference: 8
Original intent / constraints: Universal repository-native ICC pilot. Owner intends separate OpenHands and OpenCode runs. Local-only except this owner-authorized maintenance commit/push.
Significant progress / verified findings: Maintenance source commit da846d2ad4271d20fd79e9c2c8014c14beaf9171 is pushed and verified on origin/proposal/icc-validation-and-utilization. It contains the three timestamp fixes, the bounded audit, value-free maintenance documentation, the sanitized ICC-P001-A1 archive, and fresh-session state. This checkpoint is a documentation-only delivery record.
Decisions and rationale: ICC-MAINT-001 closed PASS for instrument mechanics. ICC-P001 remains CURRENT with attempt A2 reserved for a fresh clean checkout and a new run ID. The maintenance checkout and its .local evidence must not be used for the blind trial. Smoke tests are instrument validation, not ICC effectiveness results.
Relevant ICC/source references / changed paths: research/icc/pilot.py (three lines), research/icc/MAINTENANCE.md, research/icc/README.md, workflow/v2/archive/ICC-MAINT-001.md, workflow/v2/archive/ICC-P001-A1/, workflow/v2/tasks/ICC-MAINT-001.md, workflow/v2/state.md, workflow/v2/handoff.md.
Test results / evidence / source and environment provenance: smoke-pass-20261208T031500Z init/initial/mutate/stale PASS exit 0; smoke-fail-20261208T031500Z intended FAIL exit 1 and corrected PASS exit 0; JSON/JSONL validation PASS for 7 records; smoke-iso-20261208T031500Z isolated stdlib-only flow PASS. Provenance: VERIFIED for checker records, OBSERVED for command exit codes.
Unresolved issues: None for maintenance delivery. The fresh pilot run is intentionally not executed in this session.
Next exact safe action: Stop this session. Start a fresh clean checkout of proposal/icc-validation-and-utilization, enter only `operation cwal`, and run ICC-P001 attempt A2 with a new run ID.
Observed Git HEAD / local overlay / last verified remote checkpoint: Maintenance source commit da846d2 verified on origin; working tree contains only this documentation checkpoint before its delivery commit; earlier remote checkpoint was 7b53261.
Latest unsuccessful attempt / reason / evidence: ICC-P001-A1 preserved in workflow/v2/archive/ICC-P001-A1/ and local .local/; not resumed.
Split decision / parent-child references / preserved progress: No split. ICC-MAINT-001 archived PASS; ICC-P001 attempt A2 is CURRENT.
Failure threshold / retry-or-split decision / rationale: Package count 1; ICC-P001 count 1 (A1); ICC-MAINT-001 count 0; threshold 3. A2 is justified by the verified instrument correction.
