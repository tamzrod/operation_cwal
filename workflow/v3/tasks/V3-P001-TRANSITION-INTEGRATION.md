# Checkpoint transition integration

Objective: implement atomic checkpoint transition that publishes state/task/checkpoint changes together with verified remote SHA, ensuring coherent publication and crash/replay safety.

Acceptance: checkpoint transition atomically commits state.md, task record, and checkpoint record in one Git commit; verifies exact remote SHA after push; handles crash/replay scenarios without partial publication; preserves dirty artifacts on failure; no force push or destructive cleanup; deterministic fixtures cover clean transition, failed push, diverged upstream, and replay scenarios.