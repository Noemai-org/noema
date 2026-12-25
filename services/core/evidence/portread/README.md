# services/core/evidence/portread

Date: 2026-12-24 · Status: built and tested with fake ports; used by `cmd/core`

## What this is for

This is where the Evidence Layer calls the read ports. `TransactionReader.ReadTransaction` reads one transaction through the generic port (`platform/sourceread.Reader`): one request for the primary source, one for the switch and one for the destination, whose one answer fills the destination and the finality source (A1250), and one evidence item for each source. `Reader.ReadCases` reads a transaction's case list and complaint list. `NextEpoch` reads the case list without recording and says what epoch a new intent about the transaction has. It is the only place that turns a port answer into a `layer.Observation`; the status is still given by `layer.AssignStatus`.

## Tasks and requirements

- ENV-04 – Normalised adapter payloads (wiring slice W1) – In review, blocked=true (tasks.csv)
- TRU-07 – Confirmation contract (case lists, rulings A461, A438) – In progress, blocked=true
- DEBT-54 part 2 (A520) is cited for `NextEpoch`; it is not a task ID in tasks.csv.
- PERD REQs: REQ-CTX-001, REQ-CTX-002, REQ-CTX-007, REQ-ENV-001, REQ-AUD-001, REQ-RES-001. SoT: INV-12, INV-19, INV-21, INV-23, AGENT-25.

## What is done

- Identity is the `Scope` the caller took from the session, passed to the ports unchanged (INV-12). Pack-driven source descriptors are passed in; no pack file is read and no industry vocabulary is in the code.
- A failed read is an item: UNAVAILABLE for an unavailable source, UNKNOWN (MALFORMED) for an unusable answer. The other ports are still read.
- `TransactionReader` (EVD-07 slice 2): an item is determinate only when the connector's answer is `Final`, `Complete` and carries its own effective time; the core keeps no list of states (A1254, A1800 answer 5). An answer whose `complete` member disagrees with its marker, or that holds a number that is not whole, is MALFORMED. `Versions` (A1425) puts the target's token in the primary payload; a token that cannot be read leaves the payload not complete.
- `PortScoped` gives `ReadCases` the generic port's `sourceread.Scope` for `evidence/readseal`; `TenantVersions` and `ScopedVersions` do the same for the version read (`versions.go`).
- Which values are final is the connector's judgement (`adapters/synthetic_tushe/transaction_source.go`, the defaults of ruling A148). The primary payload carries `complete: true` and `version_token` (A706, A692, A665).
- Record first: a Recorder refusal stops the call and nothing further is read (EC-E16).
- `ReadCases`: a list is KNOWN only when its own marker is complete; complaints are read per case only from a usable complete case list; a page contradicting its marker or over `MaxPayloadBytes` is an UNKNOWN item with no payload (A473). `NextEpoch` returns `ErrEpochUnknown`, never 1, for an unusable list.
- `ReasonOfMatter` (A2158) reads the reason the case system recorded for one case from the payload of a sealed case list. A list that is not whole, a case that is absent or listed twice, and a case with no reason are `ErrMatterReason`; nothing is defaulted.
- Each port call gets `ReadTimeout`; zero refuses every read (no default). `cmd/core` imports this package. Tests: `transaction_test.go`, `reader_test.go`, `cases_test.go`, `epoch_test.go`.
- `NextEpoch` counts a case as finished only in a status the pack declares terminal: `WithTerminalStatuses` sets them from the pack's `handoff` (EXE-18, A1858; `evidence/epochport` `ForPack`). Example: a pack that declares `["Done"]` moves the epoch on `Done` and on nothing else. A pack with no `handoff` keeps the one word used before (`epoch_terminal_test.go`).

## What is not done

- No read of a pack, and no candidate search.
- The case lists and the epoch still use the adapters' typed case port (EVD-07 slice 4).
- Only the first page of each list is read.
- The old README says the Compose bench wiring waited on EDG-01 slice 3b; its current state is not recorded.

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. A read retry budget is not set here (OD-P-112, AGENT-16). Labels: a successful read carries the adapter's `DataSource` and `Synthetic`.

## What it needs

Evidence-source descriptors from the pack; `MaxPayloadBytes` and `ReadTimeout` from configuration.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/sourceread` | the generic port | [../../platform/sourceread](../../platform/sourceread/README.md) |
| `adapters` | the case read port | [../../adapters](../../adapters/) |
| `evidence/layer` | status and builder | [../layer](../layer/README.md) |
| `evidence/epochport` | uses `NextEpoch` | [../epochport](../epochport/README.md) |
| `evidence/readhostility` | tests it under faults | [../readhostility](../readhostility/README.md) |
| `cmd/core` | composition | [../../cmd/core](../../cmd/core/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./evidence/portread/` (no database).

## Sources and gaps

Read: old README, `epoch.go` header, grep of importers, tasks.csv. Not recorded: which slice of the compose wiring is complete.
