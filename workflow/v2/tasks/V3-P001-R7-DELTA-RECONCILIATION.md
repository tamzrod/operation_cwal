# V3-P001-R7-DELTA-RECONCILIATION

Package: V3-P001
Parent: R7
Status: IN_PROGRESS
Created: CP103
Authority: CP59 and owner-authorized CP103 recovery; approved R7 refinement
Attempt count: 0
Failed attempts: 0
Split depth: 3

## Objective
Implement a pure deterministic delta planner over supplied prior and desired logical working-set snapshots. First bounded R7.3 slice; no physical cache or prompt mutation. Estimated project working context 5–8K tokens; size smaller if needed.

## Acceptance
- Stable ordering by ID (or documented order with deterministic tie break), explicit ADD, REMOVE, RETAIN, REPLACE, REVALIDATE categories; distinguish same content with changed dependency fingerprint or uncertain validity.
- No silent removal/downgrade of mandatory entries; ambiguous required validity or provenance produces explicit unresolved result, not certification. No mutation of input snapshots or aliasing that can change result after planning.
- Test no-op, add/remove, changed content, same bytes changed dependency, mandatory removal, unknown/stale validity, duplicate identity/invalid input, deterministic ordering and repeatability. Reuse existing working-set types where appropriate. Do not claim actual ICC source validation, actual prompt residency or engine cache effects.
- Focused tests then full race suite once per changed implementation, actual exit status (no masking pipelines), vet once. Document limitations and next eligible slice. Do not repeat unchanged CP102 tests as a separate preflight.

## Scope
runtime/v3 working-set delta planner and focused tests; coherent workflow metadata. Existing CP101/102 defects remain open: source validation placeholder, mandatory replacement/alias bypass, non-idempotent repeated load, unknown validity allowed, provisional project-only budget and no operational/overhead enforcement. Address in later bounded corrective slices or only the minimal necessary prerequisites here. No new live trials, model launches, permission changes or frozen research edits.

## Next action
Implement a bounded pure working-set delta planner (add/remove/retain/replace/revalidate) over supplied snapshots. Read working_set.go and this task once; implement and test the actual planner. Do not re-run CP102 verification before changing inputs. After publication autonomously elaborate and promote the next eligible slice under PLAN.md; preserve CP59 authority and independent gates.
