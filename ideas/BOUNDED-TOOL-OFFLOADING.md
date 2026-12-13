# Bounded Tool Offloading — CPU Worker and GPU Executor

Date: 2026-12-13 (Asia/Manila)
Originator: Rod (tamzrod), Operation CWAL project owner
Status: Exploratory idea / education discussion. NON-NORMATIVE. NOT AN EXECUTION DIRECTIVE.

## 1. Motivation and observations

The owner observed approximately 14% CPU, 44% RAM and 100% GPU utilization while running BigMoe. These are point-in-time observations, not a capacity benchmark. The question is whether otherwise available CPU and RAM can reduce GPU inference workload without adding unnecessary complexity. BigMoe also uses host resources; CPU inference may contend for memory bandwidth or CPU time.

The owner considered a small CPU-only Ollama model around 3.5B parameters, possibly through a separately controlled OpenCode instance.

The discussion initially considered BLACK SHEEP WALL (ICC maintenance) as a candidate workload. The owner explicitly rejected delegating complex ICC intelligence to a small model: "wag.. dapat deterministic lang gagawin ng cpu small model para lang mabawasan workload ni bigmoe. if complex ang icc wag".

A further question exposed the limitation of that idea: "pero ano use e nagagawa naman ng phyton". If ordinary Python or Go can perform an operation reliably, do not add model inference merely because spare resources exist. Small LLM output is not inherently deterministic even at temperature zero; deterministic validation and execution boundaries must remain outside the model.

## 2. Revised candidate: bounded tool execution offloading

Owner's formulation:

> "ahh tama. pwede i offload ung tool call and escalate lang if di magawa ni ollama.  para ma iwasan looping"

The proposed division is not two autonomous coding agents. It is one authoritative execution lane with an optional restricted worker for simple tool tasks. BigMoe retains complex reasoning, application design, ICC semantic understanding, and decisions. The worker receives only the objective, necessary input, permitted tools, and bounded acceptance criteria. It returns a compact result or an explicit failure/uncertainty for escalation.

| Work | Preferred handler |
|---|---|
| Execute an exact known command, compute a hash, parse structured data, compare Git deltas | Go/Python directly |
| Select a simple permitted tool or locate a specified symbol when mechanical routing alone is insufficient | Candidate CPU worker |
| Extract bounded useful evidence from tool output, identify simple semantic repetition | Candidate CPU worker, validated against raw evidence |
| Complex interpretation, new ICC relationships, joints, architectural decisions, uncertain results | BigMoe |

Do not load the entire repository, ICC, historical conversation, or CWAL execution instructions into the worker unnecessarily. Preserve provenance and access to original results; a compact worker output must not silently discard critical evidence.

## 3. Looping observation and hypothesis

Owner's observation:

> "di naman kasi complexity ang trigger ng looping e. sa observation ko"

CP42 is an illustrative case: the model produced a continuous-monitoring implementation but then repeatedly demonstrated the same polling interval behavior rather than correcting a simple comparison. The CP42 published record reports 201 repetitive demonstration commands during its failed first attempt; the fresh-session recovery corrected the defect and published the checkpoint.

Historical sessions have also exhibited repeated Git verification, unchanged source reads and repeated investigation after the failure cause was known. These are observations, not a controlled causal experiment.

The discussion's hypothesis is that a failure to transition between action states (investigate, execute, verify, finish or escalate) can contribute to looping independently of the apparent complexity of a task. This does not establish a universal cause or prove that model size, sampling, context, harness or tool semantics are irrelevant.

The intended benefit of the small worker is not superior intelligence. It is externally controlled, short-lived tool execution with a mechanically enforced stopping boundary. Offloading alone does not prevent loops: Ollama can loop too. A deterministic controller is required to prevent unbounded retries and uncontrolled task expansion.

## 4. Candidate architecture (not adopted)

- BigMoe GPU executor: determines objective and consumes validated results.
- Go controller: routes predefined task types, enforces scope, records outcomes, validates evidence, and decides completion, failure or escalation according to explicit rules.
- Go/Python: execute known mechanical operations without inference.
- Optional Ollama CPU worker: perform narrowly bounded tool selection or language processing that is not conveniently expressible as ordinary code.
- Existing OpenCode adapter may be a reusable interface if worker execution needs a harness.

The owner asked whether a separate OpenCode instance could be controlled via API. Two possibilities were discussed: different model sessions in one server, or a separate server instance with a separate provider and configuration. The second could provide better isolation, but actual isolation, API routing and lifecycle controls on the installed OpenCode version are not verified. Direct Ollama API is another option for tasks needing no tools or persistent session.

Illustrative endpoints discussed: existing OpenCode 4096, BigMoe 8765, proposed second OpenCode 4097, default Ollama 11434. These are not authorized configuration changes.

Candidate models discussed: Qwen3.5 4B, Phi-4 Mini 3.8B, Qwen3 4B. No benchmark or model selection established. The owner showed an empty Ollama model list. No download, CPU placement or concurrent performance test was established by the discussion.

## 5. Proposed safeguards and escalation

The following are conceptual design constraints, not a new implementation task.

- Route deterministic work directly to ordinary code; use the worker only for a justified residual task.
- Restrict worker input, tools, filesystem access and output size; read-only by default, no independent repository publication, no autonomous child launches or authority expansion.
- Bound wall time, context, tool calls and retries externally; deduplicate normalized requests and require meaningful new evidence before a retry.
- Validate command exit status, source identity, expected output schema and task-specific evidence. Do not trust the worker's self-reported success alone.
- On failure, ambiguity, exhausted bounds or unsupported task, return an explicit result and escalate rather than loop. Preserve useful raw evidence.
- Keep one authoritative writer and one main execution lane. Concurrent information preparation is not authorization for parallel coding lanes.
- Do not delegate complex ICC interpretation, certification or knowledge correction to the small worker.

## 6. Evaluation questions

Compare direct deterministic execution, BigMoe direct tool use, and bounded worker offloading on matched tasks. Measure successful validated outcomes, total elapsed time, GPU prefill/decode impact, CPU/RAM and memory-bandwidth contention, total inference tokens, repeated calls, escalation frequency, and false acceptance/rejection. Include productive repeated-work controls and genuinely stalled tasks. A lower GPU token count alone is insufficient if end-to-end cost or correctness worsens.

The worker is justified only if the measured benefit exceeds the additional inference, harness and orchestration costs. No claim of loop elimination, performance improvement or architectural superiority has been demonstrated.

## 7. Execution boundary

Related idea: [ICC — Forest of Information](ICC-FOREST-OF-INFORMATION.md).

This discussion extends the idea of selective workload preparation but does not modify the Forest of Information concept, V2 ICC, the 20K target, the active V3 roadmap or frozen acceptance criteria. The active runtime-first sequence and single-lane reliability work retain priority. CP43 was already armed for a bounded cancellation correction; this ideas record neither changes nor promotes that task.

Publication in main/ideas is documentation only. No installation, model launch, parallel execution, worker integration, permission change, or live research trial is authorized by this record.

Discussion is not decision. Decision is not execution authorization.
