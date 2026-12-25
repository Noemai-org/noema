# services/core/understanding

Date: 2026-12-06 · Status: the core's side of the Understanding boundary is built and wired into `cmd/core`

## What this is for

A model service turns a customer's words into a proposed Intent Object. The core must never trust that proposal. This package is the core's second check: it admits an intent only through `Gate.Admit` (closed shape plus explicit rules), overwrites the principal and tenant from the authenticated session, computes the intent hash, and holds the client that calls the model service's compile route. Trust only ever receives an `AdmittedIntent`, which has no constructor except `Gate.Admit`. The orchestrator, the edge messages route and Trust's intake call into it.

## Tasks and requirements

- UND-04 – Schema gate in the model service and again in core; principal and tenant overwritten from the session – Done (tasks.csv)
- UND-14 – The compile route – In progress; UND-16 – live compile acceptance run – In review, blocked=true
- UND-08 – Provider outage path (failover reasons reach the Record) – Backlog, blocked=true
- AMB-03 – Answer binding (the slot-answer next version, `slotanswer.go`) – Backlog, blocked=true; ruling A563, A743
- INP-01 – Conversation continuity – Backlog
- PERD REQs: REQ-INT-001, REQ-INP-002, REQ-INT-002 (client), REQ-AMB-001. SoT: INV-02, INV-12, INV-06, INV-14, AGENT-09, AGENT-10. Boundary 4 of PERD section 18.4.

## What is done

- `gate.go`: `Gate.Admit(raw, session, correlationID)` returns an `Admission` or a `*Rejection`. Closed shape of `intent-object.v3` (unknown, repeated, missing and null members refused; confidences are integers in basis points, A173), then rules: status `VALIDATED`, schema `3.0`, intent id and version, supersedes chain, correlation equal to the edge's, Mode 1 only, pack id and version equal to the loaded pack, node known, every slot named by the node and of its type, outcome refs a subset, signature exactly the neutral marker, `principal_type` and `asserted_by` exactly `unset` (otherwise `IDENTITY_SET_BY_MODEL`, A195). All reasons are collected; a rejection never quotes the object.
- `gate_proposal.go` (BEN-39 P5; REQ-TRU-011; A1499; A1512): `Gate.AdmitProposal(raw, agentSession, correlationID, enabled)` admits an agent's proposal-built `intent-object.v5`. Off (`enabled` false, the deployment's Mode 2 setting absent or off) it is `MODE_NOT_ENABLED`. On, the same closed decode and the same shared checks run (status, ids, time, correlation, pack, node, slots, outcomes, the unsigned marker), and the proposal rule adds: version 1 only, no ambiguity flag, source MODE_2 `proposal` with no locale or ASR confidence, and a principal equal to the verified agent session member for member (tenant, principal, authn ref, type, asserted by, actor AGENT, delegation, agent, assurance SESSION, all nine facts), otherwise `PRINCIPAL_MISMATCH`. `Admit` is unchanged and still refuses MODE_2. The builder is `understanding/proposal`.
- `packview.go`: `NewPackView` reads the node, slot and outcome tables from the mounted pack (`packs/fintech_v1.json`); nothing is hard-coded (A166 item 4). `slots.go`: per-type slot rules (RESOLVED needs a `resolved_ref`, INV-06).
- `identity.go`: overwrite from the session; reports the names of identity members that differed (for `PRINCIPAL_OVERRIDE_ATTEMPT`). `canonical`/`hashOf` give the JCS form and hash after the overwrite.
- `client.go`: `Client.Compile` (deadline required, strict decode, optional `failovers` of A790, bounded read, no redirects, error envelope mapped to four classes). It holds no credential.
- `restore.go` (A827): reconstitutes a stored admitted intent verbatim, checked against its stored hash. `slotanswer.go`: builds version N+1 with one answered slot, then the gate re-runs. `subject.go`: reads the pack's `subject_slot`.
- Wiring: `cmd/core/modelclient.go`, `wire_understanding.go`, `messages_route.go`. Tests include a 10,000-case unknown-field run with a fixed seed; `testdata/rapid/` holds a `rapid` counterexample file (data only; see section 10).

## What is not done

- Old "open" items that the files read show changed: the fractional-hash question is closed by integer basis points (A173); `Session` fields mapping to the edge principal appear in `cmd/core/messages_route.go`. No JSON Schema validator exists in Go (AGENT-14), so the gate is the generated decode plus explicit rules; `tools/contracts` validates the same fixtures in Python.
- Not recorded: the compile route's live acceptance (UND-16 In review).

## Blockers and constraints

- Not a protected path in CODEOWNERS, but Tier 1 reviews apply to anything Trust consumes. No model in Trust (INV-01); model output is untrusted data (INV-02). The core never signs on the model's behalf.

## What it needs

The model service compile route; the mounted pack; the edge session fields (`authn_ref`, `principal_type`, `asserted_by`).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `understanding/interpreter` | orchestrates compile, gate, save | [interpreter](interpreter/README.md) |
| `understanding/intentstore` | stores admitted intents | [intentstore](intentstore/README.md) |
| `understanding/resume` | follow-up resolver | [resume](resume/README.md) |
| Model service | the compile route | [../../model](../../model/) |
| Trust intake | consumes `AdmittedIntent` | [../trust/intake](../trust/intake/) |
| Pack | node and slot tables | [../../../packs/fintech_v1.json](../../../packs/fintech_v1.json) |
| CI | core and model workflows | [core.yml](../../../.github/workflows/core.yml), [model.yml](../../../.github/workflows/model.yml) |

## How to run its tests

`cd services/core && go test -race ./understanding/...`.

## Sources and gaps

Read: old README, file headers of `restore.go`, `slotanswer.go`, `subject.go`, cmd/core grep, tasks.csv. `testdata/rapid` holds one committed counterexample (`.fail`); AGENTS section 15 says such files are committed only for a real defect, and the file's origin is not recorded.
