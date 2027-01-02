# services/core/evidence/candidates_api

Date: 2026-12-06 · Status: built and tested library; no endpoint and no composition yet

## What this is for

`Reader.Read` answers the model service's question "which transactions might the customer mean?". It asks the candidate search as the request's tenant and principal (taken from the session, never from the model), and answers at most 20 candidate rows. No name leaves it: the answer holds an opaque counterparty reference, the amount in minor units and currency, the time, the last four digits, the direction and an exact recipient match share. Two recipients of one name have two ordinals when the source states different last four digits for them, and one where it does not tell them apart (AMB-03, `partynumbers.go`). It decides nothing and calls no model.

## Tasks and requirements

- EVD-04 – Principal-scoped candidate API for the model service – Backlog, blocked=true (tasks.csv; ruling A645 gives it to C2)
- PERD REQs: REQ-CTX-006 (primary), REQ-CTX-007, REQ-AMB-002, REQ-SEC-003. SoT: INV-01, INV-11, INV-12, INV-14, INV-21, AGENT-13, AGENT-15, AGENT-16. A676 (no names), A689 (amount range, money checks).

## What is done

- **PCK-07 B3 (2026-12-29, A1052, A1108):** the reader no longer imports a connector. It asks `sourceread.Searcher` (the role-keyed search of `platform/sourceread`) with bounds by role (`OCCURRED_AT`, `QUANTITY_MINOR`) and reads a record's values by role; `Config.Source` is a `sourceread.Searcher` and `Config.SourceID` the pack's source id (an opaque setting, OD-P-352). `adapters/synthetic_tushe.CandidateSource` is the stand-in's connector for it. The port's own check (`sourceread.CheckSearch`) holds every answer: an answer with no provenance is now refused (it was not checked before). The tests read through the connector, and `search_port_test.go` reads through a plain role-keyed fake.

- Output is `candidates-response.v2`; the input is `candidates-request.v1` (the Trust adapter's `CandidateReader` port still reads v1).
- Refusals: `ErrConfig` (no defaults: source, matcher, positive timeout, pack resource kind), `ErrRequest` (bad shapes, time window, amount range, surface over 64 characters; before the source is touched), `ErrRead`, `ErrTooMany` (the search is asked for 21), `ErrIncomplete`, `ErrMalformed`. An error is never an empty list; a complete empty page is an empty answer.
- Answer: newest first, ties on candidate id (INV-21). `cand_` id is 16 hex of a SHA-256 of tenant, principal and reference. `counterparty_ref` is `cp_1`, `cp_2`, ... numbered by first appearance within the answer only. `recipient_match` is an exact `{numerator, denominator}` from the `RecipientMatcher` port.
- Party known: when the pack has a `PARTY_KNOWN` field and `Config.Parties` is set, each candidate says whether the principal has dealt with its party before. The name goes into that port and never comes out; a failing port refuses the whole answer. With no port the field is absent and scores nothing. No implementation of the port is on `main`.
- A range of min 0 and max 0 returns the empty complete answer without calling the source (A689). Amounts are checked with the generated `money.v1` type and the 2^53-1 bound (a test reads the schema).
- Tests: `reader_test.go`, no database; faults are real expiring contexts and out-of-contract pages.

## What is not done

- No Record event: the pack has no evidence-source descriptor for the candidate search; whether a Trust re-read needs its own event is an open question (noema#741).
- The endpoint `POST /internal/v1/evidence/candidates` and its composition are EL's.
- A cross-set counterparty reference needs a Tushe beneficiary id or a key decision (an [OPEN] entry was requested of the Steward).
- Another principal's rows are the source's to exclude.

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. No name in an answer, error or log. No default for any number.

## What it needs

`evidence/partymatch` wired as the matcher; EL's endpoint; the Trust adapter moving to v2.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/partymatch` | the matcher (imports this package) | [../partymatch](../partymatch/README.md) |
| `adapters` | the candidate search | [../../adapters](../../adapters/) |
| Contracts | candidates request and response | [../../../../contracts/schemas](../../../../contracts/schemas/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./evidence/candidates_api/`.

## Sources and gaps

Read: old README, `reader.go` header via listing, tasks.csv, grep of importers. Not recorded: whether noema#741 was resolved.
