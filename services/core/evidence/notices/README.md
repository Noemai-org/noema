# services/core/evidence/notices

Date: 2026-12-24 · Status: built; wired in `cmd/core/compose_notices.go`

## What this is for

Reads what a delivered notice names: its source, its id, its type, its time and the subject it is about. A notice is a hint to read the source again and never a fact (INV-19): nothing else of its payload leaves this package. The package also names the relay's client for `cmd/core`.

## Tasks and requirements

- OUT-04 · REQ-API-008, REQ-CTX-007 · INV-12, INV-14, INV-19 · EC-S21.

## The sources file

```json
{"sources": [{"source": "syn.src.one", "tenant_id": "ten_synthetic", "subject_member": "thing_ref", "subject_kind": "syn.thing"}]}
```

Each source is bound to one tenant, the payload member that holds the reference, and the kind of the subject (the part of `subject_ref` before the colon). A notice cannot choose its tenant: a `tenant_id` in its payload is not read. The file is deployment configuration; no source, member or kind is named in code.

A body that is not an `inbound-event.v1` is `NOT_THE_CONTRACT`; a source that is not bound is `UNKNOWN_SOURCE`; a body with no usable reference is `NO_REFERENCE`. Each is counted, and the next delivery is read.

## How to run its tests

From `services/core/`: `go test ./evidence/notices/`.
