# Instrument smoke-test record (comparative harness)

- Date: 2026-12-08
- Instrument: `research/icc/comparative/harness.py`
- Environment: Python 3 (stdlib), Git; disposable temp root under `/tmp/opencode`
- Provenance: OBSERVED for command exit codes; VERIFIED for deterministic checker records.
- These tests validate the instrument, not ICC effectiveness. No comparative result is claimed.

## 1. Compile

```
python3 -m py_compile research/icc/comparative/harness.py
```
Result: exit 0.

## 2. Self-contained smoke

```
python3 research/icc/comparative/harness.py smoke
```
Result: exit 0, `SMOKE PASS`.

| Probe | Expected | Actual |
|---|---|---|
| validate mapped arm C | valid, no errors | `[]` |
| initial check, correct answer | exit 0 | 0 |
| initial check, wrong answer | exit 1 (intended FAIL) | 1 |
| stale check, correct answer + stale set | exit 0 | 0 |
| stale check, wrong stale set | exit 1 (intended FAIL) | 1 |
| validate arm A (no ICC map) | valid, no errors | `[]` |
| arm A initial check, correct | exit 0 | 0 |
| index-parity rejection probe | rejected (valid=False) | true |

The smoke root is removed after the run unless `--keep` is passed.

## 3. Scenario coverage (disposable, cleaned up)

Each of the four controlled scenarios was built, checked initial, mutated, then
checked stale with the computed expected stale set.

| Scenario | Initial | Stale | Computed stale set |
|---|---|---|---|
| `relevant` | PASS (0) | PASS (0) | matched (exact set operator-only) |
| `cross` | PASS (0) | PASS (0) | matched (exact set operator-only) |
| `unrelated` | PASS (0) | PASS (0) | none |
| `untracked` | PASS (0) | PASS (0) | none |

Structural validation returned no errors for every scenario. Exact expected sets are recorded
only in `operator/EXPECTED.md` so that ordinary orientation does not expose them
(see `AMENDMENT-001.md`).

## 4. Amended participant workflow smoke (AMENDMENT-001)

Date: 2026-12-08. Command: `python3 research/icc/comparative/harness.py smoke`.
Result: exit 0, `SMOKE PASS`. The temp root now falls back to `tempfile.gettempdir()` when
`/tmp/opencode` does not exist; the disposable root is removed unless `--keep` is passed.

| Probe | Expected | Actual |
|---|---|---|
| validate mapped arm C | valid, no errors | `[]` |
| participant packet contents | no operator files, answer flow present, no stale-set leak | `[]` |
| participant packet self-contained | fixture is a real copy, not a symlink | true |
| packet fixture refreshed after mutation | changed source visible in packet | true |
| initial check, correct answer | exit 0 | 0 |
| initial check, wrong answer | exit 1 (intended FAIL) | 1 |
| repeat check without override | refused | true |
| check from `answer-initial.json` | exit 0 | 0 |
| stale check, correct answer + set | exit 0 | 0 |
| stale check, wrong set | exit 1 (intended FAIL) | 1 |
| check from `answer-stale.json` | exit 0 | 0 |
| validate arm A (no ICC map) | valid, no errors | `[]` |
| participant packet arm A | no operator files, no stale-set leak | `[]` |
| arm A initial check, correct | exit 0 | 0 |
| index-parity rejection probe | rejected (valid=False) | true |

These probes exercise the revised participant/operator separation. They do not certify ICC
effectiveness and are not experimental runs.

## 5. What was not tested

- Real agent/harness behavior in arms A/B/C (this package is preparation only).
- Context-capacity enforcement (declared/recorded, not enforced).
- Rename/delete, dirty-overlay and divergent-baseline recovery (planned, not implemented).
- Independent human review.

Final published SHA and delivery verification are recorded in `workflow/v2/handoff.md`.
