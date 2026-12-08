# R1 Installation Surface Inventory

**Task:** CWAL-REL-001 R1  
**Checkpoint:** 41  
**Date:** 2026-12-09  
**Baseline:** f67dfba4d3b297645ca99d6baa8aa8a6f6616f95 (checkpoint 40)

## Baseline Reconciliation

### Repository State
- **Branch:** proposal/icc-validation-and-utilization
- **HEAD:** f67dfba4d3b297645ca99d6baa8aa8a6f6616f95
- **Remote:** origin/proposal/icc-validation-and-utilization (synchronized)
- **Working tree:** clean
- **Package:** CWAL-DEVELOPER-PILOT-001
- **Status:** TASK_IN_PROGRESS, autonomous execution ARMED

### Historical Context
- **Research package:** ICC-RESEARCH-COMPARATIVE-002 suspended at snapshot 3ef791f3e6086512ef55ea79b831e4426b4907a7
- **ICC-P004:** M1–M6 reported complete; independent review pending (not certified)
- **ICC-P003:** paused, not executable
- **Main branch:** c6ab250 contains separate profiling plan (preserve, do not mutate)

### Contradictory Status Resolution
The historical state/handoff headers showed checkpoint 37 while evidence extended to checkpoint 39. This was superseded by coherent checkpoint 40 enrollment. The research package is now explicitly suspended with preserved evidence; no independent research review certification is claimed.

## Installation Surface Classification

### Category A: Reusable Directives (Installable Framework)

These files constitute the core CWAL V2 instruction framework and are suitable for installation into target repositories:

#### Root Selector
- `AGENTS.md` — Version selector and bootstrap instructions
- `README.md` — Framework overview and version selection

#### V2 Directive Bundle (versions/v2/)
- `ROUTER.md` — Intent-driven routing and mandatory execution dispatch
- `EXECUTE.md` — Execution contract, failure accounting, armed continuation
- `PLAN.md` — Planning workflow
- `STATE.md` — State transition rules and checkpoint contract
- `RECOVERY.md` — Emergency recovery procedures
- `MAP.md` — ICC map maintenance operations

#### V2 Templates (versions/v2/templates/)
- `state.md` — State file template
- `handoff.md` — Handoff file template
- `microtask.md` — Microtask file template

#### V1 Directive Bundle (versions/v1/) — Legacy Compatibility
- `AGENTS.md` — V1 operation router
- `operation cwal.md` — V1 execution directive
- `BLACK_SHEEP_WALL.md` — V1 map maintenance
- `the gathering.md` — V1 status review
- `there is no cow level.md` — V1 emergency recovery
- `README.md` — V1 overview
- `LICENSE` — License file

#### V1 Templates (versions/v1/templates/)
- `active_work/README.md`
- `handoff.md`
- `microtask.md`

#### ICC Format Specification
- `versions/v2/ICC/FORMAT.md` — ICC node format specification
- `versions/v2/ICC/INDEX.md` — ICC index template
- `versions/v1/ICC/FORMAT.md` — V1 ICC format (legacy)
- `versions/v1/ICC/INDEX.md` — V1 ICC index template (legacy)

### Category B: Research-Only Artifacts (Not Installable)

These files are specific to the ICC research package and must NOT be installed into target repositories:

#### Research Harness (research/icc/comparative/)
- `harness.py` — Experimental validation harness
- `test_evidence_integrity.py` — Evidence integrity test suite
- `test_negative_tests.py` — Negative test matrix
- `test_runner.py` — Runner integration tests
- `test_workflow_replay.py` — Workflow replay tests
- `DESIGN.md` — Research design document
- `PROTOCOL.md` — Research protocol
- `PREREGISTRATION.md` — Pre-registration document
- `AMENDMENT-001.md` — Protocol amendment
- `METRICS.md` — Metrics definition
- `SMOKE.md` — Smoke test specification
- `PARTICIPANT.md` — Participant instructions
- `README.md` — Research overview
- `operator/EXPECTED.md` — Expected results
- `operator/README.md` — Operator instructions

#### Research Pilot (research/icc/)
- `pilot.py` — Pilot experiment script
- `PROTOCOL.md` — Pilot protocol
- `DATA-SCHEMA.md` — Data schema definition
- `MAINTENANCE.md` — Maintenance procedures
- `REPORT-PILOT-001.md` — Pilot report
- `README.md` — Research overview
- `.local/ICC-P001-A2/fixture/` — Test fixtures (gitignored)

#### Workflow State (workflow/v2/)
- `state.md` — Current package state (research-specific)
- `handoff.md` — Current handoff (research-specific)
- `tasks/CWAL-REL-001.md` — Current task
- `tasks/ICC-P001.md` through `tasks/ICC-P004.md` — Historical research tasks
- `archive/` — Archived research packages and evidence

#### Planning Documents (planning/)
- `CWAL-V2-DEVELOPER-PILOT-ROADMAP.md` — Current roadmap (research-specific)
- `R1-installation-surface-inventory.md` — This document

### Category C: Documentation (Contextual, Not Installable)

These files provide historical context and design rationale but are not part of the installable framework:

#### Design Documents (docs/)
- `DESIGN-RATIONALE.md` — Design rationale
- `ICC-UTILIZATION-AND-VALIDATION-PROPOSAL.md` — Utilization proposal
- `PLANNED_EVOLUTION.md` — Historical evolution plan
- `VALIDATION.md` — Validation approach

#### Root Legacy Directives (Compatibility)
- `operation cwal.md` — Legacy root directive (superseded by versions/v1/)
- `BLACK_SHEEP_WALL.md` — Legacy root directive (superseded by versions/v1/)
- `the gathering.md` — Legacy root directive (superseded by versions/v1/)
- `there is no cow level.md` — Legacy root directive (superseded by versions/v1/)

#### Root ICC (Compatibility)
- `ICC/FORMAT.md` — Legacy ICC format (superseded by versions/v2/ICC/)
- `ICC/INDEX.md` — Legacy ICC index (superseded by versions/v2/ICC/)

## Installation Manifest Proposal

### Required for Installation
```
AGENTS.md
README.md
versions/v2/ROUTER.md
versions/v2/EXECUTE.md
versions/v2/PLAN.md
versions/v2/STATE.md
versions/v2/RECOVERY.md
versions/v2/MAP.md
versions/v2/templates/state.md
versions/v2/templates/handoff.md
versions/v2/templates/microtask.md
versions/v2/ICC/FORMAT.md
versions/v2/ICC/INDEX.md
versions/v1/AGENTS.md
versions/v1/operation cwal.md
versions/v1/BLACK_SHEEP_WALL.md
versions/v1/the gathering.md
versions/v1/there is no cow level.md
versions/v1/README.md
versions/v1/LICENSE
versions/v1/templates/active_work/README.md
versions/v1/templates/handoff.md
versions/v1/templates/microtask.md
versions/v1/ICC/FORMAT.md
versions/v1/ICC/INDEX.md
```

### Excluded from Installation
- All files under `research/`
- All files under `workflow/v2/` (except templates, which are in versions/)
- All files under `planning/`
- All files under `docs/`
- Root legacy directives (`operation cwal.md`, etc.) — superseded by version bundles
- Root ICC directory — superseded by version bundles

### Target Repository Requirements
- Existing AGENTS.md must be preserved or explicitly merged
- No destructive overwrite of existing project safety rules
- No implicit migration from V1 to V2 state
- Target ICC map may be reused only under verified provenance and compatible format
- Unfinished work must be detected and preserved

## Verification Evidence

### Baseline Verification
- Remote SHA verified: f67dfba4d3b297645ca99d6baa8aa8a6f6616f95
- Working tree clean: confirmed via `git status --short`
- Branch synchronized with origin: confirmed via `git fetch` and ancestry check

### File Classification Verification
- All files enumerated via `find . -type f \( -name "*.md" -o -name "*.py" \) | grep -v ".git"`
- Classification based on directory structure, file purpose, and historical context
- Research artifacts identified by location under `research/`, `workflow/v2/tasks/`, and `planning/`
- Reusable directives identified by location under `versions/` and root selector files

### Historical Evidence Preservation
- Research package snapshot preserved at 3ef791f3e6086512ef55ea79b831e4426b4907a7
- Archive reference: workflow/v2/archive/ICC-RESEARCH-COMPARATIVE-002/checkpoint-39-reference.md
- No evidence deleted, no scoring changed, no eligibility modified

## Limitations and Blockers

### Not Certified
- Independent research review NOT performed (owner action required)
- Runtime validation NOT performed (directive-level specification only)
- Real workload benchmarks NOT_RUN
- Host routing, crash recovery, role separation NOT tested at runtime

### Excluded from This Package
- No implementation of new ICC optimization features
- No registered experiment execution
- No real target installation
- No PR creation or merge
- No main branch mutation
- No research readiness approval

## Next Action

R1 complete. Proceed to R2: generalize remote-first router and autonomous dispatch for target repositories, using target-specific recorded authority and trusted upstream; no hardcoded research authority, no implicit permission or migration. Handle absent upstream and dirty/diverged states safely. Preserve V1 and project restrictions.

---

**Evidence:**
- Command: `git rev-parse HEAD` → f67dfba4d3b297645ca99d6baa8aa8a6f6616f95
- Command: `git status --short` → (empty, clean)
- Command: `git fetch origin` → synchronized
- Command: `find . -type f \( -name "*.md" -o -name "*.py" \) | grep -v ".git" | sort` → 87 files enumerated
- Environment: Python 3.14, Linux, single worktree /home/sysadmin/apps/icc-opencode-test
