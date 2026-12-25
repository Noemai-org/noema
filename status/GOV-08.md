# Status · GOV-08 (Founder; built by G2) · the demo tenant's time zone

# Session 2026-12-25 10:00 WAT · GOV-08

## Session summary
- What changed: the one script that creates tenant rows, `deploy/compose/postgres/create-tenants.sh`, takes `NOEMA_TENANT_TIMEZONE`, and the bench stack sets it to `Africa/Lagos` for its synthetic tenants. Before, every tenant row said `UTC`, while the pack and the explainer's setting said `Africa/Lagos`.
- Why: the Founder confirmed the zone (A2172, answering OQ-12): tenant data, never core.
- What it does not change: the core names no zone. With nothing set, the column's default (`UTC`) stands. A tenant that exists is never rewritten. Nothing in the product reads the column today: customer-facing times come from `NOEMA_EXPLAINER_ZONE` and the pack's `tenant_zone`, which already had this value.
- Risks, and how they are contained: a wrong name would mislead later readers of the row, so a name that PostgreSQL does not know stops the run before any tenant is created.
- Tests added (INV-14, A2172): three checks in `deploy/compose/postgres/test_init.sh`, seen failing first ("create-tenants.sh accepted a time zone that does not exist"). It passes on PostgreSQL 17.11.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read (a `deploy/` path) and the Founder's approval.
- Open questions (owner): none.
- Do not touch: tenants that exist.
