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
parity, participant-packet contents, and any sealed packet manifest. A structural pass never
certifies semantic truth.

Submission completeness is a separate concern: `harness.py submission <run>` reports whether the
participant wrote `observations.json` and both answer files, and whether either answer was edited
after its receipt hash was recorded. It is kept out of `validate` because `validate` is legitimately
run on a freshly prepared run that has no submission yet. `harness.py seal <run>` records SHA-256
digests of the submitted evidence in `<run>/packet-manifest.json`, written outside the participant
packet so the participant cannot rewrite it; `validate` then reports sealed evidence that was
modified or removed.

The receipt and the manifest are both local files, so neither protects against someone with write
access to the run tree. `harness.py bundle <run>` therefore writes a durable evidence bundle: a
self-contained record of the digests of the participant packet *and* the operator artifacts
(`configuration.json`, `checks.jsonl`, `mutation.json`), plus the sealed manifest and submission
receipts, with its own digest over a canonical serialization. A detached signature is written beside
it. `harness.py bundle <run> --out <path>` exports the pair outside the run directory, and
`harness.py verify-bundle <bundle>` verifies it from its own contents alone — no original run
directory required — so evidence survives deletion or tampering of the tree it came from. The
signature is checked independently of the digest, so rewriting a bundle body *and* recomputing its
digest is still caught by the stale signature. This is integrity detection, not a cryptographic
signature: the digest algorithm and the verifier ship in the same file, so it detects accidental or
opportunistic modification rather than a determined attacker with arbitrary code execution.

## Operator/participant separation

Directory separation alone is an instruction, not a mechanism. `harness.py isolation <run>` checks
that the separation actually holds for a run: no operator file inside the packet (`checks.jsonl`,
`mutation.json`, `harness.py`, expected-answer documents, manifests and bundles), no symlinked
fixture that could redirect reads back into the operator tree, no `.git` in the packet, no packet
located inside the repository, and no sibling run directories reachable by relative traversal. It
exits 1 with the findings rather than passing silently, so an unseparated run is visible instead of
being counted as isolated.

`harness.py export-packet <run> --to <path>` performs the mechanical half: it copies the packet to a
location outside the run tree and the repository, where operator files, history and prior runs are
genuinely absent rather than merely forbidden. It refuses to write inside the repository or the run
tree, and refuses to overwrite an existing destination.

Separation is enforced at the scoring boundary, not merely reported. `check` refuses to score a run
whose separation does not hold, listing the findings, so an unseparated run cannot silently become
comparable evidence. `--allow-unisolated` is the single explicit override: it scores anyway but
records `isolation: UNISOLATED_OVERRIDE` and the findings in `checks.jsonl`, so such a run can never
be mistaken for separated evidence when results are aggregated.

Both remain detection and refusal, not enforcement. On a shared workspace under one OS user nothing
in this instrument can technically block a read; hard isolation requires running the participant in a
container or checkout containing only the exported packet. That limitation is recorded in
`PARTICIPANT.md` section 6 and must be reported in `observations.json.limitations`.

## Automated workflow replay

Two defects found during M2 and M3 were path assumptions that contradicted the participant-facing
documents: `require_submission` looked for `observations.json` somewhere no document told the
participant to write it, so every correctly-followed submission was rejected. Both were invisible to
`smoke` (which calls `check()` directly and never writes observations) and to the synthetic integrity
suite (which placed files where the implementation expected them), and surfaced only when a real run
was exercised by hand.

`test_workflow_replay.py` closes that blind spot by driving the actual CLI through the flow the
documents describe — prepare, answer in the packet, transfer, check, mutate, re-answer, check,
submission audit, seal, bundle, validate — and asserting the documented workflow completes and scores
both stages. It also asserts the negative cases (missing observations still refused) and the
isolation boundary (unisolated run refused, override recorded), so a document/implementation
disagreement fails a suite instead of being discovered at some later slice.

## Unique runs and explicit answer transfer

Every run directory must be unique: `prepare` refuses an existing run path rather than reusing or
overwriting it, so prior evidence cannot be contaminated by a repeated prepare step.

Answers move between participant and operator through an explicit recorded transfer rather than by
the operator reading a file in place. `harness.py transfer <run> --from <path> --stage <initial|stale>`
copies the bytes into `<run>/transfers/` and records the SHA-256 of what actually moved, when, and
how many bytes. It refuses a stage whose filename does not match, so an answer cannot be scored
against the wrong stage, and refuses to overwrite an existing transfer, so a later submission cannot
quietly replace the first. `harness.py transfers <run>` audits the result: it reports any transferred
answer edited after transfer, and any answer present without a transfer record. The receipt is
written by the harness rather than taken from the participant, because a participant-supplied hash
proves nothing.

Scoring enforces this: `check` refuses to score unless a recorded transfer exists for the stage, the
transferred bytes still match the digest recorded at transfer time, and any answer supplied with
`--answer` hashes identically to what was transferred. Without that, `--answer` would accept any path
and the transfer record would be decorative. The gate sits at the CLI boundary rather than inside
`check()` so the instrument self-test can still exercise operator-flag scoring directly.

## Provider-agnostic inference runner

The instrument itself stays model-independent: it needs no network, model or SDK. The runner is an
optional layer on top that drives a participant through a configured endpoint, and it introduces no
provider lock-in — base URL, model and sampling all come from configuration, and only the Python
standard library is imported.

Configuration is discovered in order: `--config`, then `$ICC_RUNNER_CONFIG`, then
`research/icc/comparative/runner.local.json`. That last file is gitignored, so an operator's endpoint
and credential variable never enter the tracked tree; the harness ships no endpoint of its own and
refuses with an actionable message when none is configured.

Two commands: `harness.py runner-probe` reports whether the endpoint is reachable and which models it
actually lists, and `harness.py run-participant <run>` drives one fresh conversation for a run. The
probe is deliberately separate from completion — a server can answer `/models` while failing on
generation, so reachability alone is never recorded as evidence of inference.

Fresh conversation per run is a property of the implementation rather than an instruction: every call
builds its own message list and sends one independent request, with no session object carried between
calls, so session reuse cannot happen by accident. The participant sees only the packet — the prompt
is built from files inside it, never from the operator's repository, history or prior runs.

Provenance is recorded in `<run>/provenance.json` and appended to `<run>/transcript.jsonl`: endpoint,
requested and reported model, sampling, timing, usage, response id, HTTP status, and a digest of the
packet contents the participant actually saw. The credential is never written into any record; only
the *name* of the environment variable it came from is recorded, so a run can be audited without
leaking the secret. A configured `api_key_env` whose variable is unset fails closed rather than
calling anonymously.

`test_runner.py` covers this against a local stub server: reachability, completion, provenance
completeness, absence of secrets in records, credential handling, fresh conversations, sampling
forwarding, unreachable-endpoint failure, missing-configuration refusal, artifact recording, packet
digest, and unchanged scoring. A stub proves the plumbing; it does not prove live integration, which
is reported separately.

### Agentic participant loop

A single completion cannot answer the study question, because the participant must read files in its
own packet to find the values. `harness.py run-agent <run>` therefore drives a tool-using
conversation: the model may call `read_packet_file` and `list_packet_dir`, and iterates until it
emits an answer or the step budget (`--max-steps`, default 8) runs out.

Both tools are confined to the packet by resolving the requested path and checking containment on
the *resolved* path, so `../` traversal and absolute paths are refused rather than followed. The
listing tool exists because navigation needs it: without it the agent stalls asking for paths it has
no way to know, which was observed live before the tool was added.

The answer is extracted tolerantly — prose and fenced code blocks are accepted, because models emit
those — but a missing or partial object fails closed rather than being scored. Provenance records
steps used, the packet files actually read, usage and timing, so a run can be audited for what the
participant really saw rather than what it claims.

Verified live on disposable non-registered arm-C runs: the agent navigated `ICC/INDEX.md` → context
nodes → fixture source across 16–17 steps and produced an answer matching the deterministic ground
truth exactly, which then scored `PASS initial` with `provenance: VERIFIED` through the documented
transfer-and-check flow.

The default step budget of 8 is too small for this model in practice: observed live, it needs
roughly 16 steps to navigate and answer, and at 8 or even 14 it exhausts the budget mid-navigation
without ever emitting an answer. Raise `--max-steps` rather than reading a budget exhaustion as a
participant failure.

### Hard isolation

Everything above separates the participant by *detection*: `isolation` reports findings and
`check` refuses to score an unseparated run, but on a shared workspace under one OS user nothing
stopped a participant from simply reading the operator tree. `harness.py run-agent-isolated <run>`
makes isolation a property of the runtime instead: the participant runs inside a `bwrap` filesystem
namespace whose only writable content is its own packet, mounted at `/packet`. Operator files,
repository source, git history and sibling runs are not bound at all, so they are absent rather
than merely forbidden.

The network namespace is deliberately **not** unshared — the participant must reach the inference
endpoint to answer at all. Filesystem isolation is what the study needs; claiming more than that
would be the same class of overstatement as treating a reachable server as working inference.

`run-agent-isolated` fails closed when the sandbox is unavailable rather than falling back to an
unsandboxed run and reporting it as isolated. The child cannot write to the run directory from
inside the namespace, so its provenance is returned on stdout and recorded by the parent; a
malformed marker is recorded as absent rather than guessed at.

Verified live on a disposable non-registered arm-C run: inside the sandbox, reading an operator
secret by absolute path, reading `harness.py`, listing the repository root, reading a sibling run
tree and reading git history all failed with "No such file or directory", writing outside the
packet was refused, and reading its own packet worked. The agent then answered both stages through
the isolated loop with values matching deterministic ground truth exactly.

Two defects were found and repaired within this slice:

1. **Exported packets were frozen at pre-mutation state.** `mutate` refreshes
   `<run>/participant/fixture`, but an exported packet lives outside the run tree, so a participant
   working from an isolated export answered the stale stage against *old* values — silently wrong
   rather than merely missing. Exports are now recorded in `<run>/packet-exports.json` and refreshed
   by `mutate`; a vanished export is dropped rather than blocking the mutation.
2. **An explicitly requested runner config that did not exist fell through to discovery**, so a run
   could be recorded against an endpoint the operator never selected. It now fails closed.

## Scaling beyond this instrument version (planned, not implemented)

The following are designed but **not claimed implemented**; adding them must not be presented as
covered:

- rename/delete material sources (exercised via `--no-renames` name changes),
- dirty tracked overlay and divergent/unavailable baselines,
- multi-commit baselines per node,
- deeper subtree fan-out and additional subsystems,
- recovery/continuity variant (arm D) with and without CWAL checkpoint/recovery.

Until implemented and smoke-tested, do not cite coverage for these cases.
