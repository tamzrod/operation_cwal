# V2 latest handoff
Package reference: CWAL-DEVELOPER-PILOT-001
Checkpoint reference: 41
Owner authorized new release preparation roadmap on same branch and armed autonomous execution. Research snapshot 3ef791f3e6086512ef55ea79b831e4426b4907a7 preserved; archive reference workflow/v2/archive/ICC-RESEARCH-COMPARATIVE-002/checkpoint-39-reference.md. Historical state/handoff headers lagged appended evidence (37 versus 39); superseded by coherent checkpoint 40, not a research readiness certification.

## R1 COMPLETE — checkpoint 41

**What changed:** Created `planning/R1-installation-surface-inventory.md` classifying all 87 repository files into three categories:
- **Category A (Reusable Directives):** Root selector (AGENTS.md, README.md), V2 bundle (ROUTER.md, EXECUTE.md, PLAN.md, STATE.md, RECOVERY.md, MAP.md, templates, ICC specs), V1 bundle (legacy compatibility), totaling 25 files suitable for installation.
- **Category B (Research-Only):** All files under `research/`, `workflow/v2/tasks/`, `planning/` — experimental harness, test suites, workflow state, planning documents. Must NOT be installed into target repositories.
- **Category C (Contextual Documentation):** Design docs under `docs/`, root legacy directives superseded by version bundles.

**Installation manifest proposed:** 25 required files with explicit exclusions for research artifacts, workflow state, and planning documents. Target repository requirements documented: preserve existing AGENTS.md, no destructive overwrite, no implicit migration, detect and preserve unfinished work.

**Evidence:**
- Baseline verified: HEAD f67dfba4d3b297645ca99d6baa8aa8a6f6616f95, clean working tree, synchronized with origin.
- File enumeration: `find . -type f \( -name "*.md" -o -name "*.py" \) | grep -v ".git"` → 87 files.
- Classification based on directory structure, file purpose, and historical context.
- Published at 0eb5373aef557b1a288e9ffc1ec5774eb790cbea, remote SHA verified matching, non-force push.

**Decisions and rationale:** Classification separates the installable instruction framework from research-specific artifacts to prevent accidental installation of experimental harness, test fixtures, or workflow state into target repositories. The manifest explicitly excludes research state, oracle content, fixtures, credentials and history per roadmap R3 requirements. Historical evidence preserved without certification of independent research review.

**Unresolved issues:** (1) Independent research review NOT performed (owner action required). (2) Runtime validation NOT performed (directive-level specification only). (3) Real workload benchmarks NOT_RUN. (4) Host routing, crash recovery, role separation NOT tested at runtime.

**Next exact safe action:** Proceed to R2 — generalize remote-first router and autonomous dispatch for target repositories, using target-specific recorded authority and trusted upstream; no hardcoded research authority, no implicit permission or migration. Handle absent upstream and dirty/diverged states safely. Preserve V1 and project restrictions. Commit and push non-force, verify remote SHA, then continue immediately to R3–R6 under roadmap. No registered runs, no real target install, no PR creation or merge. Stop at independent role/readiness gate or genuine blocker; otherwise continue after every published checkpoint. ICC-P003 paused; ICC-P004 independent review pending.
