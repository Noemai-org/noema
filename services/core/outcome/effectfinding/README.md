# effectfinding

Date: 2026-12-10 · Status: built (OUT-06 slice 2, A1091); composed by nothing yet · SYNTHETIC data only

## What this is for

After a governed write whose outcome is not known (`OUTCOME_UNKNOWN`), Outcome reads `find_effect` through a read port, decides what the answer means with `effectverify.Decide`, and keeps the finding it believes on the Record. Execution's recovery reads that finding and nothing else to know whether an absence is on record (`execution/recovery`, `RecordFindings`; INV-37).

## Tasks and requirements

- OUT-06, slice 2 (A1091). REQ-VER-006, REQ-VER-008, REQ-AUD-001. INV-04, INV-07, INV-19, INV-37, INV-38, EC-E16, PERD 32.4. A1047, A888, A945, A1013, A1090.

## What it does

`Request.RemedyWatch` (OUT-06 slice 3 round 3, A1147): when a FOUND finding makes the write's verdict ACHIEVED (the remedy reaches ACHIEVED late), the writer puts the requested watch on `Write.Watch` and `outcome/store.FindingStore` opens it in the finding's transaction; for any other answer or verdict the Write carries none. The watch must be of the request's own slot (`remedy_watch_test.go`). The writer opens nothing itself.

`Writer.Record(ctx, Request)` runs one read, in this order, failing closed at each step and reading and writing nothing until the step before it holds:

| Step | Refusal |
|---|---|
| the request is well formed and the context has a deadline | `ErrRequest` |
| the pack's settle window and the connector's in-flight horizon are present (no default for either, AGENT-16) | `effectverify.ErrNoSettleTime`, `effectverify.ErrNoInFlightHorizon` |
| the settle window is over | `*verifier.ErrSettleWindowOpen` |
| the read has no finding yet (a redelivery gets the first delivery's finding, nothing is asked or written) | a lookup error is an error |
| `find_effect` is read and `Decide` gives the verdict | a failed read is UNKNOWN with its cause and writes nothing |
| the finding is written: the event, then the slot finding, in one transaction | any failure is an error and an empty result |

What is written, by `Decision.Answer` (the answer Outcome believes):

| Believed answer | VERIFICATION_READ payload `finding_answer` | Slot finding |
|---|---|---|
| ABSENT_AUTHORITATIVE (read strictly after the in-flight horizon and after the settle window) | ABSENT_AUTHORITATIVE | EFFECT_ABSENT_CONFIRMED |
| FOUND (whatever the predicate says) | FOUND | EFFECT_CONFIRMED (the slot is not moved) |
| NOT_YET_KNOWN, a FOUND or ABSENT read from before the settle window, an absence at or before the horizon | NOT_YET_KNOWN | none |
| a failed read, an undated, future or stale read, an answer of another kind | nothing is written | none |

The event is `VERIFICATION_READ`, `schema_version` 4.2, written by `core-outcome` as `core-outcome`, with `object_ref` the read's id (`evr_...`), and its payload is exactly the contract's `EffectFindingPayload`: `finding_answer`, `capability`, `target_ref`, `as_of`, `in_flight_horizon_seconds`. `capability` and `target_ref` are those of the write's `DISPATCH_ATTEMPTED`, so a finding about another write is none for this one.

The generated type checks a closed object, not the patterns of `common.v1`. `Finding.Payload` checks `PackId`, `ResourceRef` and `Timestamp` itself (`Patterns` returns them, and a test holds them equal to the contract).

The Postgres side is `outcome/store.FindingStore`. The package imports no execution, trust, adapter, provider or database package (a test).

## What is not done

See `status/OUT-06.md`, "Session 2026-12-10": the post-remedy watch, the incident, the late exposure record and the exposure release are not built (no payload, emitter or writer-side database function is decided); a verdict is returned, not stored; a FOUND finding does not settle the slot.

## How to run its tests

From `services/core/`: `go test ./outcome/effectfinding/` (doubles for the reader and the store); `go test ./outcome/store/ -run Finding` and `go test ./adapters/outcome_e2e/ -run Recovery` run against a real PostgreSQL and a real signed chain.
