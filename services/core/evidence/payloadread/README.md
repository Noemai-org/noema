# services/core/evidence/payloadread

Date: 2026-12-06 · Status: built and tested; wired in `cmd/core`

## What this is for

The Reconciler needs the stored payload of an evidence item, but only if it is exactly the payload that was sealed. `Reader.Payload(ctx, tenantID, item)` reads it as the tenant's Trust login, re-canonicalises it and compares its hash with the item's `PayloadHash`. It also screens the payload for injection text through `evidence/injection`.

## Tasks and requirements

- ENV-04 – Normalised adapter payloads (slice 2a, noema#596) – In review, blocked=true (tasks.csv)
- EVD-06 – injection screen on the read (A372) – Done
- PERD REQs: REQ-CTX-001, REQ-CTX-007, REQ-AUD-001. SoT: INV-12, INV-19, INV-21, INV-02; AGENT-13.

## What is done

| Step | Rule | Refusal |
|---|---|---|
| Context | the caller's context has a deadline | `ErrNoDeadline` |
| Call | a reader, tenant, evidence ID, payload reference and a `sha256:` hash of 64 lower-case hex | `ErrUnusable` |
| Read | the tenant is the caller's (INV-12); any failure means "cannot be classified" | `ErrUnavailable` |
| Decode | exactly one JSON object, exact numbers (`json.Number`) | `ErrNotObject` |
| Canonical | no fraction, no exponent, no integer over 2^53-1; the cause is dropped | `ErrNotCanonical` |
| Hash | the canonical form's SHA-256 equals the item's hash | `ErrHashMismatch` |

On any error the object is nil and no error carries a payload, hash or reference. A read whose screen is missing is refused (A372). `cmd/core` wires it in `compose_injection.go`, `wire_screened_payloads.go` and `compose_trustinputs.go`. Tests include 300 generated payloads checked against the builder's hash and `screen_test.go`; the old README records 15 hand mutants killed (listed in the PR; not re-run).

## What is not done

- The payload size bound (a configuration value, noema#606) is not recorded as done.

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. A hash mismatch makes the item UNKNOWN silently upstream; where that is surfaced is an open question (`status/ENV-04.md`).

## What it needs

The Trust login's payload reader (`trustPayloads`, ruling A228) and the screener.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/reconciler` | caller | [../reconciler](../reconciler/README.md) |
| `evidence/injection` | screen | [../injection](../injection/README.md) |
| `evidence/layer` | the builder that wrote the hash | [../layer](../layer/README.md) |
| `cmd/core` | wiring | [../../cmd/core](../../cmd/core/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/payloadread/` (fake reader, no database).

## Sources and gaps

Read: old README, `payloadread.go` (grep), tasks.csv. The old README said the screener was not wired; the screen is part of the package now.
