# services/core/record/bundle

Date: 2026-12-24 · Status: built and tested library; offline verifier and the anchor check (`VerifyAnchored`, `ExportAnchors`) work; no command runs them yet

## What this is for

An auditor can verify one tenant's Record offline from two files only: the bundle (the chain) and the key set (the published public keys). `Export` writes the bundle from the database; `Verify` checks a bundle against a key set with no database, no network and no key of ours. Same Record gives the same bytes (INV-21).

## Tasks and requirements

- REC-12 – Offline verifiable Record (N8, A830) – Unassessed (tasks.csv); `status/REC-12.md` records PR noema#1178 and the package is on main
- REC-07 – anchoring (`record/anchor`, on main; the anchor check reads its documents)
- PERD REQs: REQ-AUD-007 (offline half), REQ-AUD-001, REQ-AUD-006. SoT: INV-10, INV-11, INV-21. SEC-16 and OD-P-155 are cited.

## What is done

- `Export(ctx, db, tenantID)` reads the chain, head and the keys the events name in one read-only REPEATABLE READ snapshot, runs `Verify` over its own output and returns `ErrIntegrity` with nothing for a chain that does not verify. No migration needed.
- `Verify(bundleJSON, keysJSON)` checks, stopping at the first finding: the key set; the bundle format; the chain by `chain.VerifyRows`; every Ed25519 signature over `noema/record-event/v1\n` plus the RFC 8785 body (over `noema/record-event/v6\n` for an event of record-event.v6, A1680; `signing.RecordEventTagFor`); revoked keys (`UNTRUSTED_KEY`); and that the head is the newest event. A finding never carries a signature, payload or key.
- Formats: `noema/record-bundle/v1` and `noema/record-keys/v1` (see `format.go`).
- `VerifyAnchored(bundle, keys, anchors)` is `Verify` and then the anchor check, made by `anchor.Checker` over an in-memory view of the anchor set, so it cannot disagree with the live check. The anchor set (`noema/record-anchors/v1`) is every stored anchor version of the tenant (key, version ID, document as stored). It is a third input, taken by the auditor from the write-once store with the read-only credential, like the key set: an anchor inside the bundle would come from the place the chain comes from. Findings: `ANCHOR_MISMATCH`, `ANCHOR_TRUNCATED` (a chain cut at the tail with its head rewritten), `ANCHOR_MALFORMED` (also another tenant's key), `ANCHORS` (the set is not the format or not this tenant's, or has two different documents for one key and version). A chain finding comes first. The result says `CHECKED` with a count, `NONE` for an empty set (nothing was compared) or, from `Verify`, `NOT_CHECKED`.
- `ExportAnchors(ctx, reader, tenant)` writes that set from the store's read-only view, in key order; an unreadable store is an error with no document.
- Tests: 42 in-memory cases in `bundle_test.go`, six real-database tests in `export_test.go` (per `status/REC-12.md`).

## What a caller must check

A nil error is not enough. **A caller treats a Record as anchor-checked only when `err == nil` and `Result.Anchors == AnchorsChecked` (`CHECKED`).** With `NONE` or `NOT_CHECKED` the chain and the signatures verified, and nothing was compared with a store outside Postgres:

```go
res, err := bundle.VerifyAnchored(bundleJSON, keysJSON, anchorsJSON)
if err != nil {
	return err // a finding, or an input that is not the format
}
if res.Anchors != bundle.AnchorsChecked {
	return errNotAnchored // NONE: the set held no anchor. Say so; never report it as checked
}
```

- An anchor covers the chain up to its own sequence. Events after the newest anchor are covered by the chain and the signatures only: a rewrite of that tail is not detected until the next anchor is made. `AnchorCount` says how many anchors were compared, not how recent they are.
- This package's own files import no database, network or file API, and a test holds that for direct imports only. `anchors.go` imports `record/anchor`, whose `s3.go` imports `net/http`, so a program that links this package also links an HTTP client. `Verify` and `VerifyAnchored` open no connection.

## What is not done

- `Verify` alone still says `NOT_CHECKED` and a chain cut at the tail with its head rewritten still verifies through it (a test says so); only `VerifyAnchored` closes that. No anchor is made until a command runs the publisher (REC-07, SEC-16), so a real store has none yet; a tenant with none gets `NONE`, never `CHECKED`.
- No command reads the store with the read-only credential and calls `ExportAnchors` (no composition command exists, AGENT-14); the AWS read path is `anchor.S3`'s, unchanged.
- A size limit on the anchor set is not set (a new limit is a decision, AGENT-16); `status/REC-12.md` lists it.
- A command-line wrapper for auditors (a new deployable path needs the Founder's word, AGENT-14).
- Whether a chain with an `UNTRUSTED_KEY` finding may be exported for review is a Founder question.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1.
- The key set must come from the published copy, apart from the bundle, never from our servers (OD-P-155). The verifier's own files import no database, network or file API (a test enforces it).

## What it needs

A command that publishes anchors and one that runs the auditor's export and verify (EL; Founder for the six `ANCHOR_*` values).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | `VerifyRows`, event rows | [../chain](../chain/README.md) |
| `record/anchor` | the checker and the document format the anchor check reuses | [../anchor](../anchor/README.md) |
| `record/verify` | the same signature rule, online | [../verify](../verify/README.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

```
cd services/core && go test ./record/bundle/
```
The export tests need PostgreSQL with pgsodium (CI).

## Sources and gaps

Read: old README, `format.go`, `verify.go`, `status/REC-12.md`, tasks.csv. The old "draft, PR noema#1178" status is replaced by "on main" per `git log`. Not recorded: CI result for the merge.
