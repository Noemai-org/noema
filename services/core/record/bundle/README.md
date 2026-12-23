# services/core/record/bundle

Date: 2026-12-06 · Status: built and tested library; offline verifier works, anchor check not yet added

## What this is for

An auditor can verify one tenant's Record offline from two files only: the bundle (the chain) and the key set (the published public keys). `Export` writes the bundle from the database; `Verify` checks a bundle against a key set with no database, no network and no key of ours. Same Record gives the same bytes (INV-21).

## Tasks and requirements

- REC-12 – Offline verifiable Record (N8, A830) – Unassessed (tasks.csv); `status/REC-12.md` records PR noema#1178 and the package is on main
- REC-07 – anchoring (the anchor check waits for it) – Backlog, blocked=true
- PERD REQs: REQ-AUD-007 (offline half), REQ-AUD-001, REQ-AUD-006. SoT: INV-10, INV-11, INV-21. SEC-16 and OD-P-155 are cited.

## What is done

- `Export(ctx, db, tenantID)` reads the chain, head and the keys the events name in one read-only REPEATABLE READ snapshot, runs `Verify` over its own output and returns `ErrIntegrity` with nothing for a chain that does not verify. No migration needed.
- `Verify(bundleJSON, keysJSON)` checks, stopping at the first finding: the key set; the bundle format; the chain by `chain.VerifyRows`; every Ed25519 signature over `noema/record-event/v1\n` plus the RFC 8785 body (over `noema/record-event/v6\n` for an event of record-event.v6, A1680; `signing.RecordEventTagFor`); revoked keys (`UNTRUSTED_KEY`); and that the head is the newest event. A finding never carries a signature, payload or key.
- Formats: `noema/record-bundle/v1` and `noema/record-keys/v1` (see `format.go`).
- Tests: 42 in-memory cases in `bundle_test.go`, six real-database tests in `export_test.go` (per `status/REC-12.md`).

## What is not done

- The anchor check: the result says `Anchors: NOT_CHECKED` (`format.go`). A chain cut at the tail with its head rewritten still verifies (a test says so). The format will gain an `anchors` member when REC-07 is run.
- A command-line wrapper for auditors (a new deployable path needs the Founder's word, AGENT-14).
- Whether a chain with an `UNTRUSTED_KEY` finding may be exported for review is a Founder question.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1.
- The key set must come from the published copy, apart from the bundle, never from our servers (OD-P-155). The verifier's own files import no database, network or file API (a test enforces it).

## What it needs

REC-07's anchor documents; a decision on the auditor command; the six `ANCHOR_*` values (Founder).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | `VerifyRows`, event rows | [../chain](../chain/README.md) |
| `record/anchor` | future anchor check | [../anchor](../anchor/README.md) |
| `record/verify` | the same signature rule, online | [../verify](../verify/README.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

```
cd services/core && go test ./record/bundle/
```
The export tests need PostgreSQL with pgsodium (CI).

## Sources and gaps

Read: old README, `format.go`, `verify.go`, `status/REC-12.md`, tasks.csv. The old "draft, PR noema#1178" status is replaced by "on main" per `git log`. Not recorded: CI result for the merge.
