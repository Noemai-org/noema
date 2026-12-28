# Delta to the decision-tables row-security audit: `exposure_release_expired_grant`

> **Historical evidence, superseded on 27 Dec 2026 by [`schema-security-audit-0218.md`](schema-security-audit-0218.md)** (migration-pinned at 0218). Kept unchanged below as the record of what was true at its date. Do not rely on it for the current schema.

**11 Dec 2026 (Repo Steward), for the Security Reviewer.** A delta note, not an edit. [`decision-tables-row-security-audit.md`](decision-tables-row-security-audit.md) is frozen and is **not changed**. Source: ruling A1160 (Architect, Interim, 10 Dec 2026), which orders this note, with A1130 and A1158 (`DEC-2026-12-10-rulings-a1123-a1145` and `DEC-2026-12-11-rulings-a1148-a1166` in the `docs` repository). Not authority and not as-built: **the function does not exist on `main` at the time of writing** (C2's work, noema#1487 and #1488 and their stack). Whatever the migration and the tests say when it lands decides; this note says what the audit must check about it. SYNTHETIC

## Why the audit needs a delta

The audit covers `decision_record` and `decision_grant` as of migration 0012. A1130 adds a Trust-written release of an exposure reservation when a grant ends unspent, and A1158 widens it to every unspent grant. The function that does it reads and moves `decision_grant`, so it is a new path through the table the audit guards.

## What the rulings say the path does

- **Who releases (A1130, A1158).** Trust, at the grant's expiry. The sweep covers every grant that ended unspent, **whoever set it EXPIRED or VOID**: migration 0012 still lets `execution_rw` set both (the audit's "Triggers" and "Who holds a privilege" items), so a Trust-only sweep of grants Trust expired itself would leave a reservation taken for ever.
- **When it releases (A1130, A1158).** Only if the grant was **never spent**, and under a row lock, in the same transaction that moves the grant to its terminal state, so the grant cannot be spent after its room is given back.
- **Which reason (A1130; migration 0063).** `exposure_release` refuses any reason but `WATCH_CLOSED` and `REMEDY_UNDONE`. The expiry release needs a new reason, a migration and a contract change; the number and the reason belong to C2's pull request.

## What the audit's checks must be extended to cover (for SR, when the function lands)

1. **The reviewed list.** `TestEveryPathThatTouchesTheDecisionTablesHasBeenReviewed` fails for any new function that mentions either table until a person adds it to the reviewed list. The new function is on that list only with SR's read of it.
2. **`pg_temp`.** If the function is `SECURITY DEFINER` and reads `decision_grant`, it must pin `pg_temp` last (`TestEveryDefinerThatReadsTheDecisionTablesPinsItsSearchPathWithTempLast`).
3. **Privileges.** Who may execute it, and which role it runs as, against `TestOnlyTheReviewedRolesHoldAPrivilegeOnTheDecisionTables`. The audit's reading is that Trust and Execution are separate powers (BD-05): a release written by Execution, or a release function Execution may call, would break that.
4. **Tenant.** The function reads and moves only the login's tenant's grant and reservation (`decision_login_tenant()`, forced row security), so it cannot release another tenant's room.
5. **Spent and unspent.** A grant that was spent is never released by this path, whatever its status; a test names the case. A grant that is EXPIRED or VOID because Execution set it (0012) is released the same as one Trust set.
6. **Single use.** The release is idempotent under a replay (a second call for the same grant changes nothing), and a release followed by a spend is refused by the row lock, not by timing.
7. **Isolation level.** A1157 removes the READ COMMITTED-only guard from 0064 (watch and incident); the same expectation holds here: the guarantee comes from the row lock and a constraint at any isolation level, and a test runs it under SERIALIZABLE and READ COMMITTED.

## Not claimed

No migration, function or test is read here. Nothing in this note says the path is safe; it lists what to check. The audit stays dated at its migration level (0012); this delta is dated 11 Dec 2026 and refers to rulings, not code.
