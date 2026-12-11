# ICC-HK-M2 — Reconcile workflow records and dispatch integration boundary

**Role:** Documentation housekeeping  
**Package:** ICC-HK-001  
**Owner authority:** Initialize housekeeping CWAL and arm, 2026-12-11.

## Objective and package scope reference

Reconcile workflow state/handoff consistency and optional research integration wording in versions/v2/MAP.md. Ensure workflow records accurately reflect completed work and current state. Review MAP.md for any dispatch integration instructions that may need clarification or boundary definition.

**Package scope:** Documentation housekeeping only. No engine changes, new research, architecture, downstream mutation, PR, merge, issue closure or production adoption.

## Allowed paths / prohibited actions

**Allowed:**
- workflow/v2/state.md
- workflow/v2/handoff.md
- versions/v2/MAP.md (review and optional clarification)
- Research documentation under research/icc/maintenance-convergence/

**Prohibited:**
- Engine code changes
- Test changes
- New research or investigation
- Architecture changes
- Downstream repository mutation
- PR creation, merge, issue closure
- Production adoption

## Dependencies / required source entry points

- workflow/v2/state.md (current state)
- workflow/v2/handoff.md (checkpoint history)
- versions/v2/MAP.md (dispatch integration instructions)
- research/icc/maintenance-convergence/ICC-CONVERGENCE-FIX-001-FINAL.md (authoritative report)

## Acceptance criteria / verification commands / evidence

**Acceptance:**
1. Workflow state and handoff accurately reflect completed ICC-HK-M1 work
2. MAP.md dispatch integration instructions reviewed for clarity and boundary definition
3. Any necessary clarifications added to MAP.md without scope expansion
4. No dangling references or inconsistencies between workflow records and actual repository state
5. Checkpoint recorded and committed

**Verification:**
- Review state.md and handoff.md for consistency with Git history
- Review MAP.md dispatch section for clarity
- Verify no broken references to removed reports

## Publication and continuation authority

Commit/push non-force housekeeping checkpoints on research branch only under owner housekeeping enrollment. No PR, merge, issue closure, production adoption, downstream mutation, new research or architecture.

## Safety boundaries

- Documentation housekeeping only
- No engine redesign or scope expansion
- Preserve independent verifier roles
- Stop on concrete blocker or scope ambiguity

## Parent task / split depth

Original task (depth 0)

## Original acceptance mapping

Package ICC-HK-001 acceptance: consolidate redundant reports, reconcile workflow records, focused final diff and regression verification.

## Bounded attempt / stopping condition

**Attempt:** 1  
**Stopping condition:** Complete reconciliation of workflow records and MAP.md review, or stop on concrete blocker requiring owner decision.