# platform/sourceread

Date: 2026-12-26 · Status: slices 1 to 3 of EVD-07 built, slice 4 (the lists) in review; `adapters/synthetic_tushe.TransactionSource` implements `Reader` and `cmd/core` reads through it; no connector implements `Searcher` yet

## What this is for

The generic evidence port (EVD-07; A1766, A1800; design note in `status/EVD-07.md`, noema#1606). Every evidence read is one `Request` to one `Target` about one subject (`<kind>:<id>`, A1313); one `Answer` carries one or more `Observation`s that share one `Provenance` (A1250). `Versions` is a separate, optional capability (A1425). `SourceRole` (`roles.go`, A1108) is the closed role enum a candidate search will key its values by.

The port names no industry, source, field, case, complaint, escalation or route (INV-14, A1399, A1425). Connectors under `adapters/` implement it; evidence imports only it.

## Tasks and requirements

- EVD-07 (N2 and N3, built generic, inside G1). PERD: REQ-CTX-001, REQ-CTX-002, REQ-CTX-004, REQ-CTX-008. SoT: INV-12, INV-14, INV-19, AGENT-04, AGENT-09.

## What is done

- `port.go`: the types; `Scope.Validate` and `Request.Validate` (INVALID); `Provenance.Validate` and `Check` (MALFORMED: a source missing, extra or repeated, another subject's record, a payload that is not one JSON object, a provenance without a wire hash or the synthetic label). An empty `Answer` never passes `Check`.
- `search.go`: a `SearchRequest` with one bound per `SourceRole` and a `SearchAnswer` whose values are keyed by role. `CheckSearch` refuses an answer that is not whole, that is whole and also names a next page, or that is over the limit (INV-19).
- `list.go`: a `ListRequest` for every record of one kind about one subject, and a `List` of `Listed` records with the source's own marker. It judges nothing; `evidence/portread.ListReader` checks every record and derives the epoch (slice 4).
- `ReadFailure` is a closed set of seven; `Known` says whether a value is one of them. `ErrorOf` finds the port's `ReadError` in an error chain through `Carrier`, which is how `adapters.ReadError` crosses today (`adapters/sourceread_bridge.go`).
- `evidence/layer.ClassifyError` and `evidence/readseal` use the port.

## What is not done

- No connector implements `Searcher`: the candidate search still runs on the adapters' typed port (A1800 answer 3 asks for the signature only).
- `cmd/core` still reads the record lists and the epoch through the typed case port, until the third pull request of slice 4 switches it.
- `Final` and `Complete` are carried, not judged: `Final` is the connector's own judgement (A1800 answer 5); `evidence/portread` makes an item determinate only when both are true.

## How to run its tests

`cd services/core && go test ./platform/sourceread/`
