# ICC-MC-M1 Evidence Ledger

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Task:** M1 — preserve evidence and establish reproduction boundary  
**Date:** 2026-12-10  
**Checkpoint:** 79

## Source Availability

### Downstream Repository
- **Location:** `~/apps/telegraf_toolkit`
- **Branch:** `phase-5/corrective-integration`
- **HEAD:** `961079d21d1f1e820f020751c41c12a6fcb7653a`
- **Working tree:** Dirty (uncommitted ICC changes)
- **Upstream installed:** `c858b5585c97ec7133b776d4ca62c2a201561573` (merged main from operation_cwal CP78)

### Evidence Sources
1. **PILOT-EVIDENCE.md** — Owner-supplied reports and screenshots, 2026-12-09
2. **Downstream ICC state** — Read-only inspection of actual files
3. **Git history** — Commit log and diffs
4. **Research engine** — 19 Python files copied to `research/icc/semantic-query/`

## Observed Facts (Direct Evidence)

### Run 1: BOOTSTRAP (11m26s)
- **Reported:** 12 nodes created, structural PASS, all unverified/unknown
- **Observed:** 
  - `ICC/manifest.json` exists with 13 nodes (project + 12 children)
  - All nodes have `validity: "unverified"` and `overlay: "unknown"` except `ui-api` which has `validity: "current"`
  - `BOOTSTRAP_REPORT.md` confirms structural validation passed
  - Maintenance plan reported "No maintenance required"
  - Phase 5 misclassified as design-only (correct per downstream state)

### Run 2: UPDATE (12m14s)
- **Reported:** Phase 5 branch implementation corrected; all current/unknown reported; screenshot during run showed 39,581 context tokens; edits used invalid dirty overlay
- **Observed:**
  - `ICC/context/project.md` heavily modified (diff shows complete rewrite from detailed status to structured overview)
  - `versions/v2/MAP.md` extended with Python semantic query engine integration section
  - No evidence of which specific nodes were updated or their validity transitions

### Run 3: REVEAL + UPDATE (8m22s)
- **Reported:** Added research node; all 13 reverted to unverified citing inconsistency with bootstrap report; structural PASS; final context 37,786 tokens
- **Observed:**
  - `research` node exists in manifest with `validity: "unverified"`
  - All nodes except `ui-api` remain `unverified`
  - No evidence of the reported "inconsistency with bootstrap report" that triggered reversion

### Validation Evidence
- **Reported:** Third run screenshot shows `integration.py validate --json` rejected overlay untracked and missing reciprocal parent-child link, then passed after repair
- **Observed:** 
  - `research/icc/semantic-query/integration.py` exists (10,597 bytes)
  - No logs or artifacts from the validation runs preserved in downstream repository

### Context Token Counts
- Run 2: 39,581 tokens (during run)
- Run 3: 37,786 tokens (final)
- Intermediate: 33,037 tokens
- **Source:** Owner-supplied screenshots, not independently verified

## Contradictions and Gaps

### 1. Node Count Discrepancy
- **PILOT-EVIDENCE.md:** "12 nodes" in Run 1
- **Actual manifest.json:** 13 nodes (project + backend + backend-api + backend-hostagent + backend-services + ui + ui-features + ui-api + docs + docs-contracts + docs-adrs + workflow + research)
- **BOOTSTRAP_REPORT.md:** "12 semantic nodes" but lists 13 in file tree
- **Resolution:** Likely counting error in reports; actual structure has 13 nodes

### 2. Validity State Inconsistency
- **PILOT-EVIDENCE.md Run 3:** "all 13 reverted to unverified"
- **Actual manifest.json:** `ui-api` has `validity: "current"` while all others are `unverified`
- **Gap:** No evidence of what triggered the reversion or why `ui-api` remained current

### 3. Overlay State
- **PILOT-EVIDENCE.md Run 2:** "edits used invalid dirty overlay"
- **Actual manifest.json:** All nodes have `overlay: "unknown"` except docs-related nodes which have `overlay: "clean"`
- **Gap:** No evidence of overlay validation or what made it "invalid"

### 4. Missing Validation Logs
- **PILOT-EVIDENCE.md:** Reports validation rejection and repair
- **Actual repository:** No validation logs, error messages, or repair artifacts preserved
- **Gap:** Cannot verify the specific validation failures or repairs without raw logs

### 5. Root Cause Not Established
- **PILOT-EVIDENCE.md:** Lists hypotheses (report/state precedence, planner validity eligibility, overlay evidence, manual manifest mutation, tooling mapping scope)
- **Observed:** No direct evidence supporting or refuting any hypothesis
- **Gap:** Root cause requires M2 reproduction with controlled fixtures

## Structural vs Semantic Validity

### Structural Validity (Verified)
- ✅ All node IDs unique
- ✅ All parent/child references valid in manifest.json
- ✅ All source paths exist (verified against repository structure)
- ✅ All state fields present and valid enum values
- ✅ Manifest JSON structure correct

### Semantic Validity (Not Certified)
- ❌ No evidence that node content accurately represents sources
- ❌ No verification that `ui-api` validity="current" is justified
- ❌ No audit of overlay states against actual working tree changes
- ❌ No certification that bootstrap captured correct semantic boundaries

**Critical distinction:** Structural PASS ≠ semantic truth. The map is navigable but not verified.

## Reproduction Boundary

### What Can Be Reproduced (M2)
1. **Structural validation** — Using `integration.py validate` on current manifest
2. **Maintenance planning** — Using `integration.py plan` to detect affected nodes
3. **Node query** — Using `integration.py query <node-id>` for freshness checks
4. **Representation rendering** — Using `integration.py render` in various formats

### What Cannot Be Reproduced Without Additional Evidence
1. **Exact run sequences** — No logs of LLM operations, context states, or decision points
2. **Validity transitions** — No evidence of what triggered unverified→current or current→unverified
3. **Overlay validation failures** — No raw error messages or repair steps
4. **Context token counts** — Screenshot-only evidence, not reproducible

### Synthetic Reproduction Strategy (M2)
- Create controlled fixtures with known states
- Test planner behavior on specific validity/overlay combinations
- Verify structural validation catches expected errors
- Measure context usage for different representation formats
- **Do not claim exact replay** of pilot runs; label as synthetic reproduction

## Source Provenance

### Installed Framework
- **Commit:** `c858b5585c97ec7133b776d4ca62c2a201561573` (operation_cwal main, CP78)
- **Installation commit:** `58bb97f chore(cwal): install Operation CWAL V2 directive framework with V1 compatibility`
- **Sync commit:** `961079d chore(cwal): sync V2 directives with upstream correction a0c06d8`

### Research Engine
- **Source:** operation_cwal `research/icc/semantic-query/` at CP78
- **Files copied:** 19 Python files (fixtures.py, harness.py, integration.py, planner.py, profiler.py, query.py, etc.)
- **Destination:** `~/apps/telegraf_toolkit/research/icc/semantic-query/`
- **Status:** Untracked in downstream Git

### Legacy ICC
- **PILOT-EVIDENCE.md:** "backed up legacy ICC and cleared active ICC"
- **Observed:** No backup directory visible; legacy ICC files not present in current working tree
- **Gap:** Cannot verify what was in legacy ICC or whether backup exists

## Bounded Reproduction Plan (M2)

### Objective
Reproduce validity regression and no-change planner behavior with focused fixtures.

### Approach
1. **Create synthetic manifest** with known node states (mix of unverified/current, clean/unknown overlay)
2. **Run structural validation** — verify it passes on valid structure
3. **Run maintenance planning** — verify it detects affected nodes correctly
4. **Test validity transitions** — create scenarios where planner should/shouldn't propose updates
5. **Measure context usage** — compare representation formats for same node

### Success Criteria
- Structural validation catches expected errors (missing reciprocal links, invalid state values)
- Planner correctly identifies nodes needing maintenance based on source changes
- Planner does NOT propose changes when sources are unchanged (no-change behavior)
- Context measurements align with pilot observations (30k-40k token range)

### Out of Scope for M2
- Exact replay of pilot runs (impossible without logs)
- Root cause identification (requires M3 isolation)
- Implementation fixes (M5)
- Downstream execution or production adoption

## Evidence Preservation

### Preserved Artifacts
- ✅ PILOT-EVIDENCE.md (owner-supplied, 2026-12-09)
- ✅ Downstream ICC manifest.json (read-only inspection)
- ✅ Downstream context files (read-only inspection)
- ✅ Git commit history and diffs
- ✅ Research engine file listing

### Not Available
- ❌ Raw LLM operation logs from pilot runs
- ❌ Validation error messages and repair steps
- ❌ Context token count measurements (screenshot-only)
- ❌ Legacy ICC backup contents
- ❌ Exact installed MAP.md changes (only diff available)

### Provenance Labels
- **Observed:** Direct inspection of files in downstream repository
- **Reported:** Owner-supplied PILOT-EVIDENCE.md, not independently reproduced
- **Reconstructed:** Inferred from file states and Git history
- **Synthetic:** To be created in M2 for controlled reproduction

## Conclusion

**M1 Complete.** Evidence ledger establishes:
1. Three pilot runs occurred with reported outcomes (BOOTSTRAP, UPDATE, REVEAL+UPDATE)
2. Structural validation passed; semantic validity not certified
3. No REUSE demonstrated across any run
4. Root cause not established; hypotheses listed but unverified
5. Downstream checkout available for read-only inspection
6. Synthetic reproduction required for M2 (exact replay impossible)

**Next Action:** Compose M2 task to reproduce validity regression and no-change planner behavior with focused fixtures. No implementation changes in M1. Evidence preserved under `research/icc/maintenance-convergence/`.