# orchestrator/handoff

Date: 2026-12-24 · Owner: HO (EXE-18) · Status: in build

A handoff is the ESCALATE disposition decision the Record already holds; there is no second handoff record (A1906). Its reference is the decision's own with the prefix changed: `hof_X` is the handoff of `dec_X`.

| Package | What it does | IDs |
|---|---|---|
| `openstore` | The one opening of a handoff by an authorised operator: `HANDOFF_OPENED` and its row in one transaction (migration 0090). The open route in `cmd/ops` (IO) is its only caller. | REQ-TRU-010, REQ-AUD-001, REQ-SEC-004; INV-12; A1891 |
| `settings` | Where a tenant's handoffs go: the console only, or one connector and one channel the tenant named. Each change is a new version with its CONFIG_CHANGED event (migration 0091). | REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; A1867, A1900 |

How to call `openstore.Store.Open(ctx, tx, tenantID, operator, handoffRef)`: `tx` is a transaction on the tenant's admin emitter login; `tenantID` and `operator` (`operator:<sub>`) come from the verified token; spend the token in the same `tx` first. A second opening returns the first one with `first == false`. `ErrNotFound` covers another tenant's handoff too. Any error: roll back.

How to read a setting: `settings.At(ctx, q, capabilityID, at)` on a Trust or an Execution login gives the choice that held at that instant: the capability's own, else the tenant's default. `ErrNone` means the tenant chose nothing, so nothing may be sent.

Tests: `go test ./orchestrator/handoff/...` (needs a local PostgreSQL, as every database test here does).
