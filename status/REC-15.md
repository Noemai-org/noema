# REC-15 · N12 incident disclosure bundle

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · REC-15

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/record/disclosure/**` (new), `docs/runbooks` entry when the code exists.
- Tests first (seen failing before the code): a tenant-scoped, redacted export of a Record range; the failed controls are taken from the Record's events and the versions in force; another tenant's rows never appear (RLS); redaction masks to the last four digits; the export verifies offline with the REC-12 verifier.
- Faults: a range that crosses a chain break; a range with a redacted field.
- Record events asserted: `DISCLOSURE_BUNDLE_EXPORTED` (check the vocabulary; an additive event type is a CON-10 matter).
- Requirement IDs: REQ-AUD-004; SoT: INV-21, INV-12, AGENT-13.

## Blocker and input
- REC-12 (the exporter and offline verifier) is not merged and has no open PR; the bundle reuses its exporter, so this branch starts with the range selection and the redaction and merges REC-12 in when it lands.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-AUD-004; the plan row of REC-15 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).

# Session 2026-12-08 WAT · REC-15 (C2, co-author under A1021; EL owns)

## Session summary
- What changed (PR links): noema#1167. Red head `887efdb5` (tests and a stub); green head: see the PR body. Ruling A1025 applied: redaction is an allowlist (`Disclose`, `Allowlist`), the offline verifier of a disclosure (`Verify`) checks the chain over the carried hashes and reports redacted payloads as "redacted: hash carried, content not verifiable", `Cut` verifies the whole bundle before it cuts, and `SelectRange` requires exactly `to-from+1` events.
- Why: SR's three findings of 2026-12-07 (P1 identifiers through the redaction; P2 a redacted bundle cannot be verified; P2 a range can be silently short) and ruling A1025.
- Risks, and how they are contained: a new document format (`noema/record-disclosure/v1`) with no contract file (the REC-12 bundle has none either); the allowlist is the smallest default and shows only enum or typed-ID valued members; nothing composes the package yet (no endpoint, no DB export).
- Tests added (REQ, INV, US or EC IDs): `allowlist_test.go`: REQ-AUD-004, INV-21, INV-11, AGENT-13, A1025; mutants killed by hand are listed in the PR comment.
- Regression cases added: the four finding classes of SR (5 to 7 digit values, JSON numbers, split digits, names, emails, free text; a short range at the start, middle, end and tail, and a duplicate standing in for a missing event).
- Debt entries: none filed by this session. `Redact` and its three tests remain (see below).
- Conflicts raised: none.

## Points for the Architect
1. The signed attestation ("the chain verified before redaction, which core-record attests with a signature") has no contract and no signing key purpose. Not invented: `Cut` runs the REC-12 verifier before it cuts, the document carries no attestation, and `Verify` returns `Attestation: NOT_CHECKED`. Needs: a contract for the attestation, the signing identity and domain tag, and where it sits in the document.
2. The disclosure format `noema/record-disclosure/v1` is defined in the package only. A contract file (AGENT-15) is for the Architect and EL.
3. The payload allowlist is the smallest default: `DECISION_MADE` and `VERDICT`, four and two members. The payloads of Record events are not fixed by a contract (PERD 32.2), so the members are those `trust/recorder` writes and `record/reconstruct` reads. Which other event types and members may leave (for example `GRANT_VOIDED.reason`, `REVALIDATION_FAILED`, `SECURITY_EVENT.kind`) is a decision. A listed value is shown as stored, so each member must be an enum or typed-ID value by definition.
4. The event columns that leave are `seq`, `event_id`, `prev_hash`, `hash`, `event_type`, `written_by`, `payload_hash`. The body, `actor`, `object_ref`, `correlation_id`, `schema_version` and the signature are removed (the body and signature carry the principal and the references). With no body, the hash of an event cannot be recomputed offline: only the links and the head are checked. Confirm, or name more columns.
5. A range that starts after sequence 1 verifies over its links only and is not tied to genesis (`FromGenesis` false).
6. `Redact` and its three tests were removed on A1040 (see the session of 2026-12-09 below).

## Pre-work for the next agent
- Exact next step: the DB export of a tenant range with the REC-12 exporter, composing `Cut`; the attestation once its contract exists; the `DISCLOSURE_BUNDLE_EXPORTED` event (check the vocabulary, a CON-10 matter).
- Open questions (owner): the six points above (Architect).
- Files to read first: `services/core/record/disclosure/README.md`, `allowlist.go`, `verify.go`, `docs/decisions/DEC-2026-12-08-architect-rulings-a1021-a1033.md` (docs repository), A1025.
- Do not touch: `record/bundle` (REC-12, merged), `testdata/rapid`.

# Session 2026-12-09 WAT · REC-15 (C2 as co-author under A1021; EL owns): A1040, the old Redact is removed

## Session summary
- What changed (PR noema#1167): `disclosure.Redact`, its helpers (`mask`, the two regexps) and its three tests (`TestRedactionShowsOnlyTheLastFourOfALongNumberAndNothingElseChanges`, `TestRedactionLeavesAMissingPayloadAndRefusesOneThatIsNotJSON`, `TestRedactionDoesNotEditTheBundleItWasGiven`) are deleted; the package comment and the README say so. Nothing called `Redact` (`grep` over `services/core`).
- Why: A1040: "Remove the deprecated `Redact` and its three tests. Pattern redaction is retired, so deleting tests of deleted code is allowed." A1025: redaction is an allowlist, never a pattern.
- Risks, and how they are contained: the allowlist tests of `Disclose` and the verifier are untouched and pass (`go test ./record/disclosure`); the removed tests asserted only the removed behaviour. `go build ./...` and `go vet` pass. The attestation stays `NOT_CHECKED` until its contract exists, after G1 (A1040).
- Tests added: none (removal). Regression cases: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the DB export that composes `Cut` with the REC-12 exporter and the `DISCLOSURE_BUNDLE_EXPORTED` event (next slices, not this ruling).
- Do not touch: the allowlist's members (a decision for the Architect).
