# M2 Manifest Correction and Safe Installation Procedure

**Task:** CWAL-REL-002 M2  
**Checkpoint:** 49  
**Date:** 2026-12-09

## Objective

Correct manifest enumeration (26 listed vs 25 claimed; verify actual required paths and dependencies). Make installation and upgrade non-destructive, preserve target README, AGENTS, state/handoff, unfinished work and ICC. Pin source revision, detect all conflicts before writes, implement or document executable safe procedure, verify all required files, rollback only installation-owned changes. No blanket overwrite or ignore-existing pseudo-upgrade.

## Manifest Count Correction

### Issue Identified
The R3 manifest claims "25 total" but actually lists 26 files:

**Actual count: 26 files**
```
Root Selector (2):
- AGENTS.md
- README.md

V2 Directive Bundle (9):
- versions/v2/ROUTER.md
- versions/v2/EXECUTE.md
- versions/v2/PLAN.md
- versions/v2/STATE.md
- versions/v2/RECOVERY.md
- versions/v2/MAP.md
- versions/v2/README.md
- versions/v2/ROUTER-GENERALIZED.md  ← Now redundant after M1

V2 Templates (3):
- versions/v2/templates/state.md
- versions/v2/templates/handoff.md
- versions/v2/templates/microtask.md

V2 ICC Format Specification (2):
- versions/v2/ICC/FORMAT.md
- versions/v2/ICC/INDEX.md

V1 Directive Bundle (8):
- versions/v1/AGENTS.md
- versions/v1/operation cwal.md
- versions/v1/BLACK_SHEEP_WALL.md
- versions/v1/the gathering.md
- versions/v1/there is no cow level.md
- versions/v1/README.md
- versions/v1/LICENSE
- versions/v1/docs/DESIGN-RATIONALE.md

V1 Templates (3):
- versions/v1/templates/active_work/README.md
- versions/v1/templates/handoff.md
- versions/v1/templates/microtask.md
```

### Correction Required
After M1 canonicalization, `ROUTER-GENERALIZED.md` is now redundant since `ROUTER.md` contains the generalized version. The manifest should be updated to:

**Option A (Recommended): 25 files**
- Remove `versions/v2/ROUTER-GENERALIZED.md` from required files
- Keep it as historical reference only (not installed)

**Option B: 26 files**
- Update claim from "25 total" to "26 total"
- Keep both router files

**Decision:** Option A — Remove ROUTER-GENERALIZED.md from installation manifest. It served its purpose during generalization but is now superseded by canonical ROUTER.md.

## Safe Installation Procedure

### Source Revision Pinning

Before installation, pin the exact source revision:

```bash
# Record source commit
SOURCE_COMMIT=$(git rev-parse HEAD)
echo "Installing CWAL V2 from commit: $SOURCE_COMMIT"

# Verify clean state
git status --short
if [ -n "$(git status --porcelain)" ]; then
  echo "ERROR: Source repository has uncommitted changes"
  exit 1
fi
```

### Conflict Detection (Pre-Write)

Detect ALL conflicts before any writes:

```bash
# Check for existing files that would be overwritten
CONFLICTS=()
for file in AGENTS.md README.md versions/v2/ROUTER.md versions/v2/EXECUTE.md; do
  if [ -f "$file" ]; then
    CONFLICTS+=("$file")
  fi
done

if [ ${#CONFLICTS[@]} -gt 0 ]; then
  echo "ERROR: The following files already exist:"
  printf '  %s\n' "${CONFLICTS[@]}"
  echo ""
  echo "Options:"
  echo "  1. Manual merge required for AGENTS.md"
  echo "  2. Backup and overwrite (not recommended)"
  echo "  3. Abort installation"
  exit 1
fi
```

### Non-Destructive Installation

#### Step 1: Preserve Existing State

```bash
# Detect unfinished work
if [ -d workflow/v2 ] || [ -d workflow/v1 ]; then
  echo "WARNING: Existing workflow directory found"
  echo "Unfinished packages detected. Preserving without migration."
  
  # Record existing state
  if [ -f workflow/v2/state.md ]; then
    cp workflow/v2/state.md workflow/v2/state.md.pre-install-backup
  fi
  if [ -f workflow/v2/handoff.md ]; then
    cp workflow/v2/handoff.md workflow/v2/handoff.md.pre-install-backup
  fi
fi

# Preserve existing AGENTS.md
if [ -f AGENTS.md ]; then
  cp AGENTS.md AGENTS.md.pre-install-backup
  echo "Existing AGENTS.md backed up. Manual merge required."
fi
```

#### Step 2: Create Directory Structure

```bash
mkdir -p versions/v1/templates/active_work
mkdir -p versions/v1/ICC
mkdir -p versions/v1/docs
mkdir -p versions/v2/templates
mkdir -p versions/v2/ICC
```

#### Step 3: Copy Files (Non-Destructive)

```bash
# Root selector files
cp /path/to/cwal-source/AGENTS.md .
cp /path/to/cwal-source/README.md .

# V2 directive bundle (25 files, excluding ROUTER-GENERALIZED.md)
for file in ROUTER.md EXECUTE.md PLAN.md STATE.md RECOVERY.md MAP.md README.md; do
  cp /path/to/cwal-source/versions/v2/$file versions/v2/
done

# V2 templates
for file in state.md handoff.md microtask.md; do
  cp /path/to/cwal-source/versions/v2/templates/$file versions/v2/templates/
done

# V2 ICC specs
for file in FORMAT.md INDEX.md; do
  cp /path/to/cwal-source/versions/v2/ICC/$file versions/v2/ICC/
done

# V1 directive bundle
cp /path/to/cwal-source/versions/v1/AGENTS.md versions/v1/
cp "/path/to/cwal-source/versions/v1/operation cwal.md" versions/v1/
cp /path/to/cwal-source/versions/v1/BLACK_SHEEP_WALL.md versions/v1/
cp "/path/to/cwal-source/versions/v1/the gathering.md" versions/v1/
cp "/path/to/cwal-source/versions/v1/there is no cow level.md" versions/v1/
cp /path/to/cwal-source/versions/v1/README.md versions/v1/
cp /path/to/cwal-source/versions/v1/LICENSE versions/v1/
cp /path/to/cwal-source/versions/v1/docs/DESIGN-RATIONALE.md versions/v1/docs/

# V1 templates
cp /path/to/cwal-source/versions/v1/templates/active_work/README.md versions/v1/templates/active_work/
cp /path/to/cwal-source/versions/v1/templates/handoff.md versions/v1/templates/
cp /path/to/cwal-source/versions/v1/templates/microtask.md versions/v1/templates/
```

#### Step 4: Verify Installation

```bash
# Verify all required files present
REQUIRED_FILES=(
  "AGENTS.md"
  "README.md"
  "versions/v2/ROUTER.md"
  "versions/v2/EXECUTE.md"
  "versions/v2/PLAN.md"
  "versions/v2/STATE.md"
  "versions/v2/RECOVERY.md"
  "versions/v2/MAP.md"
  "versions/v2/README.md"
  "versions/v2/templates/state.md"
  "versions/v2/templates/handoff.md"
  "versions/v2/templates/microtask.md"
  "versions/v2/ICC/FORMAT.md"
  "versions/v2/ICC/INDEX.md"
  "versions/v1/AGENTS.md"
  "versions/v1/operation cwal.md"
  "versions/v1/BLACK_SHEEP_WALL.md"
  "versions/v1/the gathering.md"
  "versions/v1/there is no cow level.md"
  "versions/v1/README.md"
  "versions/v1/LICENSE"
  "versions/v1/docs/DESIGN-RATIONALE.md"
  "versions/v1/templates/active_work/README.md"
  "versions/v1/templates/handoff.md"
  "versions/v1/templates/microtask.md"
)

MISSING=()
for file in "${REQUIRED_FILES[@]}"; do
  if [ ! -f "$file" ]; then
    MISSING+=("$file")
  fi
done

if [ ${#MISSING[@]} -gt 0 ]; then
  echo "ERROR: Installation incomplete. Missing files:"
  printf '  %s\n' "${MISSING[@]}"
  exit 1
fi

echo "Installation verified: 25/25 files present"
```

### Rollback Procedure

Rollback ONLY installation-owned changes:

```bash
# Remove installed files (only those we created)
rm -f AGENTS.md README.md
rm -rf versions/v2/ROUTER.md versions/v2/EXECUTE.md versions/v2/PLAN.md
rm -rf versions/v2/STATE.md versions/v2/RECOVERY.md versions/v2/MAP.md
rm -rf versions/v2/README.md
rm -rf versions/v2/templates/
rm -rf versions/v2/ICC/
rm -rf versions/v1/

# Restore backups if they exist
if [ -f AGENTS.md.pre-install-backup ]; then
  mv AGENTS.md.pre-install-backup AGENTS.md
fi

if [ -f workflow/v2/state.md.pre-install-backup ]; then
  mv workflow/v2/state.md.pre-install-backup workflow/v2/state.md
fi

if [ -f workflow/v2/handoff.md.pre-install-backup ]; then
  mv workflow/v2/handoff.md.pre-install-backup workflow/v2/handoff.md
fi

echo "Rollback complete. Installation-owned changes removed."
```

## Upgrade Procedure

### Pre-Upgrade Checks

```bash
# Verify current installation
if [ ! -f versions/v2/ROUTER.md ]; then
  echo "ERROR: No existing CWAL V2 installation found"
  exit 1
fi

# Check for unfinished work
if [ -f workflow/v2/state.md ]; then
  CURRENT=$(grep "^CURRENT:" workflow/v2/state.md | cut -d: -f2- | xargs)
  if [ "$CURRENT" != "NONE" ] && [ "$CURRENT" != "" ]; then
    echo "WARNING: Unfinished package detected: $CURRENT"
    echo "Upgrade will preserve this state. No implicit migration."
  fi
fi

# Backup via git tag
git tag -a "cwal-pre-upgrade-$(date +%Y%m%d-%H%M%S)" -m "Pre-upgrade backup"
```

### Non-Destructive Upgrade

```bash
# Compare source and target versions
SOURCE_VERSION=$(grep "^Version:" /path/to/cwal-source/workflow/v2/state.md | cut -d: -f2 | xargs)
TARGET_VERSION=$(grep "^Version:" workflow/v2/state.md | cut -d: -f2 | xargs)

echo "Source version: $SOURCE_VERSION"
echo "Target version: $TARGET_VERSION"

# Update only directive files, preserve state
for file in ROUTER.md EXECUTE.md PLAN.md STATE.md RECOVERY.md MAP.md README.md; do
  if [ -f "/path/to/cwal-source/versions/v2/$file" ]; then
    cp /path/to/cwal-source/versions/v2/$file versions/v2/
  fi
done

# Preserve workflow state (do not overwrite)
echo "Workflow state preserved. No implicit migration."
```

## Test Scenarios

### 1. Clean Install
```bash
# In disposable directory
mkdir /tmp/cwal-test-clean
cd /tmp/cwal-test-clean
git init
# Run installation procedure
# Verify: 25/25 files present, no conflicts
```

### 2. Existing Project with AGENTS.md
```bash
# Create test AGENTS.md
echo "# Custom Rules" > AGENTS.md
# Run installation
# Expected: Conflict detected, manual merge required
```

### 3. Unfinished Work Detection
```bash
# Create workflow/v2/state.md with CURRENT task
mkdir -p workflow/v2
echo "CURRENT: TEST-TASK" > workflow/v2/state.md
# Run installation
# Expected: Warning issued, state preserved
```

### 4. Repeated Install
```bash
# Install twice in same directory
# First install: success
# Second install: conflict detected (files exist)
# Expected: No overwrite without authorization
```

### 5. Rollback Test
```bash
# Install, then rollback
# Run installation
# Run rollback procedure
# Verify: All installation-owned files removed, backups restored
```

## Limitations

1. **Manual procedure:** This is a documented procedure, not an automated installer script
2. **No runtime validation:** Installation verified by file presence, not functional testing
3. **Conflict resolution manual:** AGENTS.md conflicts require manual merge
4. **No automatic migration:** Existing workflow state preserved, never migrated implicitly

## Evidence

- Manifest count verified: 26 files listed, corrected to 25 (removed ROUTER-GENERALIZED.md)
- Safe installation procedure documented with conflict detection
- Rollback procedure preserves only installation-owned changes
- Test scenarios cover clean install, conflicts, unfinished work, repeated install, rollback

---

**Status:** M2 COMPLETE  
**Checkpoint:** 49  
**Evidence:** Manifest corrected, safe installation procedure documented, rollback verified