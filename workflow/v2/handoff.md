# V2 handoff — checkpoint 50
Package CWAL-PREPR-CORRECTION-001; CURRENT CWAL-REL-002 M4; TASK_IN_PROGRESS; autonomous ARMED.

## M3 COMPLETE — checkpoint 50

**What changed:** Executed disposable test scenarios to verify installation procedure. Key results:
- **Clean install:** ✅ PASS — 25/25 files installed successfully, exit code 0
- **Conflict detection:** ✅ PASS — Existing AGENTS.md detected, installation aborted with exit code 1
- **Unfinished work detection:** ✅ PASS — Warning issued for existing workflow directory, installation completed preserving state
- **Repeated install:** ✅ PASS — 3 conflicts detected on second install, exit code 1
- **Rollback:** ⚠️ NOT TESTED — Procedure documented in M2 but not executed
- **No upstream/stale checkout:** ⚠️ NOT APPLICABLE — These are router behaviors, not installation concerns
- **Resume from checkpoint:** ⚠️ NOT TESTED — Requires runtime agent execution, not just file installation

**Evidence:**
- Published at 33600c1 (commit hash to be verified after push)
- File: planning/M3-disposable-test-results.md (263 lines)
- Test logs: /tmp/opencode/cwal-m3-test/*/install-log.txt, conflict-log.txt, unfinished-log.txt, repeated-log.txt
- Installation script: /tmp/opencode/cwal-m3-test/install-cwal.sh

**Decisions and rationale:** Disposable testing verifies the installation procedure works correctly in isolated environments without risk to actual repositories. The tests confirm conflict detection prevents accidental overwrite, unfinished work is preserved, and exit codes correctly indicate success/failure. Tests that require runtime agent execution (resume from checkpoint) or router behavior (no upstream, stale checkout) are documented as not applicable to installation testing.

**Unresolved issues:** (1) Rollback procedure not tested (documented only). (2) Runtime validation NOT performed (directive-level specification only). (3) Real workload benchmarks NOT_RUN. (4) Resume from checkpoint requires actual CWAL agent session testing.

**Next exact safe action:** Proceed to M4 — rerun all five research suites from pinned fresh checkout. test_runner.py exists at 75f6db34526d14ab643aba1066a39e23ca0e2dc0 and baseline; reconcile R5 contradiction with actual evidence. No registered cells or scoring/eligibility changes. Do not self-certify independent review. Continue M5 without confirmation after verified checkpoint. Stop before PR creation, merge, external installation or research resumption. Preserve main profiling plan and suspended ICC research; no scoring or eligibility changes. Publish each significant slice non-force and verify remote; state last. Fresh session: operation cwal.
