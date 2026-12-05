# adapters/fineract

As of 5 Dec 2026 (ENV-22; A861, A864, A874, A878). SYNTHETIC use only.

**What it does.** The Action Connector adapter (`action-connector.v1`) for a core banking system that serves the Apache Fineract REST API. It only translates: no command layer, no retry, no policy.

**REQs.** REQ-CAP-007, REQ-EXE-007; INV-05, INV-07, INV-37, INV-38; BD-08.

**Run the tests.** `cd services/core && go test ./adapters/fineract/`

## The four writes

Write credential permissions in Fineract (A874 as corrected by A878). Reads use a second credential (INV-38) that needs `READ_SAVINGSACCOUNT` and `READ_CLIENT`.

| Operation | Fineract request | Fineract permission | `params` besides `subject_ref` |
|---|---|---|---|
| `undo` | `POST /v1/savingsaccounts/{id}/transactions/{tx}?command=undo` | `UNDOTRANSACTION_SAVINGSACCOUNT` | `transaction_id` |
| `hold` | `POST /v1/savingsaccounts/{id}/transactions?command=holdAmount` | `HOLDAMOUNT_SAVINGSACCOUNT` | `amount_minor`, `currency` |
| `deposit` | `POST /v1/savingsaccounts/{id}/transactions?command=deposit` | `DEPOSIT_SAVINGSACCOUNT` | `amount_minor`, `currency`, `original_ref` (optional) |
| `client_update` | `PUT /v1/clients/{id}` | `UPDATE_CLIENT` | `mobile_no`, `email` |

Releasing a hold is prohibited (A878). There is no operation for it, `New` refuses a command whose name holds `release`, and `Apply` answers `REFUSED PROHIBITED_CAPABILITY` and sends nothing.

The pinned release refuses a deposit without a payment type (`Config.PaymentTypeID`) and a hold without a reason (a fixed text is sent).

Example: command ID `x.cmd.credit_back` configured as `deposit`, `params {"subject_ref":"x.account:12","amount_minor":1050,"currency":"NGN"}`. Command IDs and resource kinds come from configuration; the package holds no pack name.

## What this target cannot give

Read in the pinned source (Apache Fineract 1.16.1). A live probe has not confirmed them yet unless the pull request says so.

- **No lookup by key alone.** `find_effect` carries only the key; Fineract finds a transaction only under an account. The adapter searches the accounts it has been asked about since it started, and otherwise answers `NOT_YET_KNOWN`.
- **Undo and client update carry no key**, so they are never found by key.
- **Never `ABSENT_AUTHORITATIVE`.** No in-flight horizon is established; `describe` gives the contract's maximum.
- **No version or conditional write.** The version token is a digest of the state; the adapter compares it just before writing. Another writer can still act in between.
- **No per-original rule** and **no per-customer credential scope** (A874): Noema's effect slot and grant are the controls.
- **The key** is sent as `Idempotency-Key` in base64url (43 characters; the column holds 50, a Noema key has 71). Fineract scopes it by action and entity, not by account or request body, so a replayed answer counts only if the subject's own record shows the key.
- **Dates, not instants:** a found effect's `applied_at` has a zero time of day.

## Contract notes (CON-11)

`apply` has no subject member, so the subject travels as `params.subject_ref`. `find_effect` has no subject member either (see above).

## Not built

The mapping from a pack's capabilities to this configuration, its composition into the core (EXE-15 owns the connector runtime), a live run through the hostility proxy.
