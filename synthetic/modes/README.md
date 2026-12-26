# synthetic/modes

Date: 2026-12-22 · Task: TRU-22 · Status: SYNTHETIC data for the bench; nothing here is a customer's setting or a default

## What this is for

A capability is inactive until an operator sets a mode for it (SoT v1.18 §39, TRU-21): with no setting the core issues no grant and dispatches no write. A benchmark or a demo that needs the core to dispatch a write therefore has to give its tenant a mode for each write capability, **through the provisioning command and the audit trail, never by weakening the gate**.

`bench_modes.synthetic.json` is the list the bench stack gives its SYNTHETIC tenants: a JSON array of `mode-change-request.v1` (the contract of the operator's own request), read by `services/core/cmd/modeinit`. `bench_modes.gw1.synthetic.json` is the same list for the GW1 stack, whose tenants also hold the account pack: the same seven, and `acct.cap.update_contact_channel`. A tenant's file must name the writes of every pack it holds, because a write with no mode is refused. A file must not name another pack's write, because the provisioning command refuses it. Each file names each setting; it names no tenant (the command's `--tenant` does), no person (the operator token of each setting does; on the bench, the stack's synthetic operator signs them), and no waiver or evidence record.

| What it sets | Why |
|---|---|
| `GOVERNED` for each of the seven capabilities that a node of kind WRITE of the pack's action graphs calls: the three governed writes (`reverse_failed_debit`, `refund_unmatched_charge`, `place_dispute_hold`), and the four internal writes of the escalation and complaint plans (`create_escalation_case`, `record_investigation_evidence`, `route_to_internal_owner`, `log_complaint_reference`) | These are the writes the bench exercises. A handoff or escalation write is mode-gated like any other (status/TRU-21.md, CONFLICT 1): a customer enables its handoff capability explicitly, and the GW1 benchmark composition does so here. |
| `read_enabled` true, no window, the default segment, `expected_version` 0 | `GOVERNED` needs reads; there is no time window; the file seeds a first setting only. |

`GOVERNED` takes no evidence record here because the bench tenants are SYNTHETIC: their class is written by `deploy/compose/postgres/provision-tenants.sh` (`NOEMA_TENANT_CLASSES`, migration 0106) as the migrating role, which the operator cannot do. On a real tenant `GOVERNED` is refused until the committed capability evidence record exists (the only route; there is no waiver). The effective mode is still the lowest of the request and the pack, connector-tier and policy caps: a governed write stays at SHADOW until its connector's qualification record is posted.

## What it is not

- Not a default. A capability the file does not name has no setting. Loading a pack, starting a stack or running the command with an empty file sets nothing.
- Not a way to override an operator: the command leaves a capability that has a setting exactly as it is.
- Not a demonstration of any threshold. No number is in it.

## How it is checked

`cd services/core && go test ./cmd/modeinit` reads the finance file through the command's own parser. `python3 -I tools/ci/test_bench_modes.py` checks that each file names exactly the capabilities of the WRITE nodes of its packs (a write a pack gains and the file lacks fails the test), and that each stack job uses the file of the packs its tenants hold.

## How the bench proves the modes were set this way (A2117, 2026-12-25)

Every G1 and GW1 stack job sets `NOEMA_BENCH_MODES=1`, so `make bench-up` runs `modeinit` once for each tenant of the stack, and then `make bench-modes-check`. The check reads the Record and the settings (`tools/ci/bench_modes.sql`, which changes nothing) and compares them with the stack's file (`tools/ci/bench_modes.py`). The job stops before a case runs unless, for each tenant and no other:

- the class is SYNTHETIC;
- each capability of the file has exactly one `CONFIG_CHANGED` event, written by the `admin` identity for `operator:op_synthetic_bench`, with no earlier setting and the file's mode;
- the settings are those and no more.

No workflow writes a mode in any other way (`tools/ci/test_bench_modes.py`, `OnlyThroughModeinit`).
