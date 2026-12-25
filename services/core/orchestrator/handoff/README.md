# orchestrator/handoff

Date: 2026-12-24 · Owner: HO (EXE-18) · Status: in build

A handoff is the ESCALATE disposition decision the Record already holds; there is no second handoff record (A1906). Its reference is the decision's own with the prefix changed: `hof_X` is the handoff of `dec_X`.

| Package | What it does | IDs |
|---|---|---|
| `openstore` | The one opening of a handoff by an authorised operator: `HANDOFF_OPENED` and its row in one transaction (migration 0090). The open route in `cmd/ops` (IO) is its only caller. | REQ-TRU-010, REQ-AUD-001, REQ-SEC-004; INV-12; A1891 |
| `settings` | Where a tenant's handoffs go: the console only, or one connector and one channel the tenant named. Each change is a new version with its CONFIG_CHANGED event (migration 0091). | REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; A1867, A1900 |
| `delivery` | Takes a handoff to the connector of its own setting, once: one stored grant, one send, Outcome's verdict, or one `OPS_ALERT_RAISED` (migration 0095). It sends nothing itself and moves no investigation. | REQ-TRU-010, REQ-EXE-006, REQ-AUD-001; INV-03, INV-04, INV-07; A1852, A1881 |

How to call `openstore.Store.Open(ctx, tx, tenantID, operator, handoffRef)`: `tx` is a transaction on the tenant's admin emitter login; `tenantID` and `operator` (`operator:<sub>`) come from the verified token; spend the token in the same `tx` first. A second opening returns the first one with `first == false`. `ErrNotFound` covers another tenant's handoff too. Any error: roll back.

How to read a setting: `settings.At(ctx, q, capabilityID, at)` on a Trust or an Execution login gives the choice that held at that instant: the capability's own, else the tenant's default. `ErrNone` means the tenant chose nothing, so nothing may be sent.

How to list a tenant's handoffs for the console: `delivery.List(ctx, q, clock, unopened, before, size)`, newest first, on the tenant's control-plane login (migration 0096). It writes nothing. A `Row` holds the Record's codes, the masked target and the status; the caller puts the pack's words in their place. `Page.Next` is the cursor of the next page and is 0 on the last. The status comes from `delivery.Next`, the courier's own rule, so the console never says more than the Record proves.

How a delivery goes, one step per round of `delivery.Courier.SweepDue` (`delivery.Next` is the whole rule):

| What the Record says | What is due |
|---|---|
| No grant chosen | Ask Trust, store the grant, have Execution spend it |
| A grant, not spent | Have Execution spend it. An expired one is voided and the delivery ends |
| Spent, no receipt | Wait until the grant expires, then store a receipt that says that nothing is known |
| A receipt, no verdict | Have Outcome verify it |
| `ACHIEVED` | Nothing: Outcome's own sweep records the arrival, and the investigation moves |
| Any other end | One alert, and no automatic work again: `FAILED`, `UNKNOWN`, `HELD_SENDING_STOPPED` or `NOT_CONFIGURED` |

Tests: `go test ./orchestrator/handoff/...` (needs a local PostgreSQL, as every database test here does).
