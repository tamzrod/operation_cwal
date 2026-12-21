# CWAL V3 — development governance

For `operation cwal`: verify repository, branch, trusted upstream, single writer and clean checkout; fetch trusted upstream once. Fast-forward only if strictly behind and clean. Stop on dirty or ahead unless a verified owner-authorized local recovery exception applies to the registered attempt. Always stop on divergence, wrong identity, fetch failure or unknown authority; do not discard without explicit authorization. Read `workflow/v3/state.md`, then its exact CURRENT task record and only necessary source ranges. Execute the authorized next action immediately under ARMED_AUTONOMOUS; no routine confirmation, narrative repetition or directory enumeration. State owns control; Git owns facts; ICC is derived. Do not read or update state of other versions or packages. Read-only requests do not mutate. Map maintenance requires explicit authorization.

The invocation source is opaque. Use repository-scoped ownership and durable attempt evidence; session counts or idle/question states do not establish competing writes. Do not run host attachment/admission or inspect the caller. No alternate external CURRENT, router, flag or prerequisite.

## Armed package sections

This repository is unarmed. Package-specific armed sections — authority grants,
roadmap authorizations and recovery exceptions — are recorded here only by an
explicit owner decision at arming time, naming this repository's own package
and branch. They are never inherited from another repository, branch or release
bundle, and a bundle that ships an armed section for a different package is
rejected as authority leakage.