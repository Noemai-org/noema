# Session 2026-11-18 · CON-08 · message-request.v1 (order of 18 Nov "A336: message-request.v1", relayed, not committed; noema#656, ruling A275)

## Session summary
- What changed (local branch `prep/message-request-v1`, not pushed, no PR): new `contracts/schemas/message-request.v1.json`, its valid and invalid fixtures, the INVENTORY row, the migration note in `contracts/README.md`, a root in the `customer` list of `tools/codegen/ts.json`, the regenerated Go, Pydantic and TypeScript models and registries and `shape_refusals.json` (all by `generate.py --write` and `shape_refusals.py --write`), `tools/contracts/test_message_request.py`, `services/core/edge/session/messagerequest_test.go`, and the expected customer parser lists in `tools/codegen/test_codegen.py` and `ui/test/contracts.test.mjs`.
- Why: PERD 39.2 lists the two message bodies but no contract held them; the Frontend Engineer's noema#656 asks for one schema-defined representation of "None of these", and ruling A275 says it is the core-minted `none_option_id` carried as `option_id`. No route and no input gateway change (EL's lane).
- Risks, and how they are contained: PERD 39.2 does not say how `text`, `option_id` and `clarification_id` combine. The schema takes the safer (stricter) reading, flagged in its description, `contracts/README.md` and here for the Architect: a loosening is additive, a tightening is breaking. `none_option_id` is not yet a member of the clarification object, so nothing can issue the value yet.
- Tests added (REQ-API-001, REQ-INP-001, REQ-INP-003, REQ-AMB-005, REQ-UI-002, INV-12): `test_message_request.py`; the body-guard test; the fixtures through `validate.py`, the Go round trip, the Pydantic tests and the UI parser tests. Red first at `91df4891`.
- Regression cases added: none (new contract).
- Debt entries: none filed. Known gap noted in `contracts/README.md` (Pydantic reads an optional `null` as absent).
- Conflicts raised: none. Open question for the Architect: the three unstated combination clauses.

## Pre-work for the next agent
- Exact next step: EL wires the two routes (the first message requires `text`); C1 adds `none_option_id` to the clarification object and to `overlay-card.v1` after noema#615 (A275).
- Open questions (Architect): text or option, not both; free text may answer; one schema for two routes or two.
- Files to read first: `contracts/schemas/message-request.v1.json`, `tools/contracts/test_message_request.py`.
- Do not touch: `tools/contracts/digit_run.py`, `clarification.v1.json` and `overlay-card.v1.json` (other agents).

# Session 2026-12-23 · CON-08 · G2

## Session summary
- What changed (local branch `fix/CON-08-one-intent-parser`, no pull request yet): `services/core/record/payloadguard/guard.go` no longer keeps its own pattern for the intent reference; `isIntentRef` asks `contracts.ParseIntentRef` and keeps the rule that the ID body holds a letter. Tests: `internal/contracts/intentref_test.go`, `record/payloadguard/guard_test.go`. The module README.
- Why: the done-when says "the Record's check use it and no second parser exists" (A337). The guard's own pattern took any digits after the at sign, so `int_<id>@007`, `@0` and a ten-digit version were exempt from the digit rule although the parser refuses them. The scan for a second parser missed that pattern because its ID class stands in a group.
- Risks, and how they are contained: the append guard is tighter, and a refused append stops the act it records (fail closed). A reference is written with `%d` of an integer version from 1 up, which the parser accepts up to 999999999. No tracked file holds a refused reference outside tests that expect the refusal (search below), and every core test package that appends to or scans a Record still passes. The Record of a deployed stack was not read.
- Tests added (REQ-API-001, REQ-AUD-003, REQ-SEC-003; A337): five refused versions in `TestTheRecordsTypedIDCheckExemptsEveryReferenceTheParserAcceptsAndNothingItRefuses`; grouped classes in `TestNoSecondParserOfTheIntentReferenceExists`, which first checks that the scan sees four ways to write the parser; "a malformed versioned citation" in `TestScanEventFindsADigitRunAndADerivedObjectRef`.
- Regression cases added: the same.
- Debt entries: none.
- Conflicts raised: none.

## Audit

| done_when item | what main satisfied | what this adds | what is missing |
|---|---|---|---|
| A valid reference parses; `@007`, a missing version, an empty ID and a malformed ID are refused | `internal/contracts/intentref_test.go:20,78` | nothing | nothing |
| The Trust adapter uses it | `orchestrator/portadapters/trust/port.go:107`, `trust/intake/intake.go:96` | nothing | nothing |
| The gate's supersedes link refuses `@007` | `understanding/gate.go:260`, `understanding/gate_test.go:214` | nothing | nothing |
| The Record's check uses it | no: `record/payloadguard/guard.go:183` had its own wider pattern | `isIntentRef` calls the parser | nothing |
| No second parser exists | the scan passed only because it missed that pattern | the scan sees grouped classes; the pattern is gone | nothing in `services/core`; the published contract pattern (`common.v*.json#IntentRef`) stays looser, as `TestTheParserIsAStrictSubsetOfTheContractsIntentRef` records |

Overlap: noema#1625 (SEC-20) changes the `/key_id` line of `exempt` and adds a test to the same two guard files, on other lines. No other open pull request touches these files.

## Adversarial QA
- Red, seen locally: `intentref_test.go:138: the guard exempts "int_12345678a9@007", which the parser refuses`; `intentref_test.go:182: a second parser of the intent reference in [../../record/payloadguard/guard.go]`; `guard_test.go:222: a malformed versioned citation: 0 findings [], want 2`.
- Hand mutants, each run and restored, all killed: the old pattern put back; the letter rule dropped; the reference not exempt at all; the `int_` prefix counted as the letter; the old scan pattern.
- Stored and golden payloads: `git grep -E 'int_[0-9A-Za-z]{2,32}@(0[0-9]*|[0-9]{10,})'` over the whole repository finds only tests that expect a refusal (the parser, the Trust intake, the Understanding gate, the intent store, the model gate). No fixture, golden or recording has one.
- Empty and huge: the parser's own refused list (empty, 33-character ID, a 20-digit version). Wrong tenant, wrong identity, concurrent, replayed, crash at each step: not applicable, a pure function with no state, tenant or identity.
- Try to break: a card number as the version (`int_12345678a9@4111111111111111`) was exempt before and is refused now (more than nine digits). What stays possible, as before: up to nine digits as a version, and digits inside an ID that holds a letter (the Architect's open point in `guard.go`).

## Pre-work for the next agent
- Exact next step: review; then the task's status is the Steward's.
- Open questions (owner): none.
- Files to read first: `internal/contracts/intentref.go`, `record/payloadguard/guard.go` (`isIntentRef`).
- Do not touch: the guard's limit of four (AGENT-16).
