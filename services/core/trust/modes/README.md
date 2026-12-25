# trust/modes

Date: 2026-12-22 · Status: built (TRU-21, P1); not yet merged

## What this is for

The mode data model of a capability and the rules that guard it: two fields (`read_enabled`, `write_mode`), the five operator states as views, the caps, the one operator action that changes a mode, the GOVERNED evidence rule, and the two enforcement primitives Trust and Execution call. Pure: no clock, database or pack word.

## Requirements

REQ-TRU-017 (PERD v1.41); SoT v1.18 §39, PLAT-FR-18, BD-17, INV-12, INV-17; AGENT-16.

## What is in it

| File | What |
|---|---|
| `mode.go` | `Mode` (OFF < READ < SHADOW < ASSISTED < GOVERNED), `WriteMode`, `Window`, `Config`, `Behaviour` (the rows of SoT §39). |
| `caps.go` | `Effective` (the minimum of the request and the pack, tier and policy caps; an absent cap is OFF), `TierCap` (the connector tier gate's tiers). |
| `decide.go` | `Decide`: the change rules. Refuses without `mode.change`, a stale version (a raise), a raise without STEP_UP or with the kill switch on, a segment, and GOVERNED without evidence. A strict lowering is always accepted. |
| `evidence.go` | `ParseEvidenceRecord`, `CheckGoverned`: the D-25 capability evidence record on a real tenant (no waiver path, A1792 (d), A1895; the reader reads `capability-evidence-record.v2` and v1, and refuses any `founder_waiver` value with `ErrWaiverField`, A2134). |
| `gate.go` | `AuthorizeStep` (before a grant) and `RevalidateDispatch` (before a spend). |
| `modestore/` | Writes a change and its `CONFIG_CHANGED` Record event in one transaction (migrations 0080, 0081). |

The production gates are in `orchestrator/portadapters/modegate`; the ports are `trust/recorder.ModeGate` and `execution/controller.ModeGate` (E6b).

## What is not done

See `status/TRU-21.md`: the operator token verifier and the `ops` route, SHADOW's "decision it would have made" record and READ's no-decision path at intake, segments, the production source of evidence records and of a tenant's class, the console.

## How to run its tests

`cd services/core && go test ./trust/modes/... ./orchestrator/portadapters/modegate/`. The database tests start a local PostgreSQL; the Record-signing ones need the `pgsodium` extension (CI has it).
