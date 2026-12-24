# services/core/explanation/factsource

Date: 2026-12-06 · Status: built and tested; pure fact-building code, not yet composed in `cmd/core`

## What this is for

An explanation may say only what is known. This package turns already-read, typed source rows (a payment, a case) into the masked, bounded facts and "unknowns" of `explanation-facts.v2`. It reads no Record, no store and no clock. A value that cannot be made safely is an unknown with a why-code, never a guess. The database-reading half is in [rowreader](rowreader/).

## Tasks and requirements

- EXP-01 – Template-only explanations (ruling A155, slot inventory A209) – In progress, blocked=true (tasks.csv)
- EXP-05 – the code calls the payment-facts work EXP-05 (A556 under A665, A711, A676); tasks.csv titles EXP-05 "Operator evidence packet" (Backlog). See section 10.
- PERD REQs: REQ-EXP-001, REQ-EXP-002, REQ-SEC-003, REQ-SEC-004, REQ-AUD-003. SoT: INV-12, INV-13, INV-14, INV-19, INV-21; AGENT-13, AGENT-17.

## What is done

- `PaymentFacts(cfg, payment, asOf, label)` and `Case(cfg, caseRow, asOf, label)` build facts and unknowns: `payment.amount` (grouped, e.g. with commas), `account` (last four digits), `payment.time` (local words); `case.ref`, `case.team`, `case.clock` as the case rows allow.
- `PaymentSource` (`candidate.go`) builds the three payment kinds from a `candidates-response.v2` item through a consumer-side `CandidateReader` port. No item or an item that is not KNOWN (AMBIGUOUS included) gives three unknowns; another tenant's or resource's item and reader errors are typed errors with no fact. There is no recipient kind: no name leaves the candidates read (A676).
- Values never hold a digit run over four (checked with `record/payloadguard`); no time zone or exponent is defaulted.
- Tests: `factsource_test.go`, `candidate_test.go`, `dropped_kind_test.go`.

## What is not done

- The case team and clock facts are unknown or empty until their rows exist (per the old README).
- Amount facts still pass through `MaskText`, so an amount like `AAA 1,234.50` is shown; the old README marks this as open for the Architect (`status/CON-digit-tightenings.md`, noema#586).

## Blockers and constraints

- Must never show a full account reference or name, build a value from a row that is not KNOWN, default a time zone or exponent, or return a digit run over four. May import only the standard library, `internal/contracts` and `record/payloadguard`.

## What it needs

The composition (EL) that supplies the payment and locale seams.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `explanation` | consumes the facts | [../README.md](../README.md) |
| `factsource/rowreader` | reads stored rows | [rowreader](rowreader/README.md) |
| `evidence/candidates_api` | the candidate item shape | [../../evidence/candidates_api](../../evidence/candidates_api/README.md) |
| `record/payloadguard` | masking | [../../record/payloadguard](../../record/payloadguard/README.md) |
| Slot inventory | which kinds exist | [facts-inventory.md](../../../../packs/fintech/explanation/facts-inventory.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./explanation/factsource/...`.

## Sources and gaps

Read: `factsource.go` and `candidate.go` headers and function list, `status/EXP-05.md`, old explanation README. This folder had no README before. Not recorded: how the amount-masking question was settled.
