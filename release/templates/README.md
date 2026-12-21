# {{REPOSITORY}}

Initialized from the CWAL V3 release bundle (bundle version {{BUNDLE_VERSION}},
governance {{GOVERNANCE_VERSION}}). This repository is **unarmed**: it has no
active package, no recorded authority and no history from any other repository.

V3 is the default governance for newly initialized packages. Explicit V1/V2
and unfinished version pins are preserved and never auto-migrated.

- Start with [AGENTS.md](AGENTS.md).
- Governance entry: [versions/v3/ROUTER.md](versions/v3/ROUTER.md).
- Runtime: [runtime/v3](runtime/v3) (build with `go build ./cmd/cwal-runtime`).

An owner arms the package by recording identity, roadmap and authority in
[workflow/v3/state.md](workflow/v3/state.md). Version selection and adoption
are explicit; nothing migrates or activates implicitly.