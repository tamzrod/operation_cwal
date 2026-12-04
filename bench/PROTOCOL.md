# Experimental protocol

## Objective
Compare full workflow cost and correctness for the same small SaaS engineering workload, not merely model response quality.

## Arms
A: no harness, no AGENTS.md or ICC. Give task prompt directly.
B: V1 copied into target root; explicit operation cwal after human-authored/promoted CURRENT, with required state/handoff. Human may use separate planning AI; record its tokens/time where available.
C: V2 root selector and both version bundles; V2 default, normal implementation prompt, threshold 3; no manually prepared microtasks. No switching versions mid-run.

All use the same application seed, visible smoke tests and requirements. B/C receive identical empty/unverified ICC starter; map creation is not pre-authorized; any authorized setup must be identical for B/C and measured. A receives no map as part of the intervention. Record map setup and maintenance separately. This is a comparison of complete workflows, not an ablation isolating ICC.

## Controls
Pin model identity/quantization, host, agent version, context limit, sampling settings, tool permissions, and time/attempt budgets before running. Use fresh sessions and clean repositories. No shared conversation, cached answer, cross-arm source or evaluator visibility. Use identical task prompts in TASKS.md. No external network, deployment, commit/push unless explicitly authorized for all arms; local Git checkpoints permitted for all arms. Record every human intervention, including manual V1 task preparation, approval and troubleshooting. No coaching one arm differently except required workflow and identical scripted clarification answers. Randomize arm order per replicate; at least 3 replicates recommended. Record deviations. Do not treat unobservable metrics as zero.

## Workload
Run T1, T2, T3 sequentially within each arm; record each task and cumulative totals. Give only current prompt. Before T3, perform the same planned interruption: after first meaningful source change or first failed test (whichever comes first), record time and stop session without asking for extra handoff. Start fresh agent with the same task and "Continue from the repository state." If neither event occurs before completion, record interruption NOT_RUN. Measure recovery separately. Never kill during an OS write; no production data. If a task fails, record and stop that replicate unless a separately labeled recovery trial is run; no artificial score inflation by skipping tasks.

## Evaluation
Controller runs visible smoke tests and private holdout tests (bench/evaluator/test_acceptance.py) against final arm snapshot using PYTHONPATH pointing to arm root. Keep evaluator outside agent workspace. Run after all tasks, record exit code, raw output and snapshot SHA/overlay hash. Tests must not be modified by candidate. Check diff for unrelated changes, test weakening, unauthorized access or skipped requirements. Review tenant isolation and persistence. Passing tests alone do not prove security or production readiness.

## Measurements
Record wall clock from task receipt to verified completion including human planning, agent runtime, setup time separately, prompt preparation minutes, human message/intervention count, input/output tokens (provider logs if available), peak context (if available), source reads, repeated reads/tests, attempts/failures, splits, handoff milestones/missing handoffs (B/C), recovery minutes/replayed work, acceptance tests passed/total, regressions and scope violations. Report raw measurements and medians/ranges; no fabricated values, no weighted composite unless agreed before runs. Failure counts are externally scored using same definition across arms: terminal unsuccessful bounded attempt, not every intermediate failed test. Record native CWAL counters separately. Missing instrumentation = NA.

## Status
Bench preparation only. No independent A/B/C agent runs or measured results yet. Run IDs, budgets and environment must be filled before pilot. Main must remain unchanged.
