# services/core/orchestrator/portadapters/trustpg2

Date: 2026-12-06 · Status: built and composed in cmd/core

## What this is for

A second set of Postgres readers and writers for Trust's confirmation and clarification paths. `Clarifications.ByID` finds the stored question a customer is answering. `Requests` opens a confirmation request and looks one up by id. `RecordEvents` appends the confirmation Record events in the store's own transaction. Each runs as the tenant's own login.

## Tasks and requirements

- TRU-12 – Mode 2-compatible Trust interface kept clean... – In progress (blocked=false) per tasks.csv (cited in `requests`/`record_events`; `status/TRU-12-confirmation-store.md`, `TRU-12-request-by-id.md`, `TRU-12-confirmations-record-events.md`).
- AMB-03 – Answer binding – Backlog per tasks.csv (clarification lookup; migration 0044).
- REQ-TRU-009, REQ-AMB-005; INV-12.

## What is done

- `clarifications.go` (`Clarifications.ByID`, type `Asked`), `requests.go` (`Requests.Open`, `Requests.LookupAt`), `record_events.go` (`RecordEvents.Received`, `Expired`).
- `record_approval.go` (TRU-15): an approval admitted on a token of its own is recorded with its evidence (method, login time, channel, binding hash), signed by Trust's `Signer`, at record-event minor 4.14. The evidence's binding hash must be the stored request's. With no signer, or evidence not in the contract's form, neither the answer nor the event is stored. An answer with no evidence is written as before (3.0).
- Tests: the question an id names is read with what the answer route needs; another tenant's, unknown or non-CLARIFY record is not found; two records with one clarification id are an error; a request is read by id and at the database's precision; a request exactly at its expiry is expired; answers append CONFIRMATION_RECEIVED in the store's transaction and a failed append stores no answer; the store has no creator of confirmation requests (`no_creator_test.go`).
- Used by `slotanswer/handler.go`- TRU-23: `Requests.Answer` refuses an answer by the request's own requester for any requirement but SELF (`ErrSelfApproval`, in the answer's own transaction); `approval_invariants_test.go` runs real parallel answers against the real database.
- Used by `slotanswer/handler.go`, `cmd/core/wire_decisions.go`, `cmd/core/compose_confirmations.go`.

## What is not done

- Nothing found missing in the folder beyond the task rows above being open.

## Blockers and constraints

- Generic rules for everything under `services/core/orchestrator`: no industry or country term in code (INV-14, AGENT-04); the four powers stay separate and no component authorises itself (BD-05, AGENT-22); tenant and principal come only from the authenticated session (INV-12); `trust`, `execution` and `outcome` internals are not imported (SoT section 51, checked by `arch-lint.yml`). `.github/CODEOWNERS` lists no line for `services/core/orchestrator`, so no founder-protected path applies, but AGENTS.md section 11 makes `AGENTS.md`, `contracts/` and `packs/` Tier 1 and a change here that touches them follows those rules.
- The Record comes first: if the append fails nothing is stored (EC-E16). An approver id with a colon is refused. The store does not create confirmation requests (Trust's Writer does).

## What it needs

- Migration 0032 (confirmation request and answer tables) and 0044 (clarification index).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| slotanswer | calls `Clarifications.ByID` | [services/core/orchestrator/portadapters/slotanswer](../slotanswer) |
| trust adapters | Confirmation path in Trust | [services/core/orchestrator/portadapters/trust](../trust) |
| migrations | 0032, 0044 | [services/core/migrations](../../../migrations) |
| cmd/core | composition root that wires it | [services/core/cmd/core](../../../cmd/core) |
| `core.yml` workflow | CI job that runs the core tests (shards, `go test -race`) and `go vet` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |

## How to run its tests

From `services/core/`: `go test ./orchestrator/portadapters/trustpg2/`. Also `make test` (the Makefile runs `cd services/core && go test ./...`); CI runs the same with `-race` in `.github/workflows/core.yml`. (needs PostgreSQL).

## Sources and gaps

- Read: `clarifications.go`, `requests.go`, `record_events.go` headers and test names.
- Package has no `doc.go` or package comment; its description here comes from the code and test names.
