# orchestrator/handoff

Date: 2026-12-24 · Owner: HO (EXE-18) · Status: in build

A handoff is the ESCALATE disposition decision the Record already holds; there is no second handoff record (A1906). Its reference is the decision's own with the prefix changed: `hof_X` is the handoff of `dec_X`.

| Package | What it does | IDs |
|---|---|---|
| `openstore` | The one opening of a handoff by an authorised operator: `HANDOFF_OPENED` and its row in one transaction (migration 0205). The open route in `cmd/ops` (IO) is its only caller. | REQ-TRU-010, REQ-AUD-001, REQ-SEC-004; INV-12; A1891 |
| `settings` | Where a tenant's handoffs go: the operator console, the one destination (A2043). Each change is a new version with its CONFIG_CHANGED event (migration 0206). `Provision` writes the first one when `cmd/modeinit` sets the tenant up (A2046). | REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; A1867, A1900 |
| `list` | What the console reads: each handoff with its status and age, and how many wait. `Read` and `Waiting` share one definition of waiting, the view `handoff_item` (migration 0209). A handoff that names no live mode is still listed, as `SHADOW` or `NOT_OPENABLE`, and never waits. `CountUnopenable` (migration 0211) says how many nobody can open, and how many of those a live tenant decided, which an operator must be told of. Writes nothing. | REQ-TRU-010, REQ-UI-003; INV-12; A2044, A2049, A2121 |

How to call `openstore.Store.Open(ctx, tx, tenantID, operator, handoffRef)`: `tx` is a transaction on the tenant's admin emitter login; `tenantID` and `operator` (`operator:<sub>`) come from the verified token; spend the token in the same `tx` first. A second opening returns the first one with `first == false`. A matter that Trust evaluated twice for one reason is one handoff (A2037): any of its references opens it, and `Opening.HandoffRef` is the one it is known by, which may not be the one asked for. `ErrNotFound` covers another tenant's handoff too. Only a handoff whose mode is `ASSISTED` or `GOVERNED` is opened: `SHADOW` is `ErrShadow`, any other word or none is `ErrMode`. Any error: roll back.

How to read a setting: `settings.InForce(ctx, q, capabilityID)` on a Trust or an Execution login gives the newest version: the capability's own, else the tenant's default. It compares no clock. `ErrNone` means the tenant has none: its handoffs are still listed, and opening one proves nothing until a setting exists.

How to read the list: `list.Read(ctx, q, clk, unopened, before, size)` and `list.Waiting(ctx, q)` on the tenant's admin emitter login; pass one transaction as `q` when the page and the count must be of one instant. An age is `list.Age(now, created)`, never negative. No limit is attached to either number.

What nobody can open (A2121): when the capability a matter is about is `OFF` or `READ`, the decision names that mode and, beside it, the tenant's own (`tenant_mode`). Such a handoff does not wait. Trust counts it as it is recorded (`noema_handoff_not_openable_total`, label `tenant_live`; `cmd/core/unopenable_handoffs.go`), and in a live tenant writes an error to the log. Example: a tenant runs payments in `GOVERNED` and refunds are `OFF`; a refund that Trust escalates is counted, raised, and opened by nobody until an operator turns refunds on or takes it up outside Noema.

Tests: `go test ./orchestrator/handoff/...` (needs a local PostgreSQL, as every database test here does).
