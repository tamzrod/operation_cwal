# ICC-P003 — execute pre-registered comparative study

Role: research operator. Each run is executed in a fresh isolated session; no self-certification of independent review.
Objective and package scope reference: ICC-RESEARCH-COMPARATIVE-002. Execute the pre-registered A/B/C comparative study described in research/icc/comparative/PREREGISTRATION.md, PROTOCOL.md, METRICS.md and AMENDMENT-001.md, using comparative/harness.py. The participant follows PARTICIPANT.md; DESIGN.md contains no expected answers. Record actual results, including valid FAILs; aggregate descriptively. The two pre-amendment runs are excluded from comparative n and are replaced by clean runs.
Allowed paths / prohibited actions: create disposable runs under gitignored research/icc/.local/comparative/<study>/<run>/; write sanitized tracked summaries only where authorized; update workflow/v2 checkpoints. Prohibited: main, production CWAL directives, actual ICC map writes, editing fixtures/answers to force PASS, fabricated metrics, pool unmatched cells, claim effectiveness before matched execution and human review, and reading operator/ or DESIGN.md exact-answer material before answering.
Dependencies / required source entry points: research/icc/comparative/{README,PARTICIPANT,PROTOCOL,DESIGN,METRICS,PREREGISTRATION,AMENDMENT-001}.md, operator/README.md (operator only), harness.py; Python 3 and Git.
Acceptance criteria / verification commands / evidence:
1. Core block: one clean run per (arm in A/B/C × scenario in relevant/cross/unrelated/untracked × repeat 1..3), reference capacity; 36 eligible runs, each `initial` then one `stale` check, one fresh isolated session per run. The two pre-amendment cells (B/relevant/1, A/unrelated/1) are re-run cleanly and are part of the 36.
2. Each run: both checker stages recorded once, exact answer and stale-set match where applicable, complete observations.json, scope integrity, participant packet integrity, no escalation/extra-check/compromise flag. Answer files are written before each check and their SHA-256 is recorded; the participant read boundary is observed or the exposure is recorded.
3. Optional capacity strata 32K/20K executed only if resourced; reported separately, never pooled with reference.
4. Aggregate descriptive report: per-cell pass counts, secondary-metric distributions (provenance-marked, UNAVAILABLE where unobservable), sample sizes, variation, limitations, confounders, map-cost column.
5. Anti-gaming: extra checks flagged; escalation loops recorded and excluded; human interventions recorded; exposures recorded.
6. Human independent review gate before any external effectiveness claim.
Publication and continuation authority: results local first; tracked sanitized summary only under explicit authority; non-force publication only. No main.
Safety boundaries: one run per fresh session; never expose one session to multiple arms or to another run's answers; no secrets/network/external agents; never fabricate timings, counts, tokens or compaction.
Parent task / split depth: original / 0
Bounded attempt / stopping condition: one pre-registered run per fresh session; stop on completion, missing capabilities, authority conflict, context exhaustion or real external blocker. Do not retry to improve a score.
