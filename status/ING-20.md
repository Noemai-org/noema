# ING-20 · audit of `services/core/understanding` (AGENTS §3a table)

Date: 2027-01-01 · Owner: BO2 · Build nothing that deletes; removal waits for GW1 (A2096). Evidence is read from `main` at `41c1a9194` and later. "Decision" is the approved draft, confirmed or corrected row by row.

## The table

| Item | Decision | Evidence (read from the code) |
|---|---|---|
| `proposal/` | keep | The deterministic builder of an agent's intent-object.v5 from a proposal (`builder.go`), the only path the agent door uses. Tests `builder_test.go`, `admit_test.go`. |
| `gate_proposal.go` | keep | `Gate.AdmitProposal`, `AgentSession` (the nine facts), `ProposalIntent`. The agent door's schema gate (REQ-TRU-011, A1499, A1512). Imported by `cmd/core/wire_proposals_compose.go`. |
| `gate.go` | keep, MODE_1 branch removed at ING-20 | `Gate.Admit` is the closed-shape check of intent-object.v3, whose `source.mode` is MODE_1. `checkSource` (`gate.go:324`) is the MODE_1 branch: MODE_1 passes, MODE_2 is `MODE_NOT_ENABLED`, anything else `SOURCE`. Correction to the draft: removal is not only this function, because `gate_proposal.go:158` (`sharedView`) hand-builds a MODE_1-shaped document so a proposal meets the checks every intent meets. That view, and the slot, id, time and correlation checks it feeds, stay; only the mode and channel rules (text, voice, `asr_confidence`) go. |
| `identity.go` | keep | `overwrite` sets principal and tenant from the session (INV-12). Used by `Admit` and shared by the proposal gate. |
| `slots.go` | keep | Slot-type rules (`checkSlots`, `slotValid`, `unitOK`); no name of a currency (N18). Shared by both gates. |
| `packview.go` | keep | `NewPackView`, `UnitView`: the pack's nodes, slots and units, read from the mounted pack (A166). `NewPackView` is built in `cmd/core/compose_packunderstanding.go:61`. |
| `subject.go` | keep | `SubjectOf`: the pack's `subject_slot` of an admitted intent. Correction from the code: `understanding.SubjectOf` has no non-test importer in `cmd/` or `orchestrator/`; the agent door has its own `proposalPacks.SubjectOf` (`wire_proposals_compose.go:214`). Keep for now (adjacent to `restore.go` and the pack view); it is the first candidate to retire if the pack view no longer needs it. |
| `restore.go` | keep | `Gate.Restore` (A827): reconstitutes a stored admitted intent against its stored hash. Only non-test caller: `orchestrator/portadapters/slotanswer/stored_intents.go:62`. |
| `intentstore/` | keep | The tenant's reader and writer of admitted intents (`Latest`, `Admitted`). `resume` and `orchestrator/portadapters/slotanswer` import it. |
| `resume/` | keep, adopt for agents (ruling 2) | `Resolver.Open`: a reference that is not the session's own is `ErrNotFound`, and another principal's raises a SECURITY_EVENT (REQ-INP-004). Today it takes the customer `Session` only; the agent variant is ING-21 below. |
| `slotanswer.go` | adapt | `SupersedeWithSlot` builds v(N+1). Its comments speak of the person's words; the intent it builds is the same for a proposal's answer. Adapt the comments (and the `surface_form` field's wording in the tests), not the behaviour. |
| `optionanswer.go` | adapt | `SupersedeWithReference` and `FromInput`. Comments mention `surface_form` and "the model's confidence"; the reference it sets comes from Trust's candidate read, never a model. Adapt the comments. |
| `client.go` | retire | `Client.Compile`: the core's call to the model service. Importers outside `understanding`: `cmd/core/modelclient.go` (builder), `cmd/core/obs_metrics.go:181`, `cmd/core/wire_understanding.go:365` (wrappers) and `cmd/core/answer_slot.go:98` (the slot-answer re-compile). Retire the four together, with `answer_slot.go`'s compile step replaced by `SupersedeWithSlot` alone. |
| `interpreter/` | retire | The Interpreter (held-state, failover record, contradiction, keyslot, named, resumed). Importers: `orchestrator/portadapters/interpreter/`, `cmd/core/wire_interpreter.go`, `compose_named.go`, `compose_packunderstanding.go`, `wire_proposals_compose.go:103` (it uses `interpreter.RecordRecorder`, the recorder, which must be moved out before `interpreter/` goes).  |
| `cmd/core/modelclient.go`, `wire_interpreter.go` and their tests | retire | The mutual-TLS client of the model service and the composed Interpreter. `modelclient_test.go`, `wire_interpreter_test.go`, `wire_understanding_failovers_test.go` go with them. |
| `cmd/core/wire_understanding.go` (400 lines) | adapt | It loads the pack through the manifest, builds the schema gate, required slots, reconciliation rule set and evidence mapping, and one Interpreter per tenant. The pack, gate and evidence parts stay (the Trust and Evidence wiring take `RuleSet`, `Mapping`, `SealTimeout` from it); the Interpreter and the model-client settings (`EnvModelURL`, compile timeout) go. |
| `cmd/core/wire_understanding_compose.go`, `compose_packunderstanding.go` | adapt | The per-pack parts (PackView, required slots, subject reader, evidence mapping) stay; the "interpreter" gap and the declaration check for the conversation's pack go with the Interpreter. |
| `cmd/core/followups.go`, `followups_pack.go`, `messages_followup.go` | retire with the customer message route | A plain-text message on an existing conversation (`POST /v1/conversations/{id}/messages`), Bind and Take by investigation state. It serves the customer's words only. The agent's follow-up is `resume` plus the proposal route (ING-21), which share the state table but not this code. The state table (`orchestrator/verdictlifecycle`, `transitions.yaml`) is read elsewhere and stays. |
| `cmd/core/wire_understanding_resume_test.go`, `wire_understanding_speech_test.go` | retire, except the resume rows | The speech test retires with voice. The resume rows move to the agent resume tests. |

## Contract-version impact of removing the MODE_1 branch

- No contract changes. `intent-object.v3`, `enums.v1` (MODE_1, MODE_2) and `common.v1` are pinned; Record events already written carry them and must still verify. The change is Go only: `Gate.Admit` (v3) is retired with the customer path; `AdmitProposal` (v5, MODE_2, channel `proposal`) is the door.
- `enums.v4` (`ModeMODE2`) and `intent-object.v5` already carry the agent's mode; nothing is added.
- A stored v3 intent (customer path, older rows) is still read by `Restore` after removal: keep `Restore` reading v3, or the Record's reconstruction of old investigations breaks. This is the reason `restore.go`, `intentstore/` and `subject.go` are kept.
- The MODE_2 enablement (A1499: the deployment's Mode 2 setting) stays in `AdmitProposal`; the `MODE_NOT_ENABLED` reason stays in the closed reason list (removing a reason is a change to `errors`, which is pinned).

## Order of removal (after GW1)

1. Move `interpreter.RecordRecorder` (used at `wire_proposals_compose.go:103`) out of `interpreter/`. 2. Remove `followups*.go` and the customer message route with its tests. 3. Remove `client.go`, `modelclient.go`, `wire_interpreter.go`, `interpreter/`, and `answer_slot.go`'s compile. 4. Remove `checkSource`'s mode and channel rules and the MODE_1 shape in `sharedView`. 5. Adapt the comments of `slotanswer.go` and `optionanswer.go`. Each step is its own PR, tests first.

## Adversarial check

- A file missed: `grep -rln "understanding/interpreter\"" services/core` lists the importers above; each is placed. A row that names a file by what it "likely" does was checked against the file's own outline and its importers.
- Not verified: I did not run a build with each retire item removed; removal is deferred, so the importer lists are the evidence.
