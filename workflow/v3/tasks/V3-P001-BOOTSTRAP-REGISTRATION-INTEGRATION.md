# Bootstrap attempt registration and transition integration
Package: V3-P001

Objective: implement mandatory attempt identity registration on armed bootstrap execution, including handling of missing/partial identities, baseline lookup failure and replay scenarios. Then wire existing verification/transition helpers into actual controller/bootstrap execution with deterministic next-task selection.

Acceptance: 
- Bootstrap requires valid AttemptID and WriterID for ARMED_AUTONOMOUS authority; missing or partial identities block with explicit error
- Baseline SHA lookup failure blocks bootstrap (no silent fallback to empty string)
- Replay of same attempt identity is idempotent; conflicting identity fails closed
- Existing verification/transition helpers integrated into controller execution path
- Deterministic next-task selection implemented and tested
- All tests pass with actual exit status, no masking pipelines
- Preserve independent adoption gates; no live sessions, child launches, V2 edits, or self-certification

Register this development attempt in state before source edits. Add focused deterministic tests first, then run relevant suite/race/vet with actual exit status. Publish scoped code/state/checkpoint/evidence together; verify exact remote and clean tree once.