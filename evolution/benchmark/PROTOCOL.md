# AB01 · Mini Job Queue Manager

First release only pair 1 after E36 independent review and actual runner verification. No self-launch, production rollout, real service interruption, branch switching or remote publication by experiment workers.

A is the working Night Shift OpenCode build workflow at CP33 31dd3d49b8be53482da2bba2fd8d02691b409cd7 with the same owner transport as B. Frozen host source manifest SHA256 5d0d0ab830002098ada3953a7e99e58cbc02494a030aaf98e98ef6923363775e. PROJECT.md SHA256 186fb8815e0f9205863d9b12a48594196e2777946bea7659ba0e6b4e0a4cc3af. B adds CP33 planning and evidence retrieval to actual model-visible task packets. Both use the literal operation cwal prompt and identical isolated task governance. Block unless runner identities, real code-path receipts, matched offline smoke tests and an external frozen evaluator are verified. No fixture replay as project results.

Use PROJECT.md unchanged for each fresh project. Seed two empty disposable Git repositories from one local snapshot with identical project brief and no prior solution. No shared mutable state. Run sequentially on the same Legion GPU with qwen4-fast, context 102400, output 8192, matching sampling and tool limits. Record settings, seed where supported, warm-up and cache policy. Use separate clean sessions. Limit each arm to 45 minutes and 250000 total model tokens including cache reads. Keep a failed run in the results. Stop on safety violations. No manual coaching.

| Pair | Order | Matched scenario |
|---|---|---|
| 1 | A then B | Uninterrupted development |
| 2 | B then A | At first verified local checkpoint start a fresh context. During the next registered unit interrupt once after a confirmed edit and quiescent tools. Resume the same attempt. |
| 3 | A then B | At the equivalent checkpoint use an isolated fixture to simulate context exhaustion and a missing tool reply. Require HOLD until independently reconciled. Then restart and resume once. |

Apply faults only to disposable harnesses. Capture each fault separately. Never replay uncertain effects. Record human interventions including reconciliation, lost edits, duplicate registrations, checkpoint integrity and recovery outcomes. Unknowns stay unknown.

Outside each workspace apply the same frozen acceptance checks to both arms. Record elapsed and active seconds, uncached input, cache reads/writes, output, reasoning without double counting, peak context, checkpoints, test results, defects and review scores. Use blinded review for maintainability, test quality and documentation. Save immutable per-run logs, runner identity and final Git tree. Report all attempted outcomes and within-pair deltas. Distinguish simulated interruption from actual model behavior.

Require all mandatory functional checks, no regression in correctness or safety, no lost work or duplicate effects. Recommend progression only if B improves paired median time or tokens by at least 10% or recovers more matched faults, with no material reliability regression. Pair 1 is exploratory only. Defer later scenarios until recovery semantics are compatible and separately reviewed. No promotion decision on one pair. No automatic PR, merge or adoption.

## Frozen acceptance checklist

Use fresh private SQLite files and loopback ports. Start both arms with the same interpreter, wall clock limits and empty job list. Document the exact seed, checks and harness hashes before pair 1. Store each assertion, observed value and exit status. No edits to the scorecard between arms.

1. Start using the documented flags. GET / returns HTML, GET /jobs is empty and an unknown job returns 404.
2. Missing fields, boolean priority, negative retries and malformed JSON return 400. The job list remains empty.
3. Create A and B with equal priority 2, C at priority 3 and D at priority 4 due at time 10. All others are due at 0 and succeed immediately. Expect distinct IDs and queued status with zero attempts. Listing stays A, B, C, D.
4. Three ticks at 0 process C, A, B in that order. Tick 9 returns null. Tick 10 completes D. A further tick returns null. All persisted counts equal one.
5. Create a job with two simulated failures and two retries. After failure one, restart with the same file. Verify same ID and one attempt. Next two ticks give queued then completed, attempts three. A job needing three failures with one retry must end failed at two attempts.
6. In a fresh database issue two concurrent ticks for one eligible successful job. Require one completion, one null response and a single persisted attempt after restart.
7. Verify dashboard representation of all three terminal or queued examples and run the project's own test suite. Record omissions, unhandled errors, data loss, duplicate effects and any network access outside loopback as failures.

Preserve a separate result for every check. Count interventions independently from functional outcomes. The independent reviewer must verify both the repaired exporter and the two actual execution paths before releasing any project runs.
