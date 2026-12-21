# Operation CWAL — V3 governance (unarmed template)

This repository was initialized from the CWAL V3 release bundle. The bundle is
unarmed: it carries no package authority, no active attempts, no checkpoint
history and no state inherited from any other repository or branch.

For `operation cwal`, read only `versions/v3/ROUTER.md` and follow it
immediately. Do not load historical governance from other packages or
repositories.

Rules that always apply:

- State owns control; Git owns facts. `workflow/v3/state.md` is the sole
  authority for package, checkpoint, CURRENT task and next action.
- V3 is the default governance for this package. Explicit V1/V2 pins and
  unfinished version pins are preserved and never auto-migrated; migration
  requires an explicit authorized operation.
- One writer at a time. Register a unique attempt before any mutation; never
  replay an unknown outcome automatically.
- Never discover, attach to or inspect the invoking process, scheduler or host
  supervisor. No external admission command or file is required to interpret
  CWAL authority.
- Do not escalate permissions, merge, publish releases or modify other
  repositories without explicit owner authorization.
- Ordinary inquiries are read-only.

Arming: an owner explicitly records a package, roadmap and authority grant in
`workflow/v3/state.md` before any autonomous execution. Until then the runtime
fails closed and only read-only work is permitted.