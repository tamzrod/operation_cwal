# V3-P001-R4-SEPARATE-CONTEXT-ACCOUNTING

Package: V3-P001
Parent: R4 (Context limits and fresh-session recovery)
Status: IN_PROGRESS
Created: CP86
Authority: CP59 autonomous execution + post-CP77 owner clarification
Attempt count: 1
Failed attempts: 0
Current attempt: CP86-ATTEMPT-1
Status: COMPLETE
Split depth: 3 (sibling, not further nested)

## Objective

Implement separately accounted operational and project context budgets with combined physical capacity constraints, per the post-CP77 owner requirement clarification. The 20K token target is project-specific working-context budget on top of Operation CWAL operational context, not a combined prompt ceiling.

## Scope and acceptance

- Implement distinct accounting for operational context (reusable CWAL principles, authority, execution methodology) and project context (project-specific task, architecture, source, documents).
- Define operational context bound separately from project 20K target; measure and specify actual size, not assume zero or unlimited.
- Implement combined physical capacity constraint that fits verified model/engine limits including generation reserve.
- Update Bootstrap() to populate OperationalBudget and PhysicalCapacity fields with actual values instead of placeholders.
- Add deterministic tests covering: different operational sizes, missing attribution, physical-capacity exhaustion, and verify project warning/trip behavior remains correct.
- Preserve existing aggregate completed-request telemetry as not verified project-only occupancy; do not certify project-only budget from aggregate counters.
- Maintain explicit UNKNOWN for unavailable breakdowns; require attributable accounting and evidence of actual prompt assembly.

## Next action

Inspect current bootstrap.go placeholder implementations (Phase 6 operational budget, Phase 7 physical capacity) and implement the smallest production-path correction with regression evidence. Do not re-audit historical checkpoints or pursue arbitrary coverage percentages.