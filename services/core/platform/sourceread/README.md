# platform/sourceread

Date: 2026-12-23 · Status: slice 1 of EVD-07 built (the port's types and its checks); no connector implements `Reader` yet

## What this is for

The generic evidence port (EVD-07; A1766, A1800; design note in `status/EVD-07.md`, noema#1606). Every evidence read is one `Request` to one `Target` about one subject (`<kind>:<id>`, A1313); one `Answer` carries one or more `Observation`s that share one `Provenance` (A1250). `Versions` is a separate, optional capability (A1425). `SourceRole` (`roles.go`, A1108) is the closed role enum a candidate search will key its values by.

The port names no industry, source, field, case, complaint, escalation or route (INV-14, A1399, A1425). Connectors under `adapters/` implement it; evidence imports only it.

## Tasks and requirements

- EVD-07 (N2 and N3, built generic, inside G1). PERD: REQ-CTX-001, REQ-CTX-002, REQ-CTX-004, REQ-CTX-008. SoT: INV-12, INV-14, INV-19, AGENT-04, AGENT-09.

## What is done

- `port.go`: the types; `Scope.Validate` and `Request.Validate` (INVALID); `Provenance.Validate` and `Check` (MALFORMED: a source missing, extra or repeated, another subject's record, a payload that is not one JSON object, a provenance without a wire hash or the synthetic label). An empty `Answer` never passes `Check`.
- `ReadFailure` is a closed set of seven; `Known` says whether a value is one of them. `ErrorOf` finds the port's `ReadError` in an error chain through `Carrier`, which is how `adapters.ReadError` crosses today (`adapters/sourceread_bridge.go`).
- `evidence/layer.ClassifyError` and `evidence/readseal` use the port.

## What is not done

- Slice 2: `evidence/portread` onto `Reader` (the destination read fills two sources, A1250). Slice 3: the role-keyed candidate-search signature (A1800 answer 3). The subject record lists and the epoch stay on the adapter-typed ports until NEU-08 reports (A1800 answer 1).
- `Final` and `Complete` are carried, not judged: `Final` is the connector's own judgement (A1800 answer 5); the status function reads both.

## How to run its tests

`cd services/core && go test ./platform/sourceread/`
