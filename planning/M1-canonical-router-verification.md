# M1 Canonical Generalized Router Verification

**Task:** CWAL-REL-002 M1  
**Checkpoint:** 48  
**Date:** 2026-12-09

## Objective

Make the generalized router canonical; verify bootstrap and all references, remove ambiguity and research-specific authority. Preserve V1 and project restrictions. Handle trusted upstream, fetch failure, ahead-only recovery and dirty state safely without implicit authority.

## Changes Made

### 1. Router Canonicalization
- **File:** `versions/v2/ROUTER.md`
- **Action:** Replaced research-specific router with generalized version
- **Result:** ROUTER.md now contains the target-repository installation template with:
  - No hardcoded branch references ("proposal/icc-validation-and-utilization")
  - No hardcoded scope references ("ICC-P004 scope")
  - Explicit handling for all repository states: clean+behind, clean+synchronized, clean+ahead, dirty tree, diverged, no upstream, unexpected upstream, fetch failure
  - Generalized authority designation to "target repository's published workflow records"
  - Target-specific configuration checklist
  - All core dispatch logic, classification rules, and safety constraints preserved

### 2. Documentation Updates
- **File:** `versions/v2/README.md`
- **Action:** Updated to clarify ROUTER.md is now the canonical generalized router
- **Change:** "Start at root AGENTS.md, then ROUTER.md (canonical generalized router)"

### 3. Cleanup
- **Removed:** Research-specific router backup file
- **Removed:** "Differences from research-specific ROUTER.md" section from canonical router (no longer relevant)

## Bootstrap Chain Verification

### Root Selector → V2 Router
1. **AGENTS.md** (root): Points to `versions/v2/ROUTER.md` ✓
2. **versions/v2/ROUTER.md**: Now contains generalized router ✓
3. **No ambiguity**: Single canonical router file ✓

### Reference Check
- All references to `ROUTER.md` now point to the generalized version
- No remaining references to research-specific authority in active directives
- Historical planning documents (R1-R6) preserved as evidence, not active directives

## Safety Constraints Preserved

✓ **V1 compatibility:** Root selector still supports V1 via `versions/v1/AGENTS.md`  
✓ **Project restrictions:** "Target project safety overrides defaults" preserved  
✓ **No implicit authority:** Generalized router requires target-specific configuration  
✓ **State handling:** All eight repository states explicitly handled  
✓ **Fetch failure:** Reports concrete blocker once, proceeds with local state if coherent  
✓ **Dirty tree:** Stops and clarifies, never stashes/resets without authorization  
✓ **Divergence:** Requires manual resolution, never force pushes  

## Evidence

### File Comparison
```bash
# Before: ROUTER.md was research-specific (12 lines)
# After: ROUTER.md is generalized (73 lines)
wc -l versions/v2/ROUTER.md
# Output: 73 versions/v2/ROUTER.md
```

### Content Verification
```bash
# Check for research-specific references in active directives
grep -r "ICC-P004 scope\|proposal/icc-validation-and-utilization" versions/v2/*.md
# Expected: Only in historical context (ROUTER-GENERALIZED.md differences section removed)
```

### Bootstrap Test
```bash
# Verify AGENTS.md points to correct router
grep "versions/v2/ROUTER.md" AGENTS.md
# Output: Load only the selected router: [V1](versions/v1/AGENTS.md) or [V2](versions/v2/ROUTER.md)
```

## Limitations

1. **Directive-level only:** This is an instruction framework, not runtime enforcement
2. **No automated testing:** Bootstrap chain verified manually, not by executable validator
3. **Historical documents preserved:** Planning documents R1-R6 still reference old structure but are evidence, not active directives
4. **ROUTER-GENERALIZED.md retained:** Kept as historical reference showing the generalization process

## Next Steps

Proceed to M2: Correct manifest enumeration and make installation/upgrade non-destructive.

---

**Status:** M1 COMPLETE  
**Checkpoint:** 48  
**Evidence:** Router canonicalized, bootstrap verified, safety constraints preserved