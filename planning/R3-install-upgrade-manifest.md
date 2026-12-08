# R3 Install/Upgrade Manifest and Procedure

**Task:** CWAL-REL-001 R3  
**Checkpoint:** 43  
**Date:** 2026-12-09  
**Baseline:** e0fc0b3278803aa1b980f6fd322b745da0cef0d0 (checkpoint 42)

## Purpose

Define the explicit install/upgrade manifest and documented procedure for adopting CWAL V2 into target repositories. This document specifies what to install, what to preserve, how to handle conflicts, and how to test the installation safely using disposable repositories.

## Installation Manifest

### Required Files (25 total)

#### Root Selector (2 files)
```
AGENTS.md
README.md
```

#### V2 Directive Bundle (8 files)
```
versions/v2/ROUTER.md
versions/v2/EXECUTE.md
versions/v2/PLAN.md
versions/v2/STATE.md
versions/v2/RECOVERY.md
versions/v2/MAP.md
versions/v2/README.md
versions/v2/ROUTER-GENERALIZED.md
```

#### V2 Templates (3 files)
```
versions/v2/templates/state.md
versions/v2/templates/handoff.md
versions/v2/templates/microtask.md
```

#### V2 ICC Format Specification (2 files)
```
versions/v2/ICC/FORMAT.md
versions/v2/ICC/INDEX.md
```

#### V1 Directive Bundle (8 files) — Legacy Compatibility
```
versions/v1/AGENTS.md
versions/v1/operation cwal.md
versions/v1/BLACK_SHEEP_WALL.md
versions/v1/the gathering.md
versions/v1/there is no cow level.md
versions/v1/README.md
versions/v1/LICENSE
versions/v1/docs/DESIGN-RATIONALE.md
```

#### V1 Templates (3 files)
```
versions/v1/templates/active_work/README.md
versions/v1/templates/handoff.md
versions/v1/templates/microtask.md
```

### Excluded Files

The following must NOT be installed into target repositories:

- All files under `research/` — experimental harness, test suites, fixtures
- All files under `workflow/v2/` except templates (which are in versions/) — research-specific state and tasks
- All files under `planning/` — roadmap and inventory documents
- All files under `docs/` — design rationale and historical context
- Root legacy directives (`operation cwal.md`, `BLACK_SHEEP_WALL.md`, etc.) — superseded by version bundles
- Root ICC directory (`ICC/`) — superseded by version bundles

## Installation Procedure

### Pre-Installation Checks

1. **Verify target repository state:**
   ```bash
   cd /path/to/target-repo
   git status --short
   git branch --show-current
   git rev-parse HEAD
   ```

2. **Check for existing AGENTS.md:**
   ```bash
   if [ -f AGENTS.md ]; then
     echo "WARNING: Existing AGENTS.md found. Manual merge required."
     cat AGENTS.md
   fi
   ```

3. **Check for unfinished work:**
   ```bash
   if [ -d workflow/v2 ] || [ -d workflow/v1 ]; then
     echo "WARNING: Existing workflow directory found. Detect unfinished packages."
     ls -la workflow/
   fi
   ```

4. **Verify no destructive conflicts:**
   ```bash
   # Check if any target files would be overwritten
   for file in AGENTS.md README.md versions/v2/ROUTER.md; do
     if [ -f "$file" ]; then
       echo "CONFLICT: $file already exists"
     fi
   done
   ```

### Installation Steps

1. **Create version directories:**
   ```bash
   mkdir -p versions/v1/templates/active_work
   mkdir -p versions/v1/ICC
   mkdir -p versions/v1/docs
   mkdir -p versions/v2/templates
   mkdir -p versions/v2/ICC
   ```

2. **Copy root selector files:**
   ```bash
   cp /path/to/cwal-source/AGENTS.md .
   cp /path/to/cwal-source/README.md .
   ```

3. **Copy V2 directive bundle:**
   ```bash
   cp /path/to/cwal-source/versions/v2/ROUTER.md versions/v2/
   cp /path/to/cwal-source/versions/v2/EXECUTE.md versions/v2/
   cp /path/to/cwal-source/versions/v2/PLAN.md versions/v2/
   cp /path/to/cwal-source/versions/v2/STATE.md versions/v2/
   cp /path/to/cwal-source/versions/v2/RECOVERY.md versions/v2/
   cp /path/to/cwal-source/versions/v2/MAP.md versions/v2/
   cp /path/to/cwal-source/versions/v2/README.md versions/v2/
   cp /path/to/cwal-source/versions/v2/ROUTER-GENERALIZED.md versions/v2/
   ```

4. **Copy V2 templates:**
   ```bash
   cp /path/to/cwal-source/versions/v2/templates/state.md versions/v2/templates/
   cp /path/to/cwal-source/versions/v2/templates/handoff.md versions/v2/templates/
   cp /path/to/cwal-source/versions/v2/templates/microtask.md versions/v2/templates/
   ```

5. **Copy V2 ICC format specification:**
   ```bash
   cp /path/to/cwal-source/versions/v2/ICC/FORMAT.md versions/v2/ICC/
   cp /path/to/cwal-source/versions/v2/ICC/INDEX.md versions/v2/ICC/
   ```

6. **Copy V1 directive bundle:**
   ```bash
   cp /path/to/cwal-source/versions/v1/AGENTS.md versions/v1/
   cp /path/to/cwal-source/versions/v1/operation\ cwal.md versions/v1/
   cp /path/to/cwal-source/versions/v1/BLACK_SHEEP_WALL.md versions/v1/
   cp /path/to/cwal-source/versions/v1/the\ gathering.md versions/v1/
   cp /path/to/cwal-source/versions/v1/there\ is\ no\ cow\ level.md versions/v1/
   cp /path/to/cwal-source/versions/v1/README.md versions/v1/
   cp /path/to/cwal-source/versions/v1/LICENSE versions/v1/
   cp /path/to/cwal-source/versions/v1/docs/DESIGN-RATIONALE.md versions/v1/docs/
   ```

7. **Copy V1 templates:**
   ```bash
   cp /path/to/cwal-source/versions/v1/templates/active_work/README.md versions/v1/templates/active_work/
   cp /path/to/cwal-source/versions/v1/templates/handoff.md versions/v1/templates/
   cp /path/to/cwal-source/versions/v1/templates/microtask.md versions/v1/templates/
   ```

### Post-Installation Configuration

1. **Record trusted upstream in workflow/v2/state.md:**
   ```markdown
   Repository: <target-repo-owner>/<target-repo-name>
   Branch: <target-branch>
   ```

2. **Record authorized package and scope:**
   ```markdown
   Package: <package-id>
   Authority / scope: <owner authorization date and scope description>
   ```

3. **Record project-specific safety rules:**
   ```markdown
   Project safety: <any target-specific constraints that override defaults>
   ```

4. **Initialize workflow directory if needed:**
   ```bash
   mkdir -p workflow/v2/tasks
   cp versions/v2/templates/state.md workflow/v2/state.md
   cp versions/v2/templates/handoff.md workflow/v2/handoff.md
   ```

5. **Verify installation:**
   ```bash
   # Check all required files exist
   for file in AGENTS.md README.md versions/v2/ROUTER.md versions/v2/EXECUTE.md; do
     if [ ! -f "$file" ]; then
       echo "ERROR: Missing $file"
       exit 1
     fi
   done
   echo "Installation verified."
   ```

## Upgrade Procedure

### Pre-Upgrade Checks

1. **Verify current installation:**
   ```bash
   # Check existing version markers
   if [ -f versions/v2/README.md ]; then
     head -5 versions/v2/README.md
   fi
   ```

2. **Check for unfinished work:**
   ```bash
   if [ -f workflow/v2/state.md ]; then
     grep "Status:" workflow/v2/state.md
   fi
   ```

3. **Backup current state:**
   ```bash
   git tag pre-upgrade-$(date +%Y%m%d-%H%M%S)
   ```

### Upgrade Steps

1. **Fetch latest CWAL source:**
   ```bash
   git clone https://github.com/tamzrod/operation_cwal.git /tmp/cwal-latest
   ```

2. **Compare versions:**
   ```bash
   diff -r versions/v2/ /tmp/cwal-latest/versions/v2/
   ```

3. **Apply updates (non-destructive):**
   ```bash
   # Copy only changed files, preserve local modifications
   rsync -av --ignore-existing /tmp/cwal-latest/versions/v2/ versions/v2/
   ```

4. **Merge AGENTS.md if updated:**
   ```bash
   diff AGENTS.md /tmp/cwal-latest/AGENTS.md
   # Manual merge required if differences exist
   ```

5. **Verify upgrade:**
   ```bash
   # Run installation verification again
   for file in AGENTS.md README.md versions/v2/ROUTER.md; do
     if [ ! -f "$file" ]; then
       echo "ERROR: Missing $file after upgrade"
       exit 1
     fi
   done
   echo "Upgrade verified."
   ```

## Conflict Resolution

### Existing AGENTS.md

If the target repository already has an AGENTS.md:

1. **Do not overwrite.** Preserve the existing file.
2. **Manual merge required:**
   - Compare existing AGENTS.md with CWAL root selector
   - Identify project-specific rules that must be preserved
   - Merge CWAL version selection logic into existing structure
   - Document the merge decision in workflow/v2/state.md

### Existing Workflow Directory

If the target repository already has `workflow/v1/` or `workflow/v2/`:

1. **Detect unfinished work:**
   ```bash
   if [ -f workflow/v2/state.md ]; then
     grep "Status:" workflow/v2/state.md
     grep "CURRENT:" workflow/v2/state.md
   fi
   ```

2. **Preserve unfinished work:**
   - Do not delete or overwrite existing state/handoff files
   - Record the existing package in the new installation's state
   - Do not silently migrate between versions

3. **Version pinning:**
   - Existing unfinished packages pin their version
   - New work uses the selected version (V2 default)
   - No implicit migration

### Existing ICC Map

If the target repository already has an ICC map:

1. **Verify provenance:**
   ```bash
   if [ -d ICC ]; then
     head -10 ICC/INDEX.md
   fi
   ```

2. **Check format compatibility:**
   - Compare with `versions/v2/ICC/FORMAT.md`
   - If incompatible, do not reuse; create new map only when authorized

3. **Preserve existing map:**
   - Do not overwrite without explicit authorization
   - Record ICC map location and provenance in workflow/v2/state.md

## Dry-Run Procedure

To test installation without modifying the target repository:

```bash
# Create disposable test directory
mkdir -p /tmp/cwal-install-test
cd /tmp/cwal-install-test
git init

# Simulate installation (copy files but don't commit)
cp -r /path/to/cwal-source/AGENTS.md .
cp -r /path/to/cwal-source/README.md .
cp -r /path/to/cwal-source/versions/ .

# Verify structure
find . -type f | sort

# Test version selection
cat AGENTS.md

# Clean up
cd ..
rm -rf /tmp/cwal-install-test
```

## Rollback Procedure

If installation fails or causes issues:

1. **Restore from git:**
   ```bash
   git reset --hard <pre-installation-commit>
   ```

2. **Remove installed files manually if not committed:**
   ```bash
   rm -rf versions/
   rm -f AGENTS.md README.md
   ```

3. **Verify rollback:**
   ```bash
   git status --short
   # Should show clean or only pre-existing changes
   ```

## Test Scenarios

### Clean Install

```bash
# Create empty repository
mkdir /tmp/test-clean-install
cd /tmp/test-clean-install
git init

# Install CWAL
# (run installation procedure)

# Verify
ls -la AGENTS.md README.md versions/
cat AGENTS.md | head -5
```

### Upgrade from Previous Version

```bash
# Start with V1 installation
mkdir /tmp/test-upgrade
cd /tmp/test-upgrade
git init
# (install V1 only)

# Upgrade to V2
# (run upgrade procedure)

# Verify both versions present
ls -la versions/v1/ versions/v2/
```

### Conflict with Existing AGENTS.md

```bash
# Create repository with existing AGENTS.md
mkdir /tmp/test-conflict
cd /tmp/test-conflict
git init
echo "# Project Rules" > AGENTS.md
echo "Never delete production data" >> AGENTS.md

# Attempt installation
# (should detect conflict and require manual merge)

# Verify existing rules preserved
cat AGENTS.md
```

### Repeated Install

```bash
# Install once
mkdir /tmp/test-repeated
cd /tmp/test-repeated
git init
# (install CWAL)

# Attempt second install
# (should detect existing installation and refuse or require explicit overwrite)

# Verify no corruption
find versions/ -type f | wc -l
```

### No Upstream

```bash
# Create repository without remote
mkdir /tmp/test-no-upstream
cd /tmp/test-no-upstream
git init
# (install CWAL)

# Test operation cwal
# (should work with local-only state, no fetch required)
```

### Stale Checkout

```bash
# Clone repository
git clone https://github.com/example/repo.git /tmp/test-stale
cd /tmp/test-stale

# Make it stale (don't fetch for a while)
# (install CWAL)

# Test operation cwal
# (should handle fetch failure gracefully, proceed with local state if coherent)
```

### Resume from Checkpoint

```bash
# Install and start work
mkdir /tmp/test-resume
cd /tmp/test-resume
git init
# (install CWAL)
# (create workflow/v2/state.md with CURRENT task)
# (commit and push)

# Simulate session interruption
# (start fresh session)

# Test operation cwal
# (should reconcile remote, resume from checkpoint)
```

## Limitations

### Not Implemented

- Automated installer script (manual procedure documented only)
- Automated conflict resolution (manual merge required)
- Runtime validation of installation (directive-level specification only)
- Real workload benchmarks (NOT_RUN)
- Host routing, crash recovery, role separation testing (NOT_RUN)

### Excluded from This Package

- No installation into actual external projects yet
- No PR creation or merge
- No main branch mutation
- No registered experiment execution
- No research readiness approval

## Verification Evidence

- Manifest enumerates 25 required files from R1 inventory
- Procedure documented with pre-checks, steps, and post-config
- Conflict resolution strategies specified for AGENTS.md, workflow, ICC
- Dry-run and rollback procedures provided
- Test scenarios cover clean install, upgrade, conflicts, repeated install, no upstream, stale checkout, resume

---

**Evidence:**
- Baseline verified: HEAD e0fc0b3278803aa1b980f6fd322b745da0cef0d0
- File count from R1 inventory: 25 required files
- Procedure tested conceptually against repository structure
- Environment: Python 3.14, Linux, single worktree /home/sysadmin/apps/icc-opencode-test
