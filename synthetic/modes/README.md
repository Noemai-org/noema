# synthetic/modes

Date: 2026-12-22 · Task: TRU-22 · Status: SYNTHETIC data for the bench; nothing here is a customer's setting or a default

## What this is for

A capability is inactive until an operator sets a mode for it (SoT v1.18 §39, TRU-21): with no setting the core issues no grant and dispatches no write. A benchmark or a demo that needs the core to dispatch a write therefore has to give its tenant a mode for each write capability, **through the provisioning command and the audit trail, never by weakening the gate**.

`bench_modes.synthetic.json` is the list the bench stack gives its SYNTHETIC tenants: a JSON array of `mode-change-request.v1` (the contract of the operator's own request), read by `services/core/cmd/modeinit`. It names each setting; it names no tenant (the command's `--tenant` does), no person (`--operator` does), and no waiver or evidence record.

| What it sets | Why |
|---|---|
| `GOVERNED` for each of the seven capabilities that a node of kind WRITE of the pack's action graphs calls: the three governed writes (`reverse_failed_debit`, `refund_unmatched_charge`, `place_dispute_hold`), and the four internal writes of the escalation and complaint plans (`create_escalation_case`, `record_investigation_evidence`, `route_to_internal_owner`, `log_complaint_reference`) | These are the writes the bench exercises. A handoff or escalation write is mode-gated like any other (status/TRU-21.md, CONFLICT 1): a customer enables its handoff capability explicitly, and the GW1 benchmark composition does so here. |
| `read_enabled` true, no window, the default segment, `expected_version` 0 | `GOVERNED` needs reads; there is no time window; the file seeds a first setting only. |

`GOVERNED` takes no evidence record here because the bench tenants are SYNTHETIC: their class is written by `deploy/compose/postgres/provision-tenants.sh` (`NOEMA_TENANT_CLASSES`, migration 0083) as the migrating role, which the operator cannot do. On a real tenant `GOVERNED` is refused until a committed capability evidence record or a Founder waiver exists. The effective mode is still the lowest of the request and the pack, connector-tier and policy caps: a governed write stays at SHADOW until its connector's qualification record is posted.

`bench_handoffs.synthetic.json` is where those tenants' handoffs go: the operator console alone, so nothing leaves the bench. The command makes this choice before it sets a mode, because `GOVERNED` is refused for a tenant with no chosen destination, and for a pack with no handoff step (REQ-TRU-017, A1855). **The `fin` pack declares no handoff step yet, so today the seven `GOVERNED` settings of this folder are refused for it (`HANDOFF_STEP_REQUIRED`).**

## What it is not

- Not a default. A capability the file does not name has no setting. Loading a pack, starting a stack or running the command with an empty file sets nothing.
- Not a way to override an operator: the command leaves a capability that has a setting exactly as it is.
- Not a demonstration of any threshold. No number is in it.

## How it is checked

`cd services/core && go test ./cmd/modeinit` reads this file through the command's own parser, and checks that it names exactly the capabilities of the pack's WRITE nodes (a write the pack gains and this file lacks fails the test).
