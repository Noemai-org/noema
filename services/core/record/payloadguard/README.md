# services/core/record/payloadguard

Date: 2026-12-06 · Status: built and tested; called on every Record append and by the display and explanation paths

## What this is for

No Record payload string may hold a run of more than four digits (so an account number never reaches the log). `Check` refuses such a payload before anything is signed or written. `Mask` and `MaskText` keep only the last four digits of a run when a fact is shown, and are the one definition of "a run of digits" used by the reconstruction, the explanation fact source and the answer builder.

## Tasks and requirements

- REC-10 – Record append guard (digit run longer than 4 refused) – Backlog, blocked=true per tasks.csv; the code is present and called (see section 10)
- REC-01 – Record append (calls the guard) – Done
- Rulings cited in code: A154, A184, A193, A194, A201, A231, A259, A279, A308, A331, A2159, A2318 (rulings, not task IDs). DEBT-30 is a debt entry.
- PERD REQs: REQ-AUD-003, REQ-SEC-003, REQ-UI-001. SoT: AGENT-13.

## What is done

- `Check` enforces `Limit` (4), with exemptions: typed IDs by shape, the intent reference by its one parser `contracts.ParseIntentRef` (CON-08, A337; `@007`, `@0` and a version of ten digits are not exempt), RFC 3339 timestamps, and the receipt's transport class at exactly two top-level paths (`/transport_result`, `/raw_status`, a finite vocabulary kept in step with the execution controller by a test).
- Money exemption: a whole string `AAA 1,234.50` (three capitals, up to nine integer digits) is exempt only at the customer-visible text paths listed in `customerVisibleTextPaths` (A331). `MaskText` has the money exemption; `Mask` does not.
- The reference the target minted is accepted as one token of at most 64 characters with no space (A193): at `external_ack` and `target_ref` in every event type and, in `CANDIDATES_RESOLVED` only, at the top-level `resolved_target` and `resolved_candidate_id` and at the `candidate_id` of each item of `candidates` (A2159, OD-P-314); in `EXPLANATION_RENDERED` only, at the items of `disclosed_refs` of each item of the top-level `claims` (A2318). `CheckEvent` takes the event type; `Check` has none and grants none of these. The reader serves `resolved_target` and `disclosed_refs` masked and the other two not at all.
- One separator set joins digits (spaces, dashes, brackets, dots, slashes, colons, underscores, format characters, combining marks; not the comma), so a split number is refused at append and masked on display by the same rule.
- `contracts/fixtures/digit_run_vectors.json` ties the Go guard to the model service redactor and the UI scan; `vectors_test.go` and `path_test.go` assert it. A test pins `Limit` to the `masking-limits.v1` pack value.

## What is not done

- `explanation/factsource` still reads the amount fact through `MaskText`; the old README marks that as open for the Architect (`status/CON-digit-tightenings.md`).
- The database does not enforce the guard (it is application-side only; `guard.go` says so).
- The old README flags the exemption narrowing as a "deviation for the Architect to confirm"; no confirmation is recorded in the files read.

## Blockers and constraints

- Protected path `/services/core/record/` (CODEOWNERS), Tier 1. The limit is a safety value: do not change it (AGENT-16).
- The Go, Python and TypeScript copies of the rule must agree through the shared vector file.

## What it needs

An Architect confirmation of the open exemption points; a decision on whether the database should enforce the guard too.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | calls `Check` on append | [../chain](../chain/README.md) |
| `record/reconstruct` | serves facts through `Mask` and `MaskText` | [../reconstruct](../reconstruct/README.md) |
| `explanation/factsource`, `explanation/answer` | use the masks | [../../explanation](../../explanation/README.md) |
| Digit-run vectors | shared fixture | [../../../../contracts/fixtures/digit_run_vectors.json](../../../../contracts/fixtures/digit_run_vectors.json) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./record/payloadguard/ ./record/reconstruct/`.

## Sources and gaps

Read: old README, `guard.go` header, `status/REC-01-append-guard.md`, tasks.csv. tasks.csv says REC-10 is Backlog but the guard is in the code and called from `chain.go`: the plan record lags the code. Not recorded: the PR that merged it.
