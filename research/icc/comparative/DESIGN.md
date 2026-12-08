# Comparative fixture design

The fixture is deliberately larger than the pilot's three-node map: five
subsystems, two cross-module composite nodes, and four controlled stale
scenarios. It is disposable per run and built by `harness.py`.

## Graph (nine nodes)

```
root
├── transport        (retry)
├── storage          (timeout)
├── auth             (ttl)
├── billing          (currency)
├── scheduler
│   └── scheduler.jobs   (scheduler interval + storage timeout)  <- cross-module
└── gateway
    └── gateway.policy   (gateway cap + transport retry)        <- cross-module
```

## Dependency map (material sources)

| Node | Material sources | Meaning |
|---|---|---|
| root | — | subsystem navigation only |
| transport | `src/transport/config.cfg` | retry limit |
| storage | `src/storage/config.cfg` | timeout |
| auth | `src/auth/keys.cfg` | token ttl |
| billing | `src/billing/rates.cfg` | currency |
| scheduler | `src/scheduler/config.cfg` | interval |
| gateway | `src/gateway/config.cfg`, `src/transport/config.cfg`, `src/auth/keys.cfg` | composes retry + ttl |
| gateway.policy | `src/gateway/config.cfg`, `src/transport/config.cfg` | effective retry = min(transport retry, cap) |
| scheduler.jobs | `src/scheduler/config.cfg`, `src/storage/config.cfg` | cadence uses interval + timeout |

`gateway.policy` and `scheduler.jobs` are the cross-module nodes: a change in one
subsystem makes a node in another branch stale.

## Determinism and seeding

Per-run values are derived from `sha256(run_id)`, so the tracked harness reveals
the derivation but not the answers. The same run ID always rebuilds the same
fixture. The fixture baseline commit uses fixed author/committer dates so the
product-source baseline is identical across arms with the same run content.

## Controlled stale scenarios

`harness.py mutate <run> --scenario <name>` applies exactly one scenario to a
clean fixture. Freshness compares each node's baseline against tracked changes
(`git diff --name-only --no-renames`) plus untracked paths
(`git ls-files --others --exclude-standard`).

| Scenario | Mutation | Stale nodes |
|---|---|---|
| `relevant` | transport retry changes; unrelated docs edited | transport, gateway, gateway.policy |
| `cross` | auth ttl and storage timeout change | auth, gateway, storage, scheduler.jobs |
| `unrelated` | only unrelated docs edited | none (no false stale) |
| `untracked` | new untracked docs file | none (no false stale) |

The `unrelated` and `untracked` scenarios are negative controls: the correct
answer requires reporting **no** stale nodes.

## Structural validation

`harness.py validate <run>` checks: unique node IDs, reciprocal parent/child,
connectors target existence, node files and declared sources exist, JSON/JSONL
well-formedness, and INDEX/manifest parity. A structural pass never certifies
semantic truth.

## Scaling beyond this instrument version (planned, not implemented)

The following are designed but **not claimed implemented**; adding them must not
be presented as covered:

- rename/delete material sources (exercised via `--no-renames` name changes),
- dirty tracked overlay and divergent/unavailable baselines,
- multi-commit baselines per node,
- deeper subtree fan-out and additional subsystems,
- recovery/continuity variant (arm D) with and without CWAL checkpoint/recovery.

Until implemented and smoke-tested, do not cite coverage for these cases.
