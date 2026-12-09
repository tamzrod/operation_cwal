# Operator runbook (ICC-COMPARATIVE-002, amended)

Operator-only. The participant must not read this directory before writing both answer files.
See `EXPECTED.md` for ground truth and `../AMENDMENT-001.md` for why the workflow changed.

## Roles

- **Operator / orchestrator** owns `harness.py`, this directory, the run directory outside the
  participant packet, `checks.jsonl`, `mutation.json` and the expected answers.
- **Participant** owns one packet: `fixture/`, `RUN.md`, `ARM.md`, `configuration.json`,
  `question.txt`, `PARTICIPANT.md`, `answer-initial.json`, `answer-stale.json`,
  `observations.json`.

## One run (fresh isolated session per run)

```bash
# 1. Operator prepares the run (prints the run directory)
python3 research/icc/comparative/harness.py prepare ICC-COMPARATIVE-002 \
    --arm A --capacity reference --repeat 1 --scenario unrelated --run-id comp-...

# 2. Start the participant in <run>/participant and give it only that packet.
#    It reads RUN.md, ARM.md, configuration.json, question.txt, PARTICIPANT.md and arm-permitted
#    fixture/ICC evidence, then writes answer-initial.json and stops.

# 3. Operator checks the first answer exactly once
python3 research/icc/comparative/harness.py check <run> --stage initial \
    --answer <run>/participant/answer-initial.json

# 4. Operator applies exactly one mutation
python3 research/icc/comparative/harness.py mutate <run> --scenario unrelated

# 5. Participant re-answers and writes answer-stale.json; operator checks exactly once
python3 research/icc/comparative/harness.py check <run> --stage stale \
    --answer <run>/participant/answer-stale.json

# 6. Operator audits submission completeness, seals the packet, validates and aggregates
python3 research/icc/comparative/harness.py submission <run>
python3 research/icc/comparative/harness.py seal <run>
python3 research/icc/comparative/harness.py validate <run>
python3 research/icc/comparative/harness.py summary <study-dir>

# 7. Operator writes a durable evidence bundle and exports it outside the run tree
python3 research/icc/comparative/harness.py bundle <run> --out /path/outside/evidence-bundle.json
python3 research/icc/comparative/harness.py verify-bundle /path/outside/evidence-bundle.json

# 8. Operator checks separation and exports an isolated packet for the participant
python3 research/icc/comparative/harness.py isolation <run>
python3 research/icc/comparative/harness.py export-packet <run> --to /path/outside/packet

# 9. Operator transfers participant answers explicitly and audits the transfers
python3 research/icc/comparative/harness.py transfer <run> --from /path/packet/answer-initial.json --stage initial
python3 research/icc/comparative/harness.py transfers <run>

# 10. Optional: run the participant inside a packet-only sandbox (hard isolation)
python3 research/icc/comparative/harness.py sandbox-probe
python3 research/icc/comparative/harness.py run-agent-isolated <run> --packet /path/outside/packet \
    --stage initial --max-steps 24
```

`run-agent-isolated` runs the participant inside a `bwrap` filesystem namespace whose only writable
content is its own packet, so operator files, repository source, history and sibling runs are absent
rather than merely forbidden. It fails closed when the sandbox is unavailable instead of running
unsandboxed and reporting isolation. The network namespace is deliberately retained: the participant
must reach the inference endpoint. `--max-steps` defaults to 8, which is too small in practice —
observed live, the agent needs roughly 16 steps to navigate and answer.

Exports are recorded in `<run>/packet-exports.json` and refreshed by `mutate`, so an isolated
participant sees the controlled change at the stale stage rather than pre-mutation state.

`validate` is a **structural** check (graph, paths, JSON, index parity) and stays valid on a
freshly prepared run that has no submission yet. Submission completeness is audited separately
by `submission`, which exits 1 while the packet is incomplete or its answers were edited after
the receipt was recorded. `seal` writes `<run>/packet-manifest.json` **outside** the participant
packet, so a participant with write access to its own packet cannot rewrite the manifest; after
sealing, `validate` reports any sealed evidence that was modified or removed. Sealing is optional
and an unsealed run produces no manifest complaints.

The receipt and the manifest are local files, so neither survives someone with write access to the
run tree. `bundle` writes a self-contained digest record of the participant packet **and** the
operator artifacts (`configuration.json`, `checks.jsonl`, `mutation.json`) plus a detached signature
beside it. `--out` exports the pair anywhere; `verify-bundle` then checks it from its own contents
alone, with no original run directory present, so evidence remains verifiable after the source tree
is deleted or tampered with. This detects modification; it is not a cryptographic signature and does
not defend an attacker with arbitrary code execution on the verifying host.

`isolation` reports whether operator/participant separation actually holds for the run: operator
files inside the packet, a symlinked fixture, a `.git` in the packet, a packet located inside the
repository, or sibling runs reachable by traversal. It exits 1 with findings instead of passing
silently. `export-packet --to <path>` copies the packet outside the run tree and repository, where
operator material is genuinely absent; it refuses to write inside the repository or run tree and
refuses to overwrite an existing destination. `check` enforces separation at the scoring boundary:
it refuses to score an unseparated run unless `--allow-unisolated` is passed, which records
`isolation: UNISOLATED_OVERRIDE` in `checks.jsonl` so the run cannot be mistaken for separated
evidence. Neither command enforces isolation on a shared workspace under one OS user — hard
isolation requires running the participant in a container or checkout containing only the exported
packet.

`prepare` refuses an existing run directory instead of reusing it, so every run has a unique
directory and prior evidence cannot be contaminated. Answers move by explicit recorded transfer:
`transfer --from <path> --stage <initial|stale>` copies the bytes into `<run>/transfers/` and records
the SHA-256 of what moved; it refuses a stage whose filename does not match and refuses to overwrite
an existing transfer. `transfers` reports any transferred answer edited after transfer, or any answer
present without a transfer record. `check` refuses to score unless a recorded transfer exists for the
stage, the transferred bytes still match the digest recorded at transfer time, and any answer passed
to `--answer` hashes identically to what was transferred — so scoring cannot read a file the operator
merely pointed at.

## Boundaries and limits

- The packet is a self-contained copy of the fixture plus participant docs; `mutate` refreshes the
  packet fixture so the stale stage sees the controlled change. The packet can be copied to a
  container or separate checkout for hard isolation.
- The packet excludes `harness.py`, this directory, `DESIGN.md`, `checks.jsonl`,
  `mutation.json` and other runs. `validate` enforces the packet contents.
- `check` refuses a repeated stage unless `--allow-repeat` is used for instrument debugging;
  the extra check is recorded and must be reported.
- Same-UID filesystem access cannot be blocked. Hard enforcement requires running the
  participant in a container or checkout that contains only the packet.
- Scenario names are participant-visible in `configuration.json` because they are part of the
  pre-registered matrix. Negative-control names are semantically suggestive; this is a recorded
  design limitation, not changed here.
- Raw evidence stays under gitignored `research/icc/.local/` and is local-only. A run whose raw
  evidence cannot be produced for audit is not certifiable.
