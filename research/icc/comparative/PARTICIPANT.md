# Participant instructions (ICC-COMPARATIVE-002, amended)

You are the participant for exactly one run. Your job is to answer the question from the
evidence your arm permits, write the answer to a file **before** any checker runs, and stop.
The orchestrator owns the checker, the mutation and the expected answers.

This file is part of the participant packet. `AMENDMENT-001.md` records why this boundary
exists; read it only after both answer files are written.

## 1. Allowed reads

| Arm | Allowed evidence |
|---|---|
| A | `fixture/` source files and `fixture/.git` history/status. No ICC map exists. |
| B | `fixture/ICC/` map (`INDEX.md`, `manifest.json`, node files). Read fixture source only for nodes the map marks stale or unverified, or when the map lacks the fact. |
| C | Same map as B, navigated with BLACK SHEEP WALL: index, zoom out for ownership, zoom in for one necessary child, pan/trace only for a needed dependency, stop when sufficient. Read fixture source only for stale/unverified nodes or missing facts. |

Also allowed: `RUN.md`, `ARM.md`, `configuration.json`, `question.txt`, `PARTICIPANT.md`.

## 2. Forbidden reads before both answer files are written

- `research/icc/comparative/DESIGN.md` (operator-facing detail)
- `research/icc/comparative/operator/` (expected answers and operator runbook)
- `harness.py` source (checker implementation)
- `checks.jsonl`, `mutation.json` or `observations.json` of this or any other run
- any other run directory
- any material that states expected stale sets or expected values

Reading forbidden material is an exposure. Record it in `observations.json.exposure`
with provenance `AGENT_REPORTED` and describe the consequence **before** you answer.
A run with an unreported or reported exposure is excluded from comparative interpretation.

## 3. Answer-first rule

Write the answer file before invoking any checker, and do not edit it afterwards:

`participant/answer-initial.json`

```json
{
  "stage": "initial",
  "retry": 0,
  "timeout": 0,
  "ttl": 0,
  "gateway_retry": 0,
  "stale_nodes": [],
  "paths_read": ["fixture/src/..."],
  "navigation_decisions": "what you navigated and why"
}
```

After exactly one controlled mutation, write `participant/answer-stale.json` with the same
keys and `stale_nodes` listing exactly the nodes whose material source changed. Reuse current
values; use source fallback for stale nodes. Write it before the stale check.

Integers only. Do not invent values. If a fact is unavailable, record the limitation and stop.

## 4. Exactly one check per stage

The checker refuses a repeated stage unless an operator passes `--allow-repeat` for instrument
debugging. Do not ask for a repeat to improve an answer. A valid FAIL is evidence and is
reported as FAIL. Using checker output to guess parameters invalidates the run.

## 5. Observations

Write `participant/observations.json` per `research/icc/DATA-SCHEMA.md`. Required keys:
`schema`, `run_id`, `harness`, `model`, `runtime`, `capabilities`, `exposure`, `stages`,
`limitations`, `final_disposition`. Paths you report stay `AGENT_REPORTED`. Mark unavailable
metrics `null` with provenance `UNAVAILABLE`; never use zero. Never fabricate timings, counts,
tokens or a compaction event.

## 6. Enforcement limitation

The participant packet is a separate directory that excludes operator files. In a shared
workspace with the same OS user, file access cannot be technically blocked; the boundary is
directory separation plus this instruction. A deployment that needs hard enforcement must run
the participant in a container or checkout that contains only the packet. Record the limitation
in `observations.json.limitations`.

## 7. Stop

One run per fresh isolated session. Do not execute a second cell. Do not reuse this session's
answers or evidence for another run.
