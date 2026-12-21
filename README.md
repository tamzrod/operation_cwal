# Operation CWAL

**Default for new packages: Version 3** — state-owned governance installed from the versioned release bundle. Existing packages keep their pinned version.

| Version | Workflow | Select |
|---|---|---|
| [V1](versions/v1/README.md) | Original explicit operations, human-promoted tasks | `use CWAL v1` |
| [V2](versions/v2/README.md) | Ordinary prompts, progressive microtasks, bounded delegation | `use CWAL v2` |
| [V3](versions/v3/ROUTER.md) | State-owned control, registered attempts, release-bundle governance | default for newly initialized downstream packages |

Start with [AGENTS.md](AGENTS.md). Version selection is an agent instruction, not an executable CLI command. Existing unfinished packages pin their version; no implicit migration — explicit V1/V2 and unfinished version pins are preserved and never auto-migrated. V1 is an unchanged snapshot of commit 2dd8d3666979a9c6fea16db1225fb2daa6ac5c2e. Root legacy directives and templates are retained for compatibility, but the selector uses version-owned files only. When adopting, copy root selector and both bundles; preserve project safety rules. V2 runtime state is separate from V1.

V3 is the default specification for newly initialized downstream packages via the release bundle (`release/`); an installed package stays unarmed until an owner records authority in `workflow/v3/state.md`. V2 remains an active historical specification, not a tested automation runner; runtime validation remains pending; see [V2 README](versions/v2/README.md). The [original evolution plan](docs/PLANNED_EVOLUTION.md) is historical design context.


A model-agnostic framework for reliable AI-assisted engineering with bounded context, human authority and restart-safe Git checkpoints.

- OPERATION CWAL: execute a human-promoted work package.
- BLACK SHEEP WALL: maintain and navigate a verified semantic map.
- ICC (Incremental Context Compaction): recursive zoomable repository knowledge, not conversation summarization.
- THE GATHERING: read-only status.
- THERE IS NO COW LEVEL: explicitly authorized emergency recovery.

Full visibility does not require full context consumption. Zoom navigates; delta maintains; reveal only necessary unmapped territory. Git is authoritative; ICC is a cache.

The framework remains model-agnostic and documentation-driven. See the version-specific instructions for adoption and verification.

## Acknowledgments — StarCraft

The operation names pay tribute to the original *StarCraft* (1998) by Blizzard Entertainment. Its cheat codes inspired the vocabulary and metaphors of this framework:

| Original cheat code | StarCraft effect | Engineering interpretation |
|---|---|---|
| operation cwal | Faster construction and production | Bounded, progressive engineering execution |
| black sheep wall | Reveals the map | Zoomable semantic visibility through ICC |
| the gathering | Unlimited energy | Bounded status review (a repurposed name) |
| there is no cow level | Completes the current mission | Explicit emergency recovery (a repurposed name) |

The engineering methodology is an independent adaptation, not a Blizzard product. StarCraft and its associated names belong to their respective rights holders. No affiliation or endorsement is implied.
