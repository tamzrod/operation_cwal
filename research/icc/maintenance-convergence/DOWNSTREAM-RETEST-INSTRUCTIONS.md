# Downstream Retest Instructions

**Package:** ICC-MAINTENANCE-CONVERGENCE-001  
**Date:** 2026-12-10  
**Purpose:** Guide downstream repositories through testing the implemented convergence corrections

## Prerequisites

### Required Software
- **Python 3.6+** (stdlib only, no external dependencies)
- **Git** (for repository operations and state validation)
- **Bash shell** (for command execution)

### Required Access
- Read/write access to your repository's `research/icc/semantic-query/` directory
- Ability to create test repositories in temporary directories
- Ability to commit changes to Git (for testing source change detection)

### Optional but Recommended
- Understanding of ICC (Intelligent Context Cache) concepts
- Familiarity with your repository's manifest.json structure
- Access to previous ICC maintenance reports (if available)

## Installation

### Step 1: Copy the Interface Files

Copy the four new interface files from the operation_cwal repository to your repository:

```bash
# From operation_cwal repository
cp research/icc/semantic-query/transition.py <your-repo>/research/icc/semantic-query/
cp research/icc/semantic-query/overlay_validator.py <your-repo>/research/icc/semantic-query/
cp research/icc/semantic-query/report_reconciler.py <your-repo>/research/icc/semantic-query/
cp research/icc/semantic-query/dispatch.py <your-repo>/research/icc/semantic-query/
```

### Step 2: Verify Dependencies

Ensure no external dependencies are required:

```bash
# Check that all imports are stdlib only
python3 -c "import transition; import overlay_validator; import report_reconciler; import dispatch"
```

If this succeeds, you're ready to proceed.

### Step 3: Make Scripts Executable (Optional)

```bash
chmod +x <your-repo>/research/icc/semantic-query/*.py
```

## Testing the Interfaces

### Test 1: Validity Transition Engine

**Objective:** Verify that validity transitions work correctly with evidence recording.

#### 1.1 Create a Test Repository

```bash
# Create temporary test directory
mkdir -p /tmp/icc-test/repo
cd /tmp/icc-test/repo

# Initialize git repo
git init
git config user.email "test@test.com"
git config user.name "Test"

# Create ICC structure
mkdir -p ICC/context

# Create a simple manifest
cat > ICC/manifest.json <<EOF
{
  "version": "2.0",
  "baseline": null,
  "nodes": [
    {
      "id": "test-node",
      "file": "context/test-node.md",
      "parent": null,
      "children": [],
      "connectors": [],
      "sources": ["README.md"],
      "state": {
        "baseline": null,
        "overlay": "unknown",
        "validity": "unverified"
      }
    }
  ]
}
EOF

# Create context file
echo "# Test Node" > ICC/context/test-node.md

# Create INDEX.md
echo "# ICC Index\n- test-node" > ICC/INDEX.md

# Create source file
echo "# Test Repository" > README.md

# Commit everything
git add .
git commit -m "Initial commit"
```

#### 1.2 Test Valid Transition

```bash
# Transition to current with complete evidence
python3 <your-repo>/research/icc/semantic-query/transition.py \
  /tmp/icc-test/repo \
  test-node \
  current \
  --evidence '{
    "timestamp": "2026-12-10T12:00:00Z",
    "sources_checked": ["README.md"],
    "verifier": "test-agent",
    "notes": "Verified README.md content matches node description"
  }'
```

**Expected Output:**
```
SUCCESS: test-node validity transitioned from 'unverified' to 'current'
Evidence recorded in ICC/transition-log.json
```

**Verify:**
```bash
# Check that manifest was updated
cat /tmp/icc-test/repo/ICC/manifest.json | grep '"validity": "current"'

# Check that transition log was created
cat /tmp/icc-test/repo/ICC/transition-log.json
```

#### 1.3 Test Invalid Transition (Should Fail)

```bash
# Try to transition without sources_checked (should fail)
python3 <your-repo>/research/icc/semantic-query/transition.py \
  /tmp/icc-test/repo \
  test-node \
  current \
  --evidence '{
    "timestamp": "2026-12-10T12:00:00Z",
    "verifier": "test-agent"
  }'
```

**Expected Output:**
```
FAILED: test-node validity transition failed:
  - cannot transition to 'current' without sources_checked in evidence
```

**Exit Code:** 1 (failure)

#### 1.4 Test Dry-Run Mode

```bash
# Dry-run should validate without making changes
python3 <your-repo>/research/icc/semantic-query/transition.py \
  /tmp/icc-test/repo \
  test-node \
  unverified \
  --evidence '{
    "timestamp": "2026-12-10T12:00:00Z",
    "reason": "Testing regression"
  }' \
  --dry-run
```

**Expected Output:**
```
SUCCESS: test-node validity transitioned from 'current' to 'unverified'
(dry-run: no changes made)
```

**Verify:** Manifest should NOT be changed.

---

### Test 2: Overlay Validator

**Objective:** Verify that overlay states are validated against actual Git working tree.

#### 2.1 Test Clean Overlay with Clean Tree

```bash
# Ensure working tree is clean
cd /tmp/icc-test/repo
git status  # Should show "nothing to commit, working tree clean"

# Validate overlay
python3 <your-repo>/research/icc/semantic-query/overlay_validator.py \
  /tmp/icc-test/repo \
  test-node \
  --json
```

**Expected Output:**
```json
{
  "valid": true,
  "declared_overlay": "unknown",
  "actual_state": "clean",
  "mismatches": [],
  "recommendation": "Overlay is 'unknown', no validation needed"
}
```

#### 2.2 Test Clean Overlay with Dirty Tree (Should Fail)

```bash
# First, update manifest to have clean overlay
python3 -c "
import json
manifest = json.load(open('/tmp/icc-test/repo/ICC/manifest.json'))
manifest['nodes'][0]['state']['overlay'] = 'clean'
json.dump(manifest, open('/tmp/icc-test/repo/ICC/manifest.json', 'w'), indent=2)
"

# Modify a source file (make tree dirty)
echo "# Modified" >> /tmp/icc-test/repo/README.md

# Validate overlay (should fail)
python3 <your-repo>/research/icc/semantic-query/overlay_validator.py \
  /tmp/icc-test/repo \
  test-node \
  --json
```

**Expected Output:**
```json
{
  "valid": false,
  "declared_overlay": "clean",
  "actual_state": "dirty",
  "mismatches": [
    "declared overlay is 'clean' but actual state is 'dirty'"
  ],
  "recommendation": "Update overlay to reflect actual state, or clean working tree"
}
```

**Exit Code:** 1 (failure)

#### 2.3 Test Unknown Overlay (Always Valid)

```bash
# Update manifest to have unknown overlay
python3 -c "
import json
manifest = json.load(open('/tmp/icc-test/repo/ICC/manifest.json'))
manifest['nodes'][0]['state']['overlay'] = 'unknown'
json.dump(manifest, open('/tmp/icc-test/repo/ICC/manifest.json', 'w'), indent=2)
"

# Validate overlay (should pass even with dirty tree)
python3 <your-repo>/research/icc/semantic-query/overlay_validator.py \
  /tmp/icc-test/repo \
  test-node \
  --json
```

**Expected Output:**
```json
{
  "valid": true,
  "declared_overlay": "unknown",
  "actual_state": "dirty",
  "mismatches": [],
  "recommendation": "Overlay is 'unknown', no validation needed"
}
```

---

### Test 3: Report Reconciler

**Objective:** Verify that report/manifest conflicts are detected.

#### 3.1 Create a Conflicting Report

```bash
# Create a report that claims node is unverified (but manifest says current)
cat > /tmp/icc-test/repo/ICC/TEST_REPORT.md <<EOF
# Test Report

Node test-node is unverified.

This report is for testing purposes.
EOF
```

#### 3.2 Run Reconciler (Should Detect Conflict)

```bash
python3 <your-repo>/research/icc/semantic-query/report_reconciler.py \
  /tmp/icc-test/repo \
  --reports ICC/TEST_REPORT.md \
  --json
```

**Expected Output:**
```json
{
  "consistent": false,
  "conflicts": [
    {
      "node_id": "test-node",
      "report_claim": "validity: unverified",
      "manifest_state": "validity: current",
      "severity": "error",
      "message": "Validity conflict for test-node: report says unverified, manifest says current"
    }
  ],
  "recommendations": [
    "Resolve 1 error-level conflict(s) before proceeding",
    "Update either the reports or the manifest to achieve consistency"
  ]
}
```

**Exit Code:** 1 (failure)

#### 3.3 Resolve Conflict and Re-Test

```bash
# Update manifest to match report
python3 <your-repo>/research/icc/semantic-query/transition.py \
  /tmp/icc-test/repo \
  test-node \
  unverified \
  --evidence '{
    "timestamp": "2026-12-10T12:00:00Z",
    "reason": "Aligning with report"
  }'

# Run reconciler again (should pass)
python3 <your-repo>/research/icc/semantic-query/report_reconciler.py \
  /tmp/icc-test/repo \
  --reports ICC/TEST_REPORT.md \
  --json
```

**Expected Output:**
```json
{
  "consistent": true,
  "conflicts": [],
  "recommendations": []
}
```

**Exit Code:** 0 (success)

---

### Test 4: Dispatch Orchestrator

**Objective:** Verify that dispatch orchestrator achieves convergence with unchanged sources.

#### 4.1 Reset Test Repository

```bash
# Clean up and recreate
rm -rf /tmp/icc-test/repo
mkdir -p /tmp/icc-test/repo
cd /tmp/icc-test/repo

git init
git config user.email "test@test.com"
git config user.name "Test"

mkdir -p ICC/context

cat > ICC/manifest.json <<EOF
{
  "version": "2.0",
  "baseline": null,
  "nodes": [
    {
      "id": "node1",
      "file": "context/node1.md",
      "parent": null,
      "children": [],
      "connectors": [],
      "sources": ["src1.txt"],
      "state": {
        "baseline": null,
        "overlay": "unknown",
        "validity": "unverified"
      }
    }
  ]
}
EOF

echo "# Node 1" > ICC/context/node1.md
echo "# ICC Index\n- node1" > ICC/INDEX.md
echo "content1" > src1.txt

git add .
git commit -m "Initial commit"
```

#### 4.2 Run Dispatch Orchestrator

```bash
python3 <your-repo>/research/icc/semantic-query/dispatch.py \
  /tmp/icc-test/repo \
  --json
```

**Expected Output:**
```json
{
  "operations_executed": 0,
  "operations_remaining": 0,
  "completed": [
    {
      "node_id": null,
      "action": "check_convergence",
      "status": "success",
      "evidence": {
        "message": "No maintenance required. All nodes current."
      }
    }
  ],
  "next_actions": [],
  "converged": true
}
```

**Key Validation:** `operations_executed = 0` and `converged = true`

#### 4.3 Test with Source Change

```bash
# Modify source file
echo "modified content" >> /tmp/icc-test/repo/src1.txt

# Run dispatch orchestrator
python3 <your-repo>/research/icc/semantic-query/dispatch.py \
  /tmp/icc-test/repo \
  --json
```

**Expected Output:**
```json
{
  "operations_executed": 1,
  "operations_remaining": 0,
  "completed": [
    {
      "node_id": "node1",
      "action": "verify semantic facts against updated source",
      "status": "skipped",
      "evidence": {
        "message": "Sources changed: ['src1.txt']. Manual verification required."
      }
    }
  ],
  "next_actions": [],
  "converged": true
}
```

**Key Validation:** Operation is skipped (not auto-transitioned) because sources changed.

---

## Expected Outcomes

### Success Criteria

Your downstream repository is ready for adoption if:

1. ✅ **All four interfaces execute without errors**
   - No import errors
   - No missing dependencies
   - No permission issues

2. ✅ **Validity transitions work correctly**
   - Valid transitions succeed with evidence
   - Invalid transitions are rejected
   - Transition logs are created

3. ✅ **Overlay validation detects mismatches**
   - Clean overlay + clean tree = PASS
   - Clean overlay + dirty tree = FAIL
   - Unknown overlay always passes

4. ✅ **Report reconciliation detects conflicts**
   - Conflicting reports are flagged
   - Consistent reports pass
   - Recommendations are provided

5. ✅ **Dispatch orchestrator achieves convergence**
   - Unchanged sources = immediate convergence
   - Changed sources = operations skipped (manual verification required)
   - Bounded operations respected

### Performance Expectations

- **Transition engine:** < 1 second per transition
- **Overlay validator:** < 2 seconds per node
- **Report reconciler:** < 5 seconds for typical reports
- **Dispatch orchestrator:** < 30 seconds for 10 operations

If performance is significantly worse, investigate:
- Large manifest files (consider splitting)
- Large repositories (consider .gitignore for non-ICC files)
- Slow Git operations (check repository size and history)

## Troubleshooting

### Issue: "ModuleNotFoundError: No module named 'planner'"

**Cause:** The dispatch orchestrator imports from planner.py which must be in the same directory.

**Solution:** Ensure all interface files are in the same directory:
```bash
ls <your-repo>/research/icc/semantic-query/*.py
# Should include: transition.py, overlay_validator.py, report_reconciler.py, dispatch.py, planner.py
```

### Issue: "manifest.json not found"

**Cause:** The repository doesn't have an ICC directory or manifest.

**Solution:** Create the ICC structure:
```bash
mkdir -p <your-repo>/ICC/context
# Create manifest.json and INDEX.md
```

### Issue: "node 'X' not found in manifest"

**Cause:** The node ID doesn't exist in the manifest.

**Solution:** Check available nodes:
```bash
python3 -c "import json; m=json.load(open('<your-repo>/ICC/manifest.json')); print([n['id'] for n in m['nodes']])"
```

### Issue: Overlay validator always returns "dirty"

**Cause:** There are untracked or modified files in the repository.

**Solution:** Check Git status:
```bash
cd <your-repo>
git status
git diff --name-only
git ls-files --others --exclude-standard
```

Clean up or add files to .gitignore as appropriate.

### Issue: Report reconciler doesn't detect conflicts

**Cause:** The report format doesn't match the expected patterns.

**Solution:** Check that your reports use patterns like:
- "node X is current/unverified/partial/stale"
- "node X has overlay clean/unknown/audited"
- "all nodes are unverified/current"

If your reports use different formats, you may need to extend the parsing logic.

## Success Criteria for Downstream Adoption

Your repository is ready for production adoption when:

1. ✅ All tests pass in your environment
2. ✅ Performance meets expectations
3. ✅ Team understands how to use the interfaces
4. ✅ Integration with existing workflows is planned
5. ✅ Rollback plan is documented
6. ✅ Owner authorization is obtained

## Next Steps

After successful testing:

1. **Document your results** — Record test outcomes and any issues encountered
2. **Plan integration** — Determine how to integrate interfaces into your maintenance workflow
3. **Train team members** — Ensure everyone understands the new interfaces
4. **Request authorization** — Obtain owner approval for production adoption
5. **Deploy gradually** — Start with pilot repositories before full rollout

## Support

For issues or questions:

1. Review the FINAL-REPORT.md for detailed background
2. Check the M6-TEST-REPORT.md for test results
3. Examine the interface source code for implementation details
4. Contact the operation_cwal maintainers for assistance

---

**Instructions Status:** COMPLETE  
**Package Status:** WORK_PACKAGE_READY  
**Next Step:** Execute tests in your downstream repository and report results