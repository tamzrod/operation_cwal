# Engineering Simplicity Gate

Date: 2026-12-28
Status: Idea — NON-NORMATIVE; NOT AN EXECUTION DIRECTIVE

## Core question

> If we deployed this design 100 times, what work would we repeat, and which parts would still earn their cost?

CWAL could ask this twice, when composing a task and when reviewing the result. The first check catches unnecessary requirements before an agent implements them. The second catches complexity that appeared in the code.

## Why this came up

A Node-RED collector passed 50 offline tests. Its configuration function contained 43,697 characters and serialized the configuration on every one-second tick. Five decoder functions differed only in their lists of register groups. The owner rejected the design before replication.

The original specification had bundled acquisition, scheduling, historian filtering and diagnostics into one deliverable. The agent implemented that scope. Reviewing the prompt would have saved work before the first line of code.

The simpler requirement was to trigger a read, identify the source, build the requests, read the registers, format each valid reply and emit it. Each device needs its own identity and connection. The decoding rules can be shared. A downstream historian can decide what to retain.

The duplication and repeated serialization were observed. Their CPU and memory impact was not measured. A shared implementation can still allocate state, poll devices and run timers separately for every instance.

## Proposed review

| Dimension | Question | Useful evidence |
|---|---|---|
| Functional correctness | Does it preserve required behavior and handle failures safely? | Tests for normal, invalid, missing and delayed inputs |
| Architectural simplicity | What could we remove, reuse or move to the consumer? | Shortest viable data path and a reason for each extra stage |
| Resource efficiency | What runs once, per instance, per tick or per message? | Counts or measurements at one instance and expected deployment scale |

During composition, name the smallest acceptable behavior, its safety requirements and the expected number of instances. Identify one responsibility that belongs elsewhere. Avoid prescribing machinery unless the requirement depends on it.

During review, trace one real input to its output. Look for repeated parsing, redundant reads, copied logic, unnecessary timers, growing queues and logging or storage that scales with traffic. Ask whether a maintainer can locate the source, transformation and output without reading the whole project.

## A small scaling check

At one tick per second per device, serializing an unchanged configuration once per tick means 86,400 serializations per day per device. At 100 continuously running instances that becomes 8,640,000 per day. Moving that work to initialization and configuration changes removes the recurring cost if configuration updates still take effect correctly.

This arithmetic estimates operation counts. To claim resource savings, replay the same synthetic workload against both versions on comparable hardware. Compare relevant measures such as CPU time, peak memory, latency, queue growth, requests and bytes written. Check that both versions preserve the same required outputs and failure behavior. Mark unmeasured effects as unknown.

## Keep the gate small

Use the existing task record or review comment. A few lines should usually suffice.

- **Keep** — What essential behavior or safeguard justifies the complexity?
- **Simplify** — What repeated work or unnecessary responsibility can be removed?
- **Scale** — What grows with deployment size, and what evidence supports the estimate?
- **Decision** — Accept, simplify before replication, or measure a specific unresolved risk.

Avoid line-count quotas, mandatory benchmarks for trivial changes and new services or approval layers. Preserve validation, fault isolation and safety controls. Apply the same test to CWAL itself, including the cost of this review.
