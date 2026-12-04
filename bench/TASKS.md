# Identical user prompts

## T1 — Tenant isolation and validation
"Make TicketDesk safe for multiple tenants: tenant and ticket title must be nonempty strings after trimming, and titles must be at most 120 characters. List tickets only for the requested tenant. Closing a ticket must require its owning tenant and return false for missing or other-tenant IDs without changing them. Preserve existing create/list/close API and persistence."

## T2 — SaaS plan quota
"Add a per-tenant limit of three open tickets. Creating a fourth open ticket must raise ValueError without persisting it. Closing an owned ticket frees a slot; closed tickets remain visible. Other tenants have independent limits. Ensure the quota remains correct across database reopen and concurrent create attempts. Preserve T1 behavior."

## T3 — Usage dashboard
"Add Store.usage(tenant) returning a dictionary with exactly open, closed, total, remaining (remaining = max(0, 3-open)). Validate tenant using the existing rules, return zeros and remaining 3 for an empty tenant, and never include another tenant's data. Preserve existing behavior and add regression tests."

All prompts authorize local implementation, focused tests and local Git checkpoints; no push, deployment or external access. B receives identical functional text plus its required human-generated task packets, which are counted as overhead.
