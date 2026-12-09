# Amendment 001 — exposure remediation and participant/operator separation

- Date: 2026-12-08
- Authority: owner authorization of 2026-12-08 ("resolve the comparative research
  evidence-exposure issue before executing another experimental cell"), on branch
  `proposal/icc-validation-and-utilization`.
- Status: EFFECTIVE before any further experimental run. The matrix, scoring criteria and
  fixture behavior are unchanged. This amendment changes orchestration, read boundaries and
  the eligibility classification of previously completed runs.
- Scope: `research/icc/comparative/` and `workflow/v2/`. No change to `main`, production CWAL
  directives or actual ICC maps.

## 1. Problem

The first two runs were executed under a workflow that mixed operator and participant roles.
Expected stale sets were reachable during ordinary orientation, not only during deliberate
checker inspection:

| Surface | Leak |
|---|---|
| `DESIGN.md` | scenario → mutation → stale-node table and material-source table |
| `SMOKE.md` | computed stale set per scenario |
| `workflow/v2/state.md`, `workflow/v2/handoff.md` | exact stale set recorded for completed runs |
| `harness.py` | `SOURCES` plus `mutate()` reconstruct the mapping |
| `RUN.md` | participant told to run the checker, so the oracle was one command away |
| run directory | `checks.jsonl`/`mutation.json` sat beside participant files |

The blind condition was protocol-only. A participant that read any of the first three surfaces
could answer `stale_nodes` without navigation. Run 2 recorded exactly that exposure.

## 2. Eligibility criteria (applied identically to both completed runs)

A completed run is eligible for comparative interpretation only if all hold:

- **E1 — boundary existed and was followed.** A participant-facing read boundary was in force
  and the run records no forbidden read before answering.
- **E2 — exposure record empty.** `observations.json.exposure` is present and empty.
- **E3 — raw evidence auditable.** The run's raw `observations.json` and `checks.jsonl` are
  available for audit under the current criteria.
- **E4 — valid execution.** Both checker stages recorded exactly once, no retry/escalation,
  scope integrity holds.
- **E5 — functional pass.** The deterministic checker passed both stages.

E4 and E5 are about the instrument. E1–E3 are about blindness.

## 3. Classification of completed runs

| Run | Cell | E1 | E2 | E3 | E4 | E5 | Classification |
|---|---|---|---|---|---|---|---|
| `comp-20261208-a95108ef` | B / relevant / r1 / reference | fail (no boundary) | pass by record | fail (raw evidence not in this checkout) | pass | pass | **NOT ELIGIBLE** |
| `comp-20261208-a466ccbb` | A / unrelated / r1 / reference | fail (no boundary) | fail (documented exposure) | pass | pass | pass | **NOT ELIGIBLE** |

Neither run counts toward the comparative `n`. Both remain preserved as functional PASS
evidence and as a record of the exposure defect. No run is deleted, rewritten or re-scored.
Run 1 is not certified clean because its raw evidence is local-only and unavailable here and
the pre-amendment workflow had no participant boundary; run 2 is not clean because it recorded
a read of `DESIGN.md` before answering.

Consequence: the comparative core block restarts at **0/36 eligible runs**. The 36-cell pool
includes clean replacement runs for both cells above plus the 34 untouched cells.

## 4. Changes

1. **Participant packet.** `harness.py prepare` creates `<run>/participant/` containing only
   `RUN.md`, `ARM.md`, `configuration.json`, `question.txt`, `PARTICIPANT.md` and a `fixture`
   view. Operator files stay outside it. `validate` rejects a packet containing
   `checks.jsonl`, `mutation.json`, `harness.py`, `EXPECTED.md` or `DESIGN.md`.
2. **Answer-first evidence.** The participant writes `answer-initial.json` and
   `answer-stale.json` before any check. `check --answer` records the file path and SHA-256 in
   `checks.jsonl`, so a later edit is detectable.
3. **One-check enforcement.** `check` refuses a second check of the same stage unless
   `--allow-repeat` is passed for instrument debugging; the extra check is recorded and must be
   reported.
4. **Read boundary.** `PARTICIPANT.md`, `RUN.md` and `ARM.md` state allowed and forbidden reads
   per arm and require exposures to be recorded before answering.
5. **Operator-only expected answers.** Scenario mutations, material sources and stale sets move
   to `operator/EXPECTED.md`. `DESIGN.md` and `SMOKE.md` no longer publish expected stale sets.
   `state.md`/`handoff.md` no longer record exact stale sets.
6. **Smoke coverage.** `harness.py smoke` additionally verifies packet contents, the
   answer-file flow, the repeat guard, and absence of stale-set leakage in participant `RUN.md`.

## 5. Unchanged

- 3 arms × 4 scenarios × 3 repeats = 36 core runs, reference capacity.
- Optional 32k/20k strata, 72 runs, separate and never pooled.
- Deterministic checker truth, scoring, stale-set semantics, fixture sources and mutations.
- Random draw over unrun cells per session, one run per fresh isolated session.
- No effectiveness claim before matched execution and human review.

## 6. Limitations

- **Same-user filesystem.** The packet is a directory boundary, not an OS sandbox. In a shared
  workspace the participant can still traverse to the repository. Hard enforcement requires a
  container or checkout containing only the packet. Recorded in `PARTICIPANT.md` and
  `operator/README.md`.
- **Scenario labels.** `configuration.json` exposes the scenario name because it is part of the
  matrix. `unrelated`/`untracked` are suggestive negative controls. The matrix is preserved.
- **Local-only raw evidence.** Gitignored `.local` runs cannot be audited from another
  checkout. E3 makes this explicit.
- **No human review.** This amendment is an operator action, not independent human
  certification.

## 7. Effective date and replacement scheduling

Effective immediately, before the next `prepare`. The next two fresh sessions run the clean
replacements in this fixed order — `B/relevant/1`, then `A/unrelated/1` — to restore those
cells. The remaining 34 cells are then drawn in randomized order as pre-registered. This is a
deliberate, pre-declared ordering change to replace contaminated cells promptly; it is recorded
here before either replacement runs. Old run directories remain in place but are excluded from
`n`.
