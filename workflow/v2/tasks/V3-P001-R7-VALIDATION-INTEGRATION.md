# V3-P001-R7-VALIDATION-INTEGRATION

**Package:** V3-P001  
**Phase:** R7 (Selective context and ICC intelligence)  
**Slice:** R7.1 validation integration  
**Status:** PROMOTED  
**Attempt:** 1  

## Objective

Replace the `WorkingSet.ValidateEntry` placeholder with actual ICC/source validation logic that checks entry fingerprints against source content or ICC manifest nodes.

## Context

CP105 completed budget-aware working-set planning. The handoff identifies three candidate next slices:
1. Validation integration to replace WorkingSet.ValidateEntry placeholder
2. Incremental planning for large working sets
3. Harness request-composition integration (R7.5)

This slice addresses option 1, which is the most bounded and immediately actionable. The current `ValidateEntry` method in `runtime/v3/working_set.go` (lines 209-223) is explicitly marked as a placeholder that only checks if the fingerprint is non-empty.

## Scope

**In scope:**
- Implement actual validation logic for ICC nodes and source blocks
- Check entry fingerprints against source content or ICC manifest
- Handle different entry types (ICCNode, SourceBlock, Document, Workflow)
- Return precise validation errors for invalid/stale entries
- Add comprehensive deterministic tests
- Integrate with existing validity state tracking

**Out of scope:**
- Physical cache operations
- Prompt composition changes
- Live ICC queries or external service calls
- Model launches or live sessions

## Acceptance Criteria

1. `ValidateEntry` performs actual fingerprint validation against source content or ICC manifest
2. Different entry types are validated appropriately:
   - ICCNode: validate against ICC manifest node content
   - SourceBlock: validate against source file content
   - Document: validate against document content
   - Workflow: validate against workflow state records
3. Validation returns precise errors for:
   - Missing source/manifest
   - Fingerprint mismatch (stale entry)
   - Invalid or corrupted source
4. Validity state is updated based on validation results
5. All existing tests continue to pass
6. New comprehensive tests cover all validation paths
7. Full race-enabled test suite passes
8. `go vet` clean

## Implementation Plan

1. Read existing ICC manifest structure and source file patterns
2. Implement validation logic for each entry type
3. Add fingerprint computation helpers if needed
4. Update validity state based on validation results
5. Add comprehensive test coverage
6. Run focused tests, then full race suite
7. Verify `go vet` clean
8. Checkpoint and publish

## Dependencies

- Existing ICC manifest structure (research/icc/)
- Existing working_set.go implementation
- Existing context accounting and budget enforcement

## Risks

- ICC manifest structure may vary; need to handle gracefully
- Source files may not exist or be accessible; fail closed
- Fingerprint computation must be deterministic and match existing patterns

## Evidence Requirements

- Test coverage for all entry types
- Test coverage for validation failure modes
- Race-enabled test suite results
- `go vet` output
- Actual implementation diff showing placeholder replacement