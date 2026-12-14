# ICC Context Instrumentation — Layered Tank and Information Flow

Status: IDEA ONLY — 2026-12-14. Deferred; not an active task, implementation authorization, or roadmap change.

## Motivation

A conventional context tank displays only utilization. ICC needs to observe information composition and movement as well as capacity. The analogy is industrial process instrumentation: inventory, inflow, outflow and retained inventory. Observability before controllability.

## Proposed instrument

Display logical context occupancy against the configured capacity, with distinct protected core, retained working information, newly loaded working information, and free capacity. Keep logical composition separate from physical cache accounting: reused prefix tokens and newly evaluated tokens are a different classification and may overlap logical categories. A separate cache-reuse bar or overlay avoids double counting.

Show signed allocation changes, additions and releases separately, inflow/outflow rates over explicit time windows, and core retention. Track request/session identity, timestamps, model, source and measurement validity. Unknown is not zero. Never infer eviction from a gauge reset alone.

Illustrative only: 20K budget, 6K core, 6K retained working information, 3K newly loaded, 5K free. A subsequent 4K release should leave the core logically resident. Physical prefix reuse is an optimization, not a guarantee.

## Existing evidence

Observability repository `tamzrod/observability`, branch `feature/obs-003-workstation`, revision `fa7eee1a1942838b09f011ef47616279bbd8c967`:
- [Collector](https://github.com/tamzrod/observability/blob/fa7eee1a1942838b09f011ef47616279bbd8c967/workstation/bigmoe.py) derives cached prompt tokens from completion fields and publishes last_completed_context_tokens.
- [Tank renderer](https://github.com/tamzrod/observability/blob/fa7eee1a1942838b09f011ef47616279bbd8c967/workstation/ai_console.js#L470-L483) uses last completed context and capacity, not live physical occupancy.
- [Dashboard generator](https://github.com/tamzrod/observability/blob/fa7eee1a1942838b09f011ef47616279bbd8c967/workstation/ai_dashboard.py#L109-L110) explicitly states live request occupancy and OpenCode session identity are unavailable.

The owner's observed incremental growth and drops to zero do not establish full cache eviction. Actual deployed revision, engine semantics and historical data remain unverified.

## Future investigation (not scheduled)

Trace live engine metrics and request boundaries; verify cache/prefix reuse, rollback and newly evaluated tokens against controlled add/remove requests. Preserve an unchanged core prefix when possible. Compare actual assembled prompt token counts, engine feedback and logical ICC allocation ledger. Distinguish measured, derived and unavailable values. Validate reconciliation and null/stale handling before using feedback for enforcement.

Keep ICC engine-independent; optional engine-specific telemetry adapters may expose physical optimization. Integrate with existing recursive information containers, typed references, workflow assemblies and delta-only retrieval described in [ICC Forest of Information](ICC-FOREST-OF-INFORMATION.md).

No change to active CWAL execution, acceptance gates, dashboard, engine, or configuration is implied by this idea.
