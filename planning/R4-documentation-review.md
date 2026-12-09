# R4 Documentation and Claims Review

**Task:** CWAL-REL-001 R4  
**Checkpoint:** 44  
**Date:** 2026-12-09  
**Baseline:** 21641eec6143abd5ac25404894335471af807ed2 (checkpoint 43)

## Purpose

Review documentation and claims to distinguish directive-level behavior from runtime enforcement, research harness from installable framework, and planned delta reduction/context scheduling from implemented features. This review ensures accurate representation of what CWAL V2 is and is not.

## Directive-Level Behavior vs Runtime Enforcement

### What CWAL V2 IS (Directive-Level Specification)

CWAL V2 is an **instruction framework** — a set of documented procedures, templates, and routing logic that agents follow when operating within the framework. It specifies:

1. **Intent-driven routing:** How to classify prompts and route to appropriate directives (ROUTER.md)
2. **Execution contract:** How to execute authorized work with failure accounting and armed continuation (EXECUTE.md)
3. **State management:** How to maintain authoritative state and handoff across sessions (STATE.md, templates)
4. **Planning workflow:** How to compose bounded microtask packages from ordinary prompts (PLAN.md)
5. **Recovery procedures:** How to handle emergencies and resume from checkpoints (RECOVERY.md)
6. **Map maintenance:** How to maintain and navigate ICC semantic maps (MAP.md)

These are **instructions for agents**, not executable code. An agent reads these directives and follows them. The framework does not enforce behavior at runtime; it relies on the agent's compliance with the documented procedures.

### What CWAL V2 IS NOT (Not Runtime Enforcement)

CWAL V2 does **NOT** provide:

1. **Executable validator:** No program that automatically checks whether an agent followed the directives correctly
2. **Automatic runtime enforcement:** No mechanism that prevents an agent from violating the rules
3. **Host routing automation:** The host agent must be configured to load AGENTS.md at session entry; this is not automatic
4. **Crash recovery automation:** Recovery procedures are documented but not automatically triggered
5. **Role separation enforcement:** Independent verifier roles are specified but not technically enforced
6. **Real workload benchmarks:** No performance measurements or comparisons against alternatives

### Evidence of Directive-Level Nature

From `versions/v2/README.md`:
> "This is a documentation-level implementation; host routing, crash recovery, role separation and real workload benchmarks remain NOT_RUN. No executable validator or automatic runtime enforcement is provided yet."

From `docs/PLANNED_EVOLUTION.md`:
> "Status: PROPOSED — design only; not active execution authority."
> "This document is not an implementation or validation result."

### Implications for Installation

When installing CWAL V2 into a target repository:

- The installation provides **instructions**, not enforcement
- The target agent must be capable of reading and following the directives
- Host configuration (loading AGENTS.md) must be verified separately
- Compliance with the framework is not guaranteed by the installation itself
- Testing must verify that the agent actually follows the procedures, not just that files are present

## Research Harness vs Installable Framework

### What the Research Harness IS

The research harness (`research/icc/comparative/harness.py` and associated test suites) is an **experimental validation tool** built to test specific hypotheses about ICC utilization and validation. It includes:

1. **Experimental harness:** Code that prepares runs, scores answers, and records evidence
2. **Test suites:** Synthetic probes for evidence integrity, negative tests, runner integration, workflow replay
3. **Research artifacts:** Design documents, protocols, pre-registration, metrics definitions
4. **Fixtures:** Test data and expected results for specific experimental cells

This harness was built to answer research questions about ICC effectiveness. It is **not** part of the installable framework.

### What the Installable Framework IS

The installable framework consists of:

1. **Root selector:** AGENTS.md, README.md
2. **V2 directive bundle:** ROUTER.md, EXECUTE.md, PLAN.md, STATE.md, RECOVERY.md, MAP.md, templates, ICC specs
3. **V1 directive bundle:** Legacy compatibility directives and templates

These files instruct agents on how to operate within the CWAL framework. They do not include experimental code, test fixtures, or research-specific state.

### Evidence of Separation

From `planning/R1-installation-surface-inventory.md`:
- **Category A (Reusable Directives):** 25 files suitable for installation
- **Category B (Research-Only):** All files under `research/`, `workflow/v2/tasks/`, `planning/` — must NOT be installed

From `planning/R3-install-upgrade-manifest.md`:
> "The following must NOT be installed into target repositories: All files under `research/` — experimental harness, test suites, fixtures"

### Implications for Installation

When installing CWAL V2:

- Do **NOT** install the research harness or its test suites
- Do **NOT** install research-specific workflow state or tasks
- Do **NOT** assume the research harness is required for framework operation
- The framework can operate independently of the research experiments
- Target repositories may have their own testing and validation approaches

## Planned Delta Reduction/Context Scheduling vs Implemented Features

### What is PLANNED (Not Implemented)

From `docs/PLANNED_EVOLUTION.md`:

1. **Intent-to-Task Compiler:** "Working name for the proposed planning layer. This is a conceptual component, not a new implemented runner or mandatory command name."
2. **Bounded delegation policy:** "A future explicit bounded delegation policy may permit promotion from an original implementation request without per-task approval. Until adopted, existing human-only promotion rules remain binding."
3. **Automatic prompt interpretation:** "An ordinary prompt such as 'Add UDP support to the Modbus Scanner' should be sufficient input to initiate planning" — this is a goal, not current behavior
4. **Phase 1-5 adoption plan:** "Specify prompt interpretation, planning packet, authority gate and handoff schema/triggers" through "Adopt directive/template changes only after owner review of evidence and authority policy"

These are **proposed future capabilities**, not current features. The framework does not automatically interpret ordinary prompts or compose microtask packages without human involvement.

### What is IMPLEMENTED (Current Behavior)

The current CWAL V2 framework provides:

1. **Manual task promotion:** Human owner must explicitly promote tasks to CURRENT status
2. **Directive-based execution:** Agent follows documented procedures when executing authorized work
3. **State and handoff management:** Templates and procedures for maintaining durable progress records
4. **Failure accounting:** Documented rules for tracking failed attempts and triggering decomposition
5. **Armed autonomous continuation:** Documented behavior for continuing through checkpoints when armed

These are **documented procedures** that agents follow, not automated systems.

### Evidence of Planned vs Implemented

From `docs/PLANNED_EVOLUTION.md`:
> "No change to current AGENTS.md, operation directives, active work templates or promotion semantics is made by this proposal."
> "Exact routing syntax, planning artifact location, task granularity, bounded delegation mechanism and pilot metrics remain subject to owner review."

From `versions/v2/README.md`:
> "V2 is intent-driven, progressively planned, with one authoritative state and continuous significant-progress handoff."
> "This is directive-level behavior; failure/split/resume scenarios have not been runtime tested."

### Implications for Claims

When describing CWAL V2 capabilities:

- Do **NOT** claim automatic prompt interpretation or task composition
- Do **NOT** claim bounded delegation without per-task approval
- Do **NOT** claim runtime enforcement or automated validation
- Do **NOT** claim performance improvements before measurement
- DO describe the framework as an instruction set that agents follow
- DO acknowledge that compliance depends on agent behavior, not technical enforcement

## Documentation Accuracy Review

### Accurate Claims

The following claims are accurate and supported by evidence:

1. ✅ "V2 is intent-driven, progressively planned" — ROUTER.md specifies intent classification and routing
2. ✅ "One authoritative state and continuous significant-progress handoff" — STATE.md and templates specify this
3. ✅ "Documentation-level implementation" — No executable code enforces the framework
4. ✅ "Host routing, crash recovery, role separation and real workload benchmarks remain NOT_RUN" — Explicitly stated in README
5. ✅ "No executable validator or automatic runtime enforcement is provided yet" — Explicitly stated in README
6. ✅ "Failure counters persist and are not reset by changing the threshold" — EXECUTE.md specifies this behavior

### Inaccurate or Overstated Claims

The following claims would be inaccurate if made:

1. ❌ "CWAL automatically interprets ordinary prompts" — Not implemented; requires human task promotion
2. ❌ "CWAL enforces role separation" — Specified but not technically enforced
3. ❌ "CWAL provides crash recovery" — Procedures documented but not automated
4. ❌ "CWAL has been validated on real workloads" — Benchmarks NOT_RUN
5. ❌ "CWAL reduces context consumption by X%" — No measurement performed
6. ❌ "CWAL is a complete automation framework" — It is an instruction set, not automation

### Recommended Clarifications

For target repository documentation:

1. **Clarify the nature of the framework:**
   - "CWAL V2 is an instruction framework that agents follow, not an automated system"
   - "Compliance with the framework depends on agent behavior, not technical enforcement"

2. **Clarify the installation scope:**
   - "Installation provides directives and templates, not runtime enforcement"
   - "Host configuration (loading AGENTS.md) must be verified separately"

3. **Clarify the testing status:**
   - "Runtime validation has not been performed; this is a directive-level specification"
   - "Real workload benchmarks have not been run; performance claims are not supported"

4. **Clarify the research context:**
   - "The research harness is separate from the installable framework"
   - "Research experiments do not certify framework readiness for production use"

## Limitations and Blockers

### Not Certified

- Independent research review NOT performed (owner action required)
- Runtime validation NOT performed (directive-level specification only)
- Real workload benchmarks NOT_RUN
- Host routing, crash recovery, role separation NOT tested at runtime

### Excluded from This Package

- No implementation of new ICC optimization features
- No automated installer or validator
- No real target installation
- No PR creation or merge
- No research readiness approval

## Verification Evidence

- Documentation reviewed: versions/v2/README.md, docs/PLANNED_EVOLUTION.md, planning/R1-installation-surface-inventory.md, planning/R3-install-upgrade-manifest.md
- Claims cross-referenced against source documents
- Accurate vs inaccurate claims identified with evidence
- Recommended clarifications provided for target repository documentation

---

**Evidence:**
- Baseline verified: HEAD 21641eec6143abd5ac25404894335471af807ed2
- Documents reviewed: 4 primary sources
- Environment: Python 3.14, Linux, single worktree /home/sysadmin/apps/icc-opencode-test
