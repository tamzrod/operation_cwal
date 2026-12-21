# Harness² — lessons for recursive CWAL improvement

Date: 2026-12-13
Status: non-normative idea reservoir; external research reference, not execution authority.

## Context
Harness² describes improvement of an agent's harness and of the process that improves it, without updating executor model weights. This is conceptually aligned with [Autonomous Recursive Improvement](AUTONOMOUS-RECURSIVE-IMPROVEMENT.md). Independent convergence is not evidence of copying or priority.

References:
- https://arxiv.org/html/2610.14224v1
- https://github.com/google-research/harness2

This note captures the preceding conceptual review, not a reproduced benchmark or full source audit.

## Lessons to investigate
- Separate task-level adaptation from improvement of the adaptation mechanism itself.
- Propose a bounded candidate correction from execution evidence; probe it against a frozen baseline; compose only supported changes; retain reusable lessons from the comparison.
- Preserve why a correction worked, its applicability, counterexamples, evidence provenance, resource cost and known limitations, rather than merely storing the successful prompt.
- Test transfer to unseen tasks and regressions on previously successful tasks. Keep candidate authorship separate from independent evaluation. Prevent exposure of held-out answers.
- Distinguish a task-specific workaround from a generalizable improvement. Relevance-based retrieval, consolidation and stale-knowledge handling are research opportunities for ICC.
- Bound exploration and recursion. Repeated tool calls, many distinct low-value fetches, no-artifact progress and context growth need different detection signals. Warnings alone are not a deterministic interlock.
- Compare useful verified output per resource consumed, not only token throughput or benchmark score. Additional editor inference is a cost; results on hosted models do not establish gains on local quantized models.

## Possible CWAL feedback loop
Installed DEV -> bounded task execution -> evidence and trip records -> reflection and candidate proposal -> isolated baseline/candidate probes -> independent acceptance and transfer evaluation -> ICC lesson retention -> authorized promotion -> next cycle.

Harness optimization and deterministic execution regulation are complementary. Preserve CWAL's independent watchdog, checkpoint recovery, model/harness independence, context accounting and selective context retrieval. Unknown telemetry stays unknown. Preserve known-good versions and rollback capability.

## Later research
Consider the external repository's deterministic demo in a separate sandbox, then bounded comparative experiments under an explicitly authorized protocol. Measure verified completion, context occupancy when available, tool calls, elapsed time, inference cost, regressions and transfer. Record null and negative results. Start with a single lane; parallel candidate exploration is deferred.

## Boundaries
This idea is a reference for future recursive learning (particularly R8), not a change to the active V3 roadmap or acceptance criteria. It does not certify external benchmark claims, approve new trials, install dependencies, launch agents, alter authority, relax limits, or authorize automatic promotion. No architecture replacement is implied. Retrieve this note only when relevant; do not continuously inject it into execution context.

Related: [Forest of Information](ICC-FOREST-OF-INFORMATION.md), [Bounded Tool Offloading](BOUNDED-TOOL-OFFLOADING.md), [Intelligence, Principles and Regulation](INTELLIGENCE-PRINCIPLES-REGULATION.md).
