# ICC internal cost profiling — planning

Status: PLANNED / NOT ACTIVE. Execute only after current ICC validation and separate authorization. This is internal data gathering, not an A/B/C comparison, ROI calculation, or optimization implementation.

## Objective
Measure the actual resource cost of ICC operations and subprocesses to identify optimization opportunities and an ideal working context size. Smallest context is not necessarily cheapest: selection, retrieval, composition, repeated inference and reconstruction may offset savings. No optimum is assumed.

## Measurement inventory
Instrument initial map/index loading; context selection; selective context loading; context composition/tokenization; zoom in/out; pan; trace; temporary task memory reads/writes; context unload/checkpoint and selective restoration; subprocess startup, execution and result transfer; task-scoped delta reduction; persistence. Distinguish deterministic operations from LLM-assisted operations. Record unsupported or unimplemented operations as such, not zero cost.

For each operation record wall-clock duration, exclusive and inclusive time, bytes read/written, input/output tokens, cached/uncached tokens, inference calls, prefill/decode duration, CPU/GPU utilization, RAM/VRAM, and energy (Wh) where measured. Record parent/child span IDs to avoid double counting nested subprocesses; distinguish overlapping wall time from summed work. Record actual active context tokens separately from configured capacity and last-completed-request telemetry. Record task correctness, retries and budget exhaustion. Capture model, runtime, hardware, settings, cache state and fixture identity. Use existing observability where practical; measure instrumentation overhead and distinguish measured energy from estimates.

## Sweep
Start with minimal disposable fixtures and verify instrumentation before scaling. Proposed working-context targets: 2,048; 4,096; 8,192; 16,384; 32,768; 65,536; 131,072 tokens, subject to runtime limits and output headroom. Record achieved sizes, not just targets. Hold model, hardware, sampling and workload constant within each sweep; repeat measurements and distinguish warm/cold cache. Vary workload complexity separately. Do not pad with irrelevant text and treat that as useful context. Record selection/composition frequency, context switching and subprocess costs at each level. Preserve raw measurements and report distributions and missing data.

## Outputs
Per-operation and subprocess cost breakdown; context-size versus total internal cost curves; retrieval/composition versus inference tradeoffs; correctness and resource constraints; candidate sweet spots by workload; evidence-backed optimization opportunities (retain versus unload, selective restoration, zoom depth, subprocess scheduling). No fixed context budget or optimization policy until data supports it. No A/B/C arms or comparative ROI claims in this phase.

## Boundaries
Planning only. Do not alter active ICC-P004, registered experiments, scoring, workflow state, or production directives. This plan does not authorize execution or promotion. Context scheduling and task-scoped ICC delta reduction are proposed capabilities, not assumed implemented. Later costing/ROI and comparative evaluation require separate planning after internal profiling.
