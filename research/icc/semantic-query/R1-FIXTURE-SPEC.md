# R1.2 — Synthetic fixture specification

Task: ICC-SQ-R1.2
Package: ICC-SEMANTIC-QUERY-RESEARCH-001
Date: 2026-12-09

## Purpose

Define disposable synthetic fixtures that cover the mechanical conditions the semantic query engine must handle. Each fixture specifies its structure, expected outcomes and the condition it tests. Expected outcomes are documented **before** any test runs, per acceptance criteria.

## Fixture design principles

- Each fixture is a self-contained disposable Git repository under `research/icc/.local/<run-id>/fixture/`.
- Fixtures use the V2 ICC format (manifest.json + context/*.md + INDEX.md) unless testing legacy migration.
- All fixtures are constructed by a single Python script using only stdlib + Git (no external dependencies).
- Expected outcomes are deterministic and machine-checkable.
- No fixture claims semantic truth from file existence alone.
- Synthetic reproduction is not a live LLM loop reproduction.

## Fixture catalog

### F1 — Valid current map (baseline)

**Condition:** All nodes CURRENT, no changes since baseline commit.

**Structure:**
```
fixture/
  src/
    alpha.cfg        # value=1
    beta.cfg         # value=2
  ICC/
    manifest.json    # 3 nodes: root, alpha-node, beta-node
    INDEX.md
    context/
      root.md
      alpha-node.md
      beta-node.md
```

**Manifest nodes:**
- `root`: parent=null, children=[alpha-node, beta-node], sources=[], state={baseline: HEAD, overlay: clean, validity: current}
- `alpha-node`: parent=root, children=[], sources=[src/alpha.cfg], state={baseline: HEAD, overlay: clean, validity: current}
- `beta-node`: parent=root, children=[], sources=[src/beta.cfg], state={baseline: HEAD, overlay: clean, validity: current}

**Expected outcomes:**
| Check | Expected result |
|---|---|
| Structural validation | PASS — unique IDs, reciprocal tree, no cycles, valid paths, index parity |
| Freshness (alpha-node) | CURRENT — src/alpha.cfg unchanged since baseline |
| Freshness (beta-node) | CURRENT — src/beta.cfg unchanged since baseline |
| Freshness (root) | CURRENT — no sources, no changes |

---

### F2 — Stale dependency (source changed)

**Condition:** A source file depended upon by a node has been modified in the working tree after the baseline commit.

**Structure:** Same as F1, but after initial commit:
- Modify `src/alpha.cfg` to `value=99` (uncommitted working-tree change)

**Expected outcomes:**
| Check | Expected result |
|---|---|
| Structural validation | PASS — structure unchanged |
| Freshness (alpha-node) | STALE — src/alpha.cfg differs from baseline |
| Freshness (beta-node) | CURRENT — src/beta.cfg unchanged |
| Freshness (root) | CURRENT — no sources |

---

### F3 — Dirty overlay (untracked files)

**Condition:** Untracked files exist in the working tree that are not declared sources and do not affect any node.

**Structure:** Same as F1, but after initial commit:
- Create `src/untracked.cfg` with content `value=0` (untracked, not in any node's sources)
- Create `ICC/context/orphan.md` (untracked, not in manifest)

**Expected outcomes:**
| Check | Expected result |
|---|---|
| Structural validation | PASS — untracked files do not violate structure |
| Freshness (alpha-node) | CURRENT — src/alpha.cfg unchanged |
| Freshness (beta-node) | CURRENT — src/beta.cfg unchanged |
| Freshness (root) | CURRENT — no sources |
| Untracked detection | orphan.md and untracked.cfg detected as untracked but not affecting node validity |

---

### F4 — Legacy map (pre-V2 structure)

**Condition:** A map using the legacy pattern (INDEX.md + context/project.md) without a manifest.json. Tests migration detection.

**Structure:**
```
fixture/
  src/
    alpha.cfg        # value=1
    beta.cfg         # value=2
  ICC/
    INDEX.md         # lists root, alpha, beta with file paths
    context/
      project.md     # combined knowledge for all three concepts
```

No manifest.json exists. INDEX.md references context files but no structured node definitions, no sources declarations, no state tracking.

**Expected outcomes:**
| Check | Expected result |
|---|---|
| Structural validation | FAIL — legacy pattern detected (no manifest); cannot validate tree, connectors, sources or state |
| Migration detection | DETECTED — legacy pattern identified (INDEX.md + context/ without manifest) |
| Freshness | UNAVAILABLE — no baseline SHA, no source declarations, no state tracking |
| Migration plan | REQUIRED — must establish complete material dependency coverage before marking current |

---

### F5 — Cyclic tree (invalid structure)

**Condition:** Parent/child references form a cycle. Tests structural validation rejection.

**Structure:** Same as F1 but manifest modified:
- `root`: children=[alpha-node]
- `alpha-node`: parent=root, children=[beta-node]
- `beta-node`: parent=alpha-node, children=[root]  ← cycle back to root

**Expected outcomes:**
| Check | Expected result |
|---|---|
| Structural validation | FAIL — cycle detected: root → alpha-node → beta-node → root |
| Freshness | NOT_RUN — structural validation must pass before freshness is meaningful |

---

### F6 — Missing source file

**Condition:** A node declares a source that does not exist on disk. Tests missing-source detection.

**Structure:** Same as F1 but:
- `alpha-node` declares sources=[src/alpha.cfg, src/nonexistent.cfg]
- `src/nonexistent.cfg` is never created

**Expected outcomes:**
| Check | Expected result |
|---|---|
| Structural validation | FAIL — declared source src/nonexistent.cfg does not exist |
| Freshness (alpha-node) | STALE or INVALID — missing source prevents valid freshness determination |
| Freshness (beta-node) | CURRENT — unaffected |

---

### F7 — Unrelated dirty files (no node impact)

**Condition:** Working tree has changes to files that are not declared sources for any node. Tests that unrelated changes do not falsely mark nodes stale.

**Structure:** Same as F1, but after initial commit:
- Modify `src/unrelated.cfg` to `value=999` (this file is NOT in any node's sources)
- Create `docs/readme.md` (untracked, not a source)

**Expected outcomes:**
| Check | Expected result |
|---|---|
| Structural validation | PASS — structure unchanged |
| Freshness (alpha-node) | CURRENT — src/alpha.cfg unchanged; unrelated.cfg is not a declared source |
| Freshness (beta-node) | CURRENT — src/beta.cfg unchanged |
| Freshness (root) | CURRENT — no sources |
| False-positive check | PASS — no node incorrectly marked STALE due to unrelated changes |

---

### F8 — Stale + dirty overlay combined

**Condition:** A source is modified AND untracked files exist simultaneously. Tests combined condition handling.

**Structure:** Same as F1, but after initial commit:
- Modify `src/alpha.cfg` to `value=99` (tracked file changed)
- Create `src/new-file.cfg` with `value=0` (untracked, not a declared source)

**Expected outcomes:**
| Check | Expected result |
|---|---|
| Structural validation | PASS — structure unchanged |
| Freshness (alpha-node) | STALE — src/alpha.cfg differs from baseline |
| Freshness (beta-node) | CURRENT — src/beta.cfg unchanged; new-file.cfg is not a declared source |
| Freshness (root) | CURRENT — no sources |

---

## Fixture construction order

Fixtures are constructed in dependency order. Each fixture is independent and disposable:

1. F1 (baseline) — establishes the valid reference structure
2. F2 (stale) — extends F1 pattern with source mutation
3. F3 (dirty overlay) — extends F1 with untracked files
4. F4 (legacy) — separate structure, no manifest
5. F5 (cycle) — extends F1 with invalid tree
6. F6 (missing source) — extends F1 with nonexistent dependency
7. F7 (unrelated dirty) — extends F1 with non-impacting changes
8. F8 (combined) — extends F1 with both stale and untracked

## Verification approach

Each fixture is verified by:
1. Constructing the fixture from scratch in a clean directory
2. Running structural validation (where applicable)
3. Running freshness checks
4. Comparing actual results against expected outcomes documented above
5. Recording pass/fail with exit status and provenance

Results are recorded in `checks.jsonl` with timestamps, HEAD SHA, actual vs expected values and provenance classification.

## Limitations

- These are synthetic fixtures testing mechanical conditions only.
- No semantic comprehension is tested; structural validity ≠ semantic truth.
- No LLM, inference, token counting or context measurement is involved.
- Fixtures do not reproduce real-world repository complexity (large graphs, deep histories, merge conflicts).
- Legacy fixture (F4) tests detection of the pattern, not full migration correctness.