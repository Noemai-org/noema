# adapters/fineract

As of 5 Dec 2026 (ENV-22; A861, A864, A874, A878, A885, A886, A887). SYNTHETIC use only.

**What it does.** The Action Connector adapter (`action-connector.v1`) for a core banking system that serves the Apache Fineract REST API. It only translates: no command layer, no retry, no policy.

**REQs.** REQ-CAP-007, REQ-EXE-007; INV-05, INV-07, INV-37, INV-38; BD-08.

**Run the tests.** `cd services/core && go test ./adapters/fineract/`

## The four writes

Write credential permissions in Fineract (A874 as corrected by A878). Reads use a second credential (INV-38) that needs `READ_SAVINGSACCOUNT` and `READ_CLIENT`.

| Operation | Fineract request | Fineract permission | `params` |
|---|---|---|---|
| `undo` | `POST /v1/savingsaccounts/{id}/transactions/{tx}?command=undo` | `UNDOTRANSACTION_SAVINGSACCOUNT` | `transaction_id` |
| `hold` | `POST /v1/savingsaccounts/{id}/transactions?command=holdAmount` | `HOLDAMOUNT_SAVINGSACCOUNT` | `amount_minor`, `currency` |
| `deposit` | `POST /v1/savingsaccounts/{id}/transactions?command=deposit` | `DEPOSIT_SAVINGSACCOUNT` | `amount_minor`, `currency`, `original_ref` (optional) |
| `client_update` | `PUT /v1/clients/{id}` | `UPDATE_CLIENT` | `mobile_no`, `email` |

Releasing a hold is prohibited (A878). There is no operation for it, `New` refuses a command whose name holds `release`, and `Apply` answers `REFUSED PROHIBITED_CAPABILITY` and sends nothing. **Undoing a hold releases it**, so `undo` is sent only for a deposit or a withdrawal on the named account.

**Runtime profiles (A885).** The four-permission credential exists only for the qualification kit. While this connector is tier C, no Noema runtime profile mounts a Fineract write credential: the runtime sets `Config.ReadOnly`, `New` then refuses any write credential, and `Apply` answers `REFUSED READ_ONLY` and sends nothing.

**The mapping (A925).** `routes.json` lists every request the adapter sends with the permission it needs; a test holds it equal to what the adapter sends. `connector-mapping.v1` cannot name a query (`?command=`), so this is its own document, and a gap in that contract.

The pinned release refuses a deposit without a payment type (`Config.PaymentTypeID`) and a hold without a reason (a fixed text is sent).

Example: command ID `x.cmd.credit_back` configured as `deposit`, `subject_ref x.account:12`, `params {"amount_minor":1050,"currency":"NGN"}`. A `subject_ref` inside `params` must equal the request's, else `SUBJECT_MISMATCH`. Command IDs and resource kinds come from configuration; the package holds no pack name.

## What this target cannot give

Read in the pinned source (Apache Fineract 1.16.1). A live probe has not confirmed them yet unless the pull request says so.

- **No lookup by key alone.** Fineract finds a transaction only under an account, so `find_effect` reads the account its `subject_ref` names (A886). It works after a restart.
- **A 200 proves nothing.** `APPLIED` is answered only after the subject's own record shows the effect; otherwise `TRANSPORT_UNKNOWN`. A key reused on another account is answered 200 and writes nothing.
- **A second undo is answered 200** by Fineract; the adapter answers `REFUSED ALREADY_REVERSED`. It reads the target before any undo, so this holds whatever version the caller holds (A940). Two undos in flight at once can both read the posting as unreversed: Fineract has no conditional write, and this does not close that.
- **An undo of a hold is answered 200** and releases it (run 47583361788, bench administrator), so the adapter refuses an undo aimed at a hold transaction (A925).
- **A different payload under a used key is not refused** (200, nothing written; run 47583361788). The qualification record names it as `NO_PAYLOAD_BINDING`.
- **Undo and client update carry no key**, so they are never found by key.
- **Never `ABSENT_AUTHORITATIVE`.** No in-flight horizon is established; `describe` gives the contract's maximum.
- **`describe` claims only what was observed:** read-your-writes held; atomic apply was not observed (no control fails a command part way), a key's scope is not one the contract can name, and no dedup window is declared, so it says `atomic: false`, `dedup_scope: NONE`, window as configured. Unproven: atomicity, the key's lifetime.
- **No version or conditional write.** The version token is a digest of the state; the adapter compares it just before writing. Another writer can still act in between.
- **No per-original rule** and **no per-customer credential scope** (A874): Noema's effect slot and grant are the controls.
- **The key** is sent as `Idempotency-Key` in base64url (43 characters; the column holds 50, a Noema key has 71). Fineract scopes it by action and entity, not by account or request body, so a replayed answer counts only if the subject's own record shows the key.
- **Dates, not instants:** a found effect's `applied_at` has a zero time of day.

## Not built

The mapping from a pack's capabilities to this configuration, its composition into the core (EXE-15 owns the connector runtime), a live run through the hostility proxy.
