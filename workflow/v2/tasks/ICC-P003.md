# ICC-P003 — execute pre-registered comparative study

Role: research operator. Each run is executed in a fresh isolated session; no self-certification of independent review.
Objective and package scope reference: ICC-RESEARCH-COMPARATIVE-002. Execute the pre-registered A/B/C comparative study described in research/icc/comparative/PREREGISTRATION.md, PROTOCOL.md, DESIGN.md and METRICS.md, using comparative/harness.py. Record actual results, including valid FAILs; aggregate descriptively.
Allowed paths / prohibited actions: create disposable runs under gitignored research/icc/.local/comparative/<study>/<run>/; write sanitized tracked summaries only where authorized; update workflow/v2 checkpoints. Prohibited: main, production CWAL directives, actual ICC map writes, editing fixtures/answers to force PASS, fabricated metrics, pool unmatched cells, or claim effectiveness before matched execution and human review.
Dependencies / required source entry points: research/icc/comparative/{README,PROTOCOL,DESIGN,METRICS,PREREGISTRATION}.md, harness.py; Python 3 and Git.
Acceptance criteria / verification commands / evidence:
1. Core block: one run per (arm in A/B/C × scenario in relevant/cross/unrelated/untracked × repeat 1..3), reference capacity; 36 runs, each `initial` then one `stale` check, one fresh isolated session per run.
2. Each run: both checker stages recorded once, exact answer and stale-set match where applicable, complete observations.json, scope integrity, no escalation/extra-check/compromise flag.
3. Optional capacity strata 32K/20K executed only if resourced; reported separately, never pooled with reference.
4. Aggregate descriptive report: per-cell pass counts, secondary-metric distributions (provenance-marked, UNAVAILABLE where unobservable), sample sizes, variation, limitations, confounders, map-cost column.
5. Anti-gaming: extra checks flagged; escalation loops recorded and excluded; human interventions recorded; exposures recorded.
6. Human independent review gate before any external effectiveness claim.
Publication and continuation authority: results local first; tracked sanitized summary only under explicit authority; non-force publication only. No main.
Safety boundaries: one run per fresh session; never expose one session to multiple arms or to another run's answers; no secrets/network/external agents; never fabricate timings, counts, tokens or compaction.
Parent task / split depth: original / 0
Bounded attempt / stopping condition: one pre-registered run per fresh session; stop on completion, missing capabilities, authority conflict, context exhaustion or real external blocker. Do not retry to improve a score.
