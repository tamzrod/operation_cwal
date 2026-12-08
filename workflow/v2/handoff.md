# V2 handoff — checkpoint 48
Package CWAL-PREPR-CORRECTION-001; CURRENT CWAL-REL-002 M2; TASK_IN_PROGRESS; autonomous ARMED.

## M1 COMPLETE — checkpoint 48

**What changed:** Made generalized router canonical by replacing research-specific `versions/v2/ROUTER.md` with the target-repository installation template. Key changes:
- Removed hardcoded references to "proposal/icc-validation-and-utilization" branch and "ICC-P004 scope"
- Added explicit handling for all eight repository states: clean+behind, clean+synchronized, clean+ahead, dirty tree, diverged, no upstream, unexpected upstream, fetch failure
- Generalized authority designation to "target repository's published workflow records"
- Added target-specific configuration checklist (5 steps)
- Preserved all core dispatch logic, classification rules, and safety constraints
- Updated `versions/v2/README.md` to clarify ROUTER.md is now canonical generalized router
- Removed "Differences from research-specific ROUTER.md" section (no longer relevant)

**Evidence:**
- Published at 69accde (commit hash to be verified after push)
- File: versions/v2/ROUTER.md (73 lines, generalized)
- Verification document: planning/M1-canonical-router-verification.md
- Bootstrap chain verified: AGENTS.md → versions/v2/ROUTER.md (generalized)

**Decisions and rationale:** The generalized router enables safe installation into target repositories without carrying research-specific authority or scope. Explicit handling of divergent states prevents accidental data loss or unauthorized pushes. The target-specific configuration checklist ensures each installation records its own authority rather than inheriting research assumptions. Preserving V1 compatibility and project safety rules maintains backward compatibility and respects existing project constraints.

**Unresolved issues:** (1) Runtime validation NOT performed (directive-level specification only). (2) Real workload benchmarks NOT_RUN. (3) Host routing, crash recovery, role separation NOT tested at runtime. (4) No automated installer or validator provided yet.

**Next exact safe action:** Proceed to M2 — correct manifest enumeration (26 listed vs 25 claimed; verify actual required paths and dependencies). Make installation and upgrade non-destructive, preserve target README, AGENTS, state/handoff, unfinished work and ICC. Pin source revision, detect all conflicts before writes, implement or document executable safe procedure, verify all required files, rollback only installation-owned changes. No blanket overwrite or ignore-existing pseudo-upgrade. Continue M3–M5 without confirmation after verified checkpoints. No implementation or tests performed at enrollment. Stop before PR creation, merge, external installation or research resumption. Preserve main profiling plan and suspended ICC research; no scoring or eligibility changes. Publish each significant slice non-force and verify remote; state last. Fresh session: operation cwal.
