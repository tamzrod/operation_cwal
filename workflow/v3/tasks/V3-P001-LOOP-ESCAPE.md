# LD01 — Tool-loop diagnostic and bounded escape

Package: V3-P001

Owner-directed supplemental work order authorized at CP178. V3-ROAD-001 remains at 13/26; U14 is next after LD01. This is not an extension of the frozen adoption contract and is not evidence of CP163 acceptance.

## Objective

Determine why a managed worker can keep issuing tool calls without meaningful progress, and ensure a deterministic, bounded escape on the actual supervisory path used for CWAL. No checkpoint alone proves a loop. The latest published CP177 is from 09:51 PHT on 17 December; the local process outcome is UNKNOWN.

## Work order

1. After normal local preflight, confirm the actual Night Shift launcher, worker/session identity, and whether it runs the Go watchdog or invokes OpenCode directly. Read only the attributable local manager/session diagnostic evidence if available; collect at most three bounded read-only observations (at least two if comparing progress), each with timeout. Capture timestamps, session/attempt ID, last meaningful progress, repeated normalized tool/action and result fingerprints, state/HEAD/worktree change indicator, watchdog detection and exit/ack state. Do not dump raw prompts, secrets or full exports into Git. Distinguish productive long-running commands, intentional cooldown/idle, stalled requests, repeated identical requests, short cyclic sequences, manager unavailable and unknown telemetry.
2. Trace existing `runtime/v3/watchdog.go` (cycle/no-progress detection, ingestion/activity fingerprints), `runtime/v3/watchdog_interrupt_integration.go` (typed detection and managed interruption), and `runtime/v3/cmd/cwal-runtime/main.go` (executeMicrotask/monitor/outcome), reading only the relevant symbols. Reuse existing adapter, controller, ownership, bounded retry and fake runner controls. A bare OpenCode launch may bypass the candidate Go watchdog; verify, do not assume. No speculative rewrites, duplicate watchdog or live router/Node-RED edits.
3. Reproduce the failing case with captured redacted fixture evidence or deterministic fake exports/calls. Implement only the minimal checker/escape on the proven in-repository execution boundary. Detect three identical completed requests/results without semantic progress and repeated short cycles (e.g. ABAB and ABCABC, no progress); guard against mistaking a reused export, changed timestamps, legitimate polling, novel evidence, or an ongoing bounded command for a repeated tool call. Use bounded timeout for stuck/failed telemetry; unknown is not success. Reuse existing thresholds when appropriate; justify adjustments and test them. Ensure one terminal typed diagnostic per detection, no repeated diagnostic loop.
4. Escape contract: stop the repeated action; persist a small diagnostic (cause, evidence fingerprints, last safe checkpoint, attempt and recommended distinct recovery action). For an owned managed session, use the existing verified native interrupt boundary only under the governing supervisor; require ack plus authoritative inactive confirmation before reporting INTERRUPTED or allowing the owner-managed launcher to select a fresh session. Never auto-launch a child or interfere with unrelated sessions. Failure, missing/ambiguous ownership, unavailable telemetry or failed ack/inactivity blocks safely. Never treat interruption as task success or publish unverified work. Preserve dirty overlay and all counters; no force/reset. If actual Night Shift control lives outside this repo or is not observable, record its exact boundary and a minimal integration requirement, and stop with a concrete blocker instead of pretending candidate-only changes fix the live launcher.
5. Controls: deterministic exact repeat, AB/ABC short cycle, normalized repeat with noisy timestamps, duplicate/stale export not counted as new completed tool, progress resets detection, expected idle/long bounded command negative controls, hung monitor/request timeout, one diagnostic/interrupt at most, refusal for unmanaged or failed ack/still active, no advancement on interruption and bounded fresh-context handoff. Run relevant existing and new focused tests, full Go suite, vet and race separately; record real exits. Use fixture/fake processes, not live trials. If no defect reproduced, require affirmative escape-path evidence before success; otherwise mark BLOCKED with the missing observation. One bounded diagnostic pass; do not spend the whole context looping on diagnosis.

## Worker self-check

While executing any CWAL unit: on three repetitions of the same tool request/result with no new evidence or two repeats of a short sequence, do not call those tools again. Make one different, bounded diagnostic check of the specific blocker. If unresolved, save concise diagnostic and yield with the last verified checkpoint and exact recovery action. Model self-check is a fallback, not a replacement for independent monitoring.

## LD01-ATTEMPT-1 findings and evidence (2026-12-18)

### Launcher/monitor path trace (work order step 1)

Bounded read-only observations, each with timeout; no raw prompts, secrets or full exports captured:

1. Host process/cron/timer scan: no Night Shift launcher process, crontab entry or systemd timer exists. The only relevant running processes are the owner-managed `opencode serve` session and unrelated system daemons. No cwal-runtime or watchdog process is running.
2. Local manager/session diagnostic artifacts: no cwal/night-shift journal, log or lease files exist in the repository or the OpenCode data directory (~/.local/share/opencode).
3. Night Shift artifacts: /home/sysadmin/cwal-night-shift.pid (pid 2999309) and /home/sysadmin/.cwal-night-shift.lock (empty), both last modified 2026-12-16 19:20:54 +0800; the pid is not running. No script under the home directory references these artifacts.

Conclusion: the actual Night Shift control lives outside this repository and is not observable on this host. The only supervisory path observable in-repository is the candidate Go runtime: cmd/cwal-runtime executeMicrotask → Watchdog.MonitorSessionWithInterruption → InterruptOnLoopDetection (managed-session only, native interrupt with acknowledgement plus authoritative inactive confirmation) → OutcomeInterrupted, which fails closed and never advances.

### Reproduced defect (work order step 3)

A deterministic checker blind spot was reproduced through the production ingestion path (fake command runner, pinned v2.2.5 schema fixtures):

- ABAB and ABCABC alternating cycles of completed tool calls with identical results were NOT detected. DetectExactCycle and DetectNormalizedRepetition only see consecutive repeats; DetectTenCommandCycle requires 20+ events and matches only length-10 cycles; and because each iteration ingests new completed events, RecordProgress() fires on every poll so the no-progress threshold is never reached. A managed worker can therefore keep issuing tool calls without meaningful progress indefinitely.
- Red evidence: TestShortCycleABABThroughProductionPath and TestShortCycleABCABCThroughProductionPath failed with "expected LoopDetectionError ... got <nil>" before the correction.

### Minimal correction (in-repo boundary)

- CycleDetector.DetectShortCycle: two consecutive equal-length halves (k=2..9) compared by tool name, normalized input (timestamp-like fields ignored) and identical output. Identical outputs across both halves are the no-progress signal; changing results (legitimate polling or advancing work) are not flagged. Evidence slices are copied into a fresh slice so detection never corrupts live history.
- Wired into monitorSessionWithExport as typed detection "short_cycle" (LoopDetectionError), flowing through the existing verified escape: one terminal diagnostic per detection → managed-only interrupt with ack plus inactive confirmation → INTERRUPTED outcome, never success, no advancement. Unmanaged sessions, failed ack or still-active sessions block safely via the existing integration.
- No new persistence mechanism was invented; the detection cause and evidence ride in the typed error and are logged by the runtime's fail-closed path.

### Verification (real exits)

- Focused short-cycle tests (new, watchdog_short_cycle_test.go): EXIT 0 — red before correction, green after.
- Existing watchdog/cycle/interrupt/loop/no-progress/ingest tests: EXIT 0.
- Full Go suite (go test ./... -count=1): EXIT 0.
- go vet ./...: EXIT 0.
- go test -race ./... -count=1: EXIT 0.

Control coverage: deterministic exact repeat (existing), AB/ABC short cycle (detected), normalized repeat with noisy timestamps (detected), duplicate/stale export not double-counted (dedup verified), progress resets detection (novel intervening evidence), productive non-cyclic work negative control, changing-output polling negative control, one interrupt at most (call count asserted), refusal for unmanaged session, interruption never treated as success.

### Concrete blocker (work order step 4)

The actual Night Shift launcher control lives outside this repository and is not observable on this host (stale pid/lock artifacts only; no process, cron, timer or script). Per the work order, candidate-only changes must not be presented as fixing the live launcher.

Minimal integration requirement for full LD01 closure:

1. The Night Shift launcher must either run the Go watchdog supervisory path (cwal-runtime executeMicrotask with MonitorSessionWithInterruption) or expose its own loop-detection/escape contract for equivalence review.
2. The launcher must record attributable session/attempt identity and terminal exit/ack state so escape outcomes are observable and verifiable.
3. Owner-managed fresh-session selection must consume the INTERRUPTED outcome (never success) before selecting a fresh session.

Status: BLOCKED on live-launcher escape verification; the in-repo checker defect is reproduced, corrected and verified. Counters preserved; no failure increment for an incomplete attempt; U14 not advanced.

## Resolution (owner decision, 2026-12-18)

Owner switched to manual mode and reported Night Shift off ("switched to manual mode night shift is now off. then continue naturally"). Per CP180 next action option (a), this is accepted as LD01 resolution: the verified in-repo short-cycle correction plus the recorded external-launcher boundary and minimal integration requirement stand as the LD01 outcome; the live Night Shift launcher is deactivated, so live-launcher escape verification no longer gates advancement. LD01-ATTEMPT-1 remains blocked-not-failed (no counter increment). CURRENT restored to V3-P001-PRODUCTION-PATH-INTEGRATION; U14-ATTEMPT-1 resumed per CP179.

## Completion and continuation

20K project context target, warning 16K; separate accounting; no new context expansion to chase a missing log. Use the existing LD01 registration in state and confirm local ownership before mutation. Publish a scoped checkpoint only with verified evidence, remote equality and clean tree. On success restore original production-path CURRENT at U14; CP179 located the existing U14-ATTEMPT-1 registration. Resume that identity in fresh context using the CP179 recovery instructions. On blocker preserve evidence and stop, not advance. CP163 production hold, plan revision, all 26 units, independent U24–U26 and failure accounting stay untouched.

Original U14 next action at immutable CP177:

> On fresh owner-managed session via operation cwal, verify local repository, branch, trusted upstream, single writer and clean checkout; fetch once and fast-forward only clean strictly behind. Preserve dirty work and stop for reconciliation if needed. Execute registered U14 (join rendered outputs to frozen tree; construct transition from pre-advance key and next checkpoint; persist PENDING before first workflow output; remove later reconstruction of intent) using exact current task record and bounded PLAN work-order row and source catalogue at the approved revision. Controls: fault first persistence leaves workflow unchanged; kill after first file preserves intent; C/D mutations cannot replace expected inputs; clean MT21 path remains usable. Run focused/full/vet/race, publish scoped checkpoint and verify remote SHA and clean local tree. Promote U15 only on verified completion; resume via fresh context. No live trial or router change.
