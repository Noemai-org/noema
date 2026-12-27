# services/core/explanation/recorder

Date: 2026-12-06 · Status: built and tested; the Explainer's Record writer

## What this is for

`Recorder.AppendExplanation` appends one explanation event to the Record as `core-explainer` (A787), in its own transaction, so that a failed append stores nothing and the Explainer returns no text. The reconstruction reads the events it writes.

## Tasks and requirements

- EXP-01 – Template-only explanations (slice 5, ruling A155) – In progress, blocked=true (tasks.csv)
- REC-08 – signed writers (cited) – Done
- PERD REQs: REQ-EXP-002, REQ-AUD-001, REQ-AUD-002, REQ-AUD-003. SoT: INV-11, INV-12, INV-13, EC-E16.

## What is done

- `EXPLANATION_RENDERED`: payload `claims` (`text` 1 to 300 characters, `bound_fact_status` KNOWN or explicit null, optional `fact_id`, `disclosed_refs`: the resource the answer's facts are about, for example `["syn.thing:TX4411"]`, and `[]` for an answer that states no fact), `validator_result` PASSED, `template_id`, `template_version`. An answer with advice has a second claim, the advice, with its own `template_id`, which must be a part of the answer's template (REQ-RES-003). `EXPLANATION_BLOCKED`: `rule` and sorted `rules`, never text.
- The form with no claim (OUT-04, A2157): when the Explainer sets `Event.RefusalOf`, the payload is `ExplanationNoClaimPayload` at 4.15, with `decision_id`, `claims` `[]`, the template and its version, and `answer` when there is one. An event with a fact, an advice, a disclosed resource or an id that is not a decision's is refused. Example: the pack's sentence for a request it does not cover. Every other text with no fact keeps its claim with `bound_fact_status` null.
- An answer about a resource whose reference is not of the contract's form, or holds a digit run over 4 in more than 64 characters (A2159, A2318), is refused: nothing is stored and nothing is told. It is never recorded as if it disclosed nothing (SoT 38.3).
- `written_by` and `actor` are `core-explainer`; `object_ref` is `exp_` plus the correlation suffix (deterministic, INV-21); the tenant is the login's, bound by the database.
- Refused before writing: text over 300 characters or none, an unmasked digit run over 4 in any script (A154), a rendered event without template id and version or with rules, a repeated or malformed fact id, a blocked event without an upper-case rule or carrying text, and a correlation id that is not `corr_...`.
- `recorder_callers_test.go` (in the parent folder) fails if any code other than the Explainer calls it, because `AppendExplanation` writes `PASSED` for any text within bounds.
- Tests: `build_test.go` (no database) and `recorder_test.go` (PostgreSQL with pgsodium).

## What is not done

- The real facts source and the composition adapter (EL, A155) are outside this package.
- Open per the old README: the digit check counts runs, so `1234 5678 9012 3456` passes (a ruling A154 decision, not a fix); `FactIDs` and `Rules` have no count cap; a second call for one correlation appends a second event (how `reconstruct` reads two is REC-04's); `bound_fact_status` of a template-only claim is `null`.

## Blockers and constraints

- Imports the Record chain; it is not itself a protected path. Must be reached only through the Explainer's `Recorder` interface.

## What it needs

The tenant's `core-explainer` emitter login; decisions on the open points above.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `explanation` | the Explainer that calls it | [../README.md](../README.md) |
| `record/chain` | appender | [../../record/chain](../../record/chain/README.md) |
| `record/reconstruct` | reads the events | [../../record/reconstruct](../../record/reconstruct/README.md) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./explanation/recorder/` and `go test ./explanation/ -run Callers` for the caller guard.

## Sources and gaps

Read: old README, file list, tasks.csv. The old note about the digit threshold moving to `platform/masking` after noema#468 was not re-checked.
