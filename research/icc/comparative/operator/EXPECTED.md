# Operator-only expected answers and ground truth

**Do not read before both participant answer files are written.** This file exists so that
expected stale sets are not part of ordinary CWAL bootstrap, orientation or participant
instructions. `harness.py` computes the same ground truth directly from fixture source.

## 1. Material dependency map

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

`gateway.policy` and `scheduler.jobs` are the cross-module nodes: a change in one subsystem
makes a node in another branch stale.

## 2. Controlled mutations and expected stale sets

| Scenario | Mutation applied by `harness.py mutate` | Expected stale nodes |
|---|---|---|
| `relevant` | `src/transport/config.cfg` retry +5; `docs/legacy.md` edited | `gateway`, `gateway.policy`, `transport` |
| `cross` | `src/auth/keys.cfg` ttl −120; `src/storage/config.cfg` timeout +7 | `auth`, `gateway`, `scheduler.jobs`, `storage` |
| `unrelated` | only `docs/legacy.md` edited | none |
| `untracked` | new `docs/scratch.md` added | none |

Freshness is computed as `git diff --name-only --no-renames <baseline>` plus
`git ls-files --others --exclude-standard`, then each node is stale if any of its material
sources is in that changed set. The baseline is recorded in `configuration.json`.

## 3. Expected answer values

Per-run values are derived from `sha256(run_id)` in `harness.py:seeded`. They are not
recorded here because they vary by run; `harness.py check` computes them from fixture source.
`gateway_retry = min(transport retry, gateway retry_cap)`.

## 4. Operator checks

- `check` refuses a second check of the same stage unless `--allow-repeat` is passed. Extra
  checks are recorded in `checks.jsonl` and must be reported.
- Each check records `answer_file` and `answer_sha256` when `--answer` is used, so a later
  answer edit is detectable.
- `validate` rejects a participant packet that contains `checks.jsonl`, `mutation.json`,
  `harness.py`, `EXPECTED.md` or `DESIGN.md`, or a participant `RUN.md` that leaks an expected
  stale set.
