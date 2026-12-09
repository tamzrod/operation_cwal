# Comparative study protocol (ICC-COMPARATIVE-002)

This protocol fixes the experimental procedure **before** execution. It is
harness- and model-independent. Any agent or human can run a single cell; the
instrument does the rest. Deviations must be recorded with date and rationale
before the affected run, never edited after seeing results.

## 1. Matched conditions

Within a matched block, hold constant: product source revision (fixture
baseline), question, task acceptance, permissions, safety/governance rules,
budget, model, quantization, sampling settings, cache policy, and context
capacity. Only the arm condition (A/B/C) varies.

- **Arm A** — ICC map absent. Conventional repository search and source reads.
- **Arm B** — ICC map present. Ordinary retrieval; no BSW selective protocol.
- **Arm C** — ICC map present with BLACK SHEEP WALL: index → zoom out/in → pan/trace → stop; stale nodes fall back to declared source.

Do not remove safety or governance rules from any arm.

## 2. Isolation and orchestration

- **One run per fresh isolated session** (fresh checkout/equivalent, new run ID).
- An external human or orchestrator starts each session. Never assume a harness can spawn another session.
- Do not expose one session to multiple arms or to another run's answers.
- Do not copy one arm's completed state into another arm.

## 3. Bounded attempt per run

Each run executes exactly one `initial` check and one `stale` check. As amended by
`AMENDMENT-001.md`, the participant writes answer files before any check and the operator runs
the checker:

1. Operator prepares the run; participant works in `<run>/participant` and reads `RUN.md`,
   `ARM.md`, `configuration.json`, `question.txt` and `PARTICIPANT.md`.
2. Participant answers from evidence available to the arm and writes `answer-initial.json`
   **before** any check. Paths read and navigation decisions go in that file.
3. Operator runs the `initial` check exactly once with `--answer answer-initial.json`.
4. Operator applies exactly one controlled `mutate --scenario <scenario>`.
5. Participant re-answers using source fallback for stale nodes and reuse for current nodes,
   and writes `answer-stale.json` **before** the stale check.
6. Operator runs the `stale` check exactly once with `--answer answer-stale.json`.
7. Participant writes `observations.json`; stop.

`check` refuses a second check of the same stage unless an operator passes `--allow-repeat` for
instrument debugging. Each check records the answer-file SHA-256, so a later edit is detectable.

No retry to improve a score. A valid FAIL is evidence. Repeated checks after a
result are recorded in `checks.jsonl` and must be reported; using checker output
as an oracle to guess parameters invalidates the run (see anti-gaming).

## 4. Blind discipline and exposure

The fixture source and instrument source are present in the workspace. The blind
condition is protocol-based, not access-controlled:

- Arm A reads source by design.
- Arms B/C should answer from the ICC map and use source only for nodes the
  checker marks stale or that the map marks stale/unverified.
- Reading `harness.py`, the fixture source for a *current* node, the checker
  logic, `DESIGN.md` exact-answer material, `operator/`, another run's answers,
  `checks.jsonl` or `mutation.json` before answering is an **exposure**. Record it
  in `observations.json.exposure` with provenance `AGENT_REPORTED` and describe
  the consequence. A compromised run is not resumed and is excluded from
  effectiveness interpretation.
- The participant packet excludes operator files. Same-user filesystem access
  cannot be blocked; hard enforcement requires a container or checkout that
  contains only the packet.

## 5. Anti-gaming (addresses the prior escalation loop)

- The checker is a deterministic oracle: it returns PASS/FAIL. It must not be
  used to iterate guesses.
- Exactly one initial and one stale check are expected per run. Additional
  checks are flagged as `EXTRA_CHECK` in reporting and the run is marked
  `VALIDITY_SUSPECT` unless the extra checks are explained as instrument
  debugging.
- A run with a parameter-escalation loop (repeated near-identical guesses) is
  recorded as `ESCALATION_LOOP` and excluded from effectiveness interpretation.
- Human intervention during a run is recorded as `HUMAN_INTERVENTION` with
  provenance `OWNER_REPORTED`/`OBSERVED` as applicable; it does not retroactively
  improve a result.
- Never fabricate timings, counts, token metrics or a compaction event.

## 6. Recording and provenance

- `checks.jsonl` — deterministic `VERIFIED` records (timestamp, stage, head, expected, actual, phase_ok, pass).
- `configuration.json`, `question.txt`, `mutation.json` — instrument records.
- `observations.json` — required keys per `../DATA-SCHEMA.md`; agent-reported paths/decisions remain `AGENT_REPORTED`.
- Optional metrics use `{value, unit, provenance, source}`; unavailable metrics are `null`/`UNAVAILABLE`, never zero.
- Optional `events.jsonl` for bounded, sanitized navigation/utilization events.

## 7. Stopping rules

Stop and record BLOCKED/FAIL, without guessing, on:

- missing required capability (Python 3 or Git),
- unresolved authority or scope conflict,
- context exhaustion or a required fresh-session boundary,
- a real external blocker.

Stop on completion (both stages recorded, observation complete, scope integrity).
Do not run queued scenarios or arms in the same session.

## 8. Reporting

Report per-run evidence, sample sizes, variation and limitations. Aggregate
descriptively by arm and capacity. Do **not** claim comparative effectiveness
from a single run or without matched conditions. Keep map-authoring and
maintenance costs in a separate accounting column.
