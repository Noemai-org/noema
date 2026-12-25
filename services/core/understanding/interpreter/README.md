# services/core/understanding/interpreter

Date: 2026-12-06 · Status: built and tested; wired per tenant in `cmd/core/wire_understanding.go`

## What this is for

The step between the model service's proposal and the admitted intent. `Interpreter.Interpret(ctx, Input)` takes the session, actor, correlation id and compile request, asks the model service to compile, runs the core's gate, records any refusal or identity override on the Record, and saves the admitted intent. The orchestrator's interpreter port calls it once per turn.

## Tasks and requirements

- UND-04 – Schema gate and core half of compile (rulings A166, A168, A177) – Done (tasks.csv)
- INP-01 – Conversation continuity (`Input.Prior`, follow-ups, contradiction) – Backlog; status files `INP-01*.md`
- UND-08 – Provider outage path (`provider_outage_test.go`, `failover_record_test.go`) – Backlog, blocked=true
- UND-17 – the core writes `source.raw_ref` from `INPUT_RECEIVED` – Done
- PERD REQs: REQ-INT-001, REQ-INT-002, REQ-INT-004, REQ-INP-002, REQ-INP-004, REQ-AUD-001. SoT: INV-02, INV-12, INV-16, INV-17, EC-E16.

## What is done

1. An incomplete input is `ErrInput` before any call.
2. Compile through `understanding.Client` (failure is a `*CompileFailure` or `ErrCompile`).
   With `Config.Failovers`, each provider failover the model service reports is appended as `PROVIDER_FAILOVER`, in order, before the gate (or before the outage's refusal). `cmd/core` sets it at both places it makes an Interpreter (UND-08).
3. `Gate.Admit`. A refusal is appended as `INTENT_REJECTED_AT_GATE` with `reason_codes` and returned as the gate's `*Rejection`; if the Record refuses, `ErrRecord` (the Record comes first).
4. A real identity override is appended as `SECURITY_EVENT PRINCIPAL_OVERRIDE_ATTEMPT` with field names only; the saved intent is the session's.
5. `intentstore.Store.Save` appends `INTENT_ADMITTED` and stores the row in one transaction (A177). A failed save is `ErrSave`.
6. Optional epoch port (A520): with `Config.Subject` and `Config.Epochs`, the epoch of the subject is read before the save; an unanswerable port is `ErrEpoch` and nothing is saved.
7. Speech confidence (AMB-04, REQ-AMB-007, REQ-VOI-003, `keyslot.go`): for a turn the caller marks `Input.Spoken`, the core adds `KEY_SLOT_LOW_ASR_CONFIDENCE` before the gate unless a threshold is configured (`Config.KeySlotThresholdBP`), the proposal agrees that the turn was spoken, and the utterance's confidence and that of every key slot (Quantity, Party, TimeRef) reach it. Missing, unreadable or contradictory reads as low. Example: threshold 8500 and an amount at 8499 gives the flag, so the turn needs the user; a typed turn is never touched.
8. A resource named by its reference (AMB-01, US-07, EC-A13, `named.go`): when the typed text holds exactly one reference in the pack's form (`Config.Named`), it replaces what the model found for that slot. `Config.Owner` says whether it is the session principal's. Theirs: the slot is RESOLVED to it and the pack's unsettled-reference flags go. Not theirs, or there is none: the slot stays UNRESOLVED with the reference as its words, and Trust refuses. A read that fails stops the turn (`ErrNamed`). A spoken turn, two references and none are left as compiled, but a bare reference among the model's words is always taken out.

No error message prints the input, proposal or document. `record.go` has `RecordRecorder` (events as `core-workflows`, one transaction per event, through the tenant's orchestrator login). Tests: `interpreter_test.go` (spies, real gate over the real pack), contradiction, follow-up, resumed and failover tests; `record_test.go` needs PostgreSQL with pgsodium.

## What is not done

- No threshold is configured in `cmd/core`: the pack contract has no member for the adopted value (DEC-2026-10-17, OD-P-30), so every spoken turn reads as low confidence until one exists (`status/AMB-04.md`).
- `INTENT_PROPOSED` is not recorded (the compile answer carries no provider or model version yet, per the old README).
- `Interpret` is not idempotent per input (the store's unique key refuses a second save of one intent version); a retrying caller decides what a retry means.

## Blockers and constraints

- No model in Trust (INV-01); model output is untrusted (INV-02). The Record comes first (EC-E16).

## What it needs

The mTLS model client, the gate over the mounted pack, the tenant's orchestrator login pool.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `understanding` | client and gate | [../README.md](../README.md) |
| `understanding/intentstore` | save | [../intentstore](../intentstore/README.md) |
| `evidence/epochport` | the `Epochs` port adapter | [../../evidence/epochport](../../evidence/epochport/README.md) |
| Orchestrator interpreter adapter | caller | [../../orchestrator/portadapters/interpreter](../../orchestrator/portadapters/interpreter/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./understanding/interpreter/`.

## Sources and gaps

Read: old README, `interpreter.go` and `record.go` file list, tasks.csv, status file names. Not recorded: UND-08's current scope.
