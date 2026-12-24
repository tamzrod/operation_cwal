# V3-ROAD-005 · Evolution 01

Owner direction 2026-12-24. Resolve significant open findings, test only in evolution, stop for acceptance, merge reviewed product changes only after owner satisfaction, then resume learning safely. No transfer of attempts or branch state. No live adoption. CURRENT selects one unit.

- [E01 Budget split and phase safety](../evolution/E01.md)
- [E02 Compaction fidelity and usage accounting](../evolution/E02.md)
- [E03 Bounded evidence retrieval](../evolution/E03.md)
- [E04 Interrupted published registration recovery](../evolution/E04.md)
- [E05 Publication hook upgrade and rollback](../evolution/E05.md)
- [E06 Malformed ordinal and registration boundaries](../evolution/E06.md)
- [E07 Integrated candidate and handback report](../evolution/E07.md)

Baseline inputs copied from the published correction commit e8df5911b0356c71a2f7ef2e190e131c26fb18f9. I01 published at 16950a96f2e197076073a67bb466a335a1bee5e4 with 91 offline tests. Those fixtures did not exercise real Git recovery or long-context inference. Never infer release readiness from the count. Preserve CP193 historical R1 and M09 review obligations. Original incident evidence or versioned owner disposition is still required for production. Do not modify the deployed guard, live harness, main, learning, release or downstream projects. After E07 HOLD, review the tested tree, inspect unresolved risks, verify rollback and revalidate any changed base before a separate merge decision.
