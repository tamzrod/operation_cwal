# V2 handoff — checkpoint 49
Package CWAL-PREPR-CORRECTION-001; CURRENT CWAL-REL-002 M3; TASK_IN_PROGRESS; autonomous ARMED.

## M2 COMPLETE — checkpoint 49

**What changed:** Corrected manifest enumeration and documented safe installation/upgrade procedure. Key changes:
- **Manifest count corrected:** R3 claimed "25 total" but listed 26 files. After M1 canonicalization, removed `ROUTER-GENERALIZED.md` from required files (now redundant since ROUTER.md is canonical). Final count: 25 files.
- **Source revision pinning:** Documented procedure to record exact source commit before installation
- **Conflict detection:** Comprehensive pre-write conflict detection for all 25 required files
- **Non-destructive installation:** Backup preservation for existing AGENTS.md, workflow state, and unfinished work
- **Rollback procedure:** Removes only installation-owned changes, restores backups
- **Upgrade procedure:** Preserves workflow state, no implicit migration
- **Test scenarios:** Clean install, existing project with AGENTS.md, unfinished work detection, repeated install, rollback

**Evidence:**
- Published at e9eb240 (commit hash to be verified after push)
- File: planning/M2-manifest-correction.md (374 lines)
- Manifest verification: 26 files listed → corrected to 25 (removed ROUTER-GENERALIZED.md)

**Decisions and rationale:** The manifest correction removes the redundant ROUTER-GENERALIZED.md file after M1 made ROUTER.md canonical. The safe installation procedure prioritizes preserving existing project state over automatic overwrite, respecting the principle that target project safety overrides defaults. Conflict detection before writes prevents accidental data loss. Rollback procedures ensure only installation-owned changes are removed, preserving user work.

**Unresolved issues:** (1) Manual procedure only — no automated installer script. (2) Runtime validation NOT performed (directive-level specification only). (3) Real workload benchmarks NOT_RUN. (4) Conflict resolution requires manual merge for AGENTS.md.

**Next exact safe action:** Proceed to M3 — actually execute disposable clean install, existing project/conflict, upgrade, repeated install, rollback, no upstream, stale checkout and resume tests. Record commands, exit codes and evidence; distinguish directive checks from actual agent execution; report unavailable runtime honestly. Continue M4–M5 without confirmation after verified checkpoints. No implementation or tests performed at enrollment. Stop before PR creation, merge, external installation or research resumption. Preserve main profiling plan and suspended ICC research; no scoring or eligibility changes. Publish each significant slice non-force and verify remote; state last. Fresh session: operation cwal.
