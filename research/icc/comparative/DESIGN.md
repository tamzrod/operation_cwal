# Comparative fixture design (no expected answers)

This document describes the fixture at design level. It deliberately contains **no expected
stale sets and no exact mutation paths**; those are operator-only in
[`operator/EXPECTED.md`](operator/EXPECTED.md). See [`AMENDMENT-001.md`](AMENDMENT-001.md).

## Shape

The fixture is deliberately larger than the pilot's three-node map: five subsystems, two
cross-module composite nodes, and four controlled stale scenarios. It is disposable per run and
built by `harness.py`.

- Nine nodes in a root-plus-two-level tree.
- Five subsystem leaves.
- Two composite nodes that combine facts from more than one subsystem.
- One node file per node, a manifest and an index, committed into the fixture for arms B and C.

The exposed map is a cache. Ground truth is always the fixture source; the checker computes it
independently of the map and of any agent claim.

## Determinism and seeding

Per-run values are derived from `sha256(run_id)`, so the tracked harness reveals the derivation
but not the answers. The same run ID always rebuilds the same fixture. The fixture baseline
commit uses fixed author/committer dates so the product-source baseline is identical across
arms with the same run content.

## Controlled stale scenarios

`harness.py mutate <run> --scenario <name>` applies exactly one pre-registered scenario to a
clean fixture: `relevant`, `cross`, `unrelated` or `untracked`. Two scenarios are negative
controls that must produce no stale nodes. Freshness compares each node's baseline against
tracked changes (`git diff --name-only --no-renames`) plus untracked paths
(`git ls-files --others --exclude-standard`).

The exact mutation paths and expected stale sets are intentionally not published here. They are
recorded in [`operator/EXPECTED.md`](operator/EXPECTED.md) and computed by the checker.

## Structural validation

`harness.py validate <run>` checks: unique node IDs, reciprocal parent/child, connectors target
existence, node files and declared sources exist, JSON/JSONL well-formedness, INDEX/manifest
parity, and participant-packet contents. A structural pass never certifies semantic truth.

## Scaling beyond this instrument version (planned, not implemented)

The following are designed but **not claimed implemented**; adding them must not be presented as
covered:

- rename/delete material sources (exercised via `--no-renames` name changes),
- dirty tracked overlay and divergent/unavailable baselines,
- multi-commit baselines per node,
- deeper subtree fan-out and additional subsystems,
- recovery/continuity variant (arm D) with and without CWAL checkpoint/recovery.

Until implemented and smoke-tested, do not cite coverage for these cases.
