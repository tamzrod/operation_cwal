# V2 latest handoff
Package reference: ICC-RESEARCH-PILOT-001
Checkpoint reference: 1
Original intent / constraints: Universal repository-native ICC pilot. Owner intends separate OpenHands and OpenCode runs. No mandatory harness or model integrations.
Significant progress / verified findings: Existing V2 router requires an authorized CURRENT; study branch previously held design only. Package and local fixture instrument prepared. Runtime tests NOT_RUN at preparation.
Decisions and rationale: Single-session pilot first; matched comparisons require independent fresh sessions. Deterministic fixture checker plus separately labeled agent observations; optional telemetry unavailable is not zero.
Relevant ICC/source references / changed paths: research/icc/README.md, PROTOCOL.md, DATA-SCHEMA.md, pilot.py; workflow/v2/tasks/ICC-P001.md. Root ICC starter has no verified baseline and must not be bootstrapped.
Test results / evidence / source and environment provenance: NOT_RUN; original proposal head 4dfeee06555253169e9af3fedc4fff53fc331454. Actual checkout and host capabilities to be reconciled on activation.
Unresolved issues: Python/Git availability, host instruction discovery, tool/metric availability, pilot results.
Next exact safe action: On operation cwal activation reconcile actual repository/branch/overlay and both version states, read CURRENT, discover capabilities, assign unique attempt/run ID, checkpoint, initialize pilot fixture.
Observed Git HEAD / local overlay / last verified remote checkpoint: Preparation parent above; actual new commit and local overlay must be observed by executing agent, not assumed.
Latest unsuccessful attempt / reason / evidence: NONE
Split decision / parent-child references / preserved progress: NONE
Failure threshold / retry-or-split decision / rationale: DEFAULT 3
