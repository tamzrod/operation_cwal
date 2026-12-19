# Verification and transition integration
Package: V3-P001

Objective: wire existing verification/transition helpers into actual controller/bootstrap execution with deterministic next-task selection.

Acceptance:
- VerificationTransitionRegistry integrated into controller execution path
- CheckpointTransition helpers integrated into bootstrap/controller execution
- Deterministic next-task selection implemented and tested
- All tests pass with actual exit status, no masking pipelines
- Preserve independent adoption gates; no live sessions, child launches, V2 edits, or self-certification

Register this development attempt in state before source edits. Add focused deterministic tests first, then run relevant suite/race/vet with actual exit status. Publish scoped code/state/checkpoint/evidence together; verify exact remote and clean tree once.