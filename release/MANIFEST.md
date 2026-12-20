# CWAL V3 release bundle manifest

Bundle: `release/bundle.json` (machine-readable, `manifest_version: 1`)
Version: `0.1.0` — governance `v3`.
Rendered by: `release/render.py` (reference renderer; install/update/rollback
is M04). Regression: `release/tests/render_bundle_test.py` (disposable
unrelated fixtures only).

## Purpose

Define the stable boundary between the reusable V3 release bundle and
branch-local active project state, and provide versioned unarmed templates for
a fresh downstream repository. The bundle carries runtime and governance
assets only. It never carries project state, attempts, checkpoint history,
private recovery refs, credentials, host controls or build output, and it
never carries another repository's authority.

## Allowed content (verbatim, from the release checkout)

| Path | Notes |
|---|---|
| `LICENSE` | reuse terms |
| `runtime/v3/**` | Go runtime and its regression suite; `coverage.out` excluded (build output) |

## Allowed content (rendered from versioned templates)

| Target | Template | Derived from (release branch) | Deliberate removals |
|---|---|---|---|
| `AGENTS.md` | `templates/AGENTS.md` | root `AGENTS.md` | all branch/package migration and arming statements |
| `README.md` | `templates/README.md` | root `README.md` | V1/V2 default claims, historical selector text |
| `versions/v3/ROUTER.md` | `templates/versions/v3/ROUTER.md` | `versions/v3/ROUTER.md` | V3-P002/V3-P001 interrupted-attempt exception; replaced by owner-arming note |
| `versions/v3/EXECUTE.md` | `templates/versions/v3/EXECUTE.md` | `versions/v3/EXECUTE.md` | CP196 and V3-ROAD-003 road sections; replaced by owner-arming note |
| `workflow/v3/state.md` | `templates/workflow/v3/state.md` | `workflow/v3/state.md` | all identity values, authority, CURRENT, counters; renders a strictly unarmed record |

## Exclusions (enforced by the renderer)

- Prefixes: `workflow/` (except the rendered unarmed state), `roadmap/`,
  `planning/`, `research/`, `ICC/`, `versions/v1/`, `versions/v2/`, `docs/`,
  `templates/` (legacy), `.cwal/` (host controls), `.git/`.
- Files: root project documents (`BLACK_SHEEP_WALL.md`,
  `operation cwal.md`, `the gathering.md`, `there is no cow level.md`,
  legacy `test_issue3_*.py`), the release branch's own `AGENTS.md`,
  `README.md`, `versions/v3/ROUTER.md`, `versions/v3/EXECUTE.md` (replaced by
  neutral templates), `versions/v3/recovery.py` (bound to this branch's
  interrupted-attempt exception).
- Patterns: `**/coverage.out` (build output), `**/.env`, `**/*.pem`,
  `**/id_rsa*`, `**/*credential*` (credentials).
- Git refs: `refs/cwal/recovery/**` and all history — a bundle is rendered
  from the working tree only; no objects, refs or history are transferred.

Exclusions govern verbatim source inclusion. Template targets are explicitly
declared in `bundle.json`, rendered unarmed and re-validated; a template
target that collides with an excluded source path is the declared neutral
replacement, never the original content.

## Placeholders

`{{PACKAGE_ID}}`, `{{REPOSITORY}}`, `{{BRANCH}}`, `{{UPSTREAM}}` resolve
exclusively from the target repository's own Git facts (origin remote parsed
with the runtime's owner/repository contract, current branch) plus the
explicit `--package-id` argument. `{{BUNDLE_VERSION}}`,
`{{GOVERNANCE_VERSION}}` resolve from the manifest. Unknown placeholders
reject the bundle.

## Unarmed requirements (validated after rendering)

- `workflow/v3/state.md`: `Execution: NONE`, `Checkpoint: 0`, empty CURRENT
  `Task:`, unique non-empty local identity fields
  (`Package ID`, `Branch`, `Target repository`, `Trusted upstream` =
  `origin/<branch>`).
- No armed authority token in any identity/authority declaration; no
  `ATTEMPT-<n>` identifiers; no source repository identity
  (`tamzrod/operation_cwal`) in any rendered governance or state asset; no
  unresolved placeholders.
- The renderer never overwrites: any existing output path or committed
  `workflow/v3/state.md` in the target rejects (update/rollback is M04).

## Verification status (M03, V3-ROAD-003-M03-ATTEMPT-1)

- Fixture regression: `python3 -B release/tests/render_bundle_test.py` —
  12/12 OK (disposable unrelated local repositories only).
- Runtime controls in a disposable fixture (built `cwal-runtime`):
  unarmed state rejects with `BLOCKED: no CURRENT task found in state`
  (exit 1); missing committed identity rejects
  (`state record declares no "Package ID" field`, exit 1); explicit
  `-package` mismatch rejects (`configured Package ID differs from committed
  state`, exit 1).
- Frozen gates untouched: CP193 PARTIAL, R1 UNRESOLVED, frozen candidate
  `8ca8a010e582000b9eadb393889454e4c7a8ece1`. No production-readiness claim;
  independent adoption review remains binding (M09).

Known limitations carried forward: Windows portability unverified (M07);
installation, update, rollback and integrity validation are M04; migration
assets for unfinished V1/V2 packages are M05 and are deliberately not part of
this bundle.