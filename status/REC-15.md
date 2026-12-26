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

# Session 2026-12-09 14:30 WAT · REC-15 (C2 pushed this slice; EL owns): the DB export

## Session summary
- What changed (PR noema#1167): new package `services/core/record/disclosure/dbexport` with `Range(ctx, db, Session{TenantID}, from, to) (disclosure.Document, []byte, error)`: the incident disclosure document produced from the Record in the database. One read-only REPEATABLE READ transaction; `chain.ReadChain` over `record_read_chain_t()` (no argument: the tenant is the `record_read` login's, ruling A20, INV-12); the first event's tenant must equal the session's (`ErrTenantMismatch`); the whole chain is verified from genesis with `chain.VerifyRows` before any cut (`ErrIntegrity`, A1025, INV-11); then `disclosure.SelectRange` (exact range, A1025), `disclosure.Disclose` (the allowlist) and `disclosure.Verify` over the bytes. It writes nothing. The `disclosure` package stays offline: a test fails if a non-test file in it imports a database, network or file API. README of both packages updated.
- Why: the "next slice" of the PR body (A1047 confirmed the allowlist and `NOT_CHECKED`; A1046 lifts the hold on work until G1).
- Risks, and how they are contained: a library function, no route, no event, no migration, no new dependency (pgx is already in the module); a chain that does not verify anywhere, another tenant's handle, a short or outside range and a failed read each return an error and no document. The mutants of the tenant check, the whole-chain verification, the range, the isolation level and the allowlist are killed by the in-memory tests (run by hand).
- Tests added: `dbexport/export_test.go` (no database; REQ-AUD-004, INV-21, INV-11, INV-12, AGENT-13, A20, A1025; 15 tests) and `dbexport/db_test.go` (PostgreSQL, CI only: tenant isolation by the login and row security, tamper cases, read-only, non-`record_read` logins refused).
- Regression cases added: tampering outside the range still refuses the cut; a pool wired to another tenant is a mismatch, not an integrity break.
- Debt entries: none. Conflicts raised: none.
- Red then green: the red commit holds the stub and the tests; the local failure is in the PR body.

## Decisions still missing (not guessed; nothing was built for them)
1. `DISCLOSURE_BUNDLE_EXPORTED`: no such type in `record-event.v1` to `v4`; a new type is an additive contract change (AGENT-15, both Founders). The export appends no event, so an export of a range leaves no trace in the Record. Needs: the event type and its payload (who requested, tenant, from, to, document hash).
2. Who may request an export, and through what (OD-P-159: "Founder-authorised operator action", provisional and NON-CANONICAL). No route and no authorizer were added.
3. "The controls that failed" and "the versions in force": the Record's payloads are not fixed by a contract, so only what the allowlist lists leaves (`DECISION_MADE`: `decision_outcome`, `reason_codes`, `policy_version`; `VERDICT`). Deriving a failed-control list, and the tripwire firings OD-P-159 names, is not decided.
4. Signatures: `record_read_chain_t` returns none, so this path checks the chain, not the event signatures. Checking them needs either a read function that returns them for `record_read` (a migration) or the REC-12 export under `record_verify`, which reads every tenant and is not tenant-bound by its login (A20). Needs the Architect's choice.
5. The PERD v1.23 text of REQ-AUD-004 is "Correlation chain everywhere"; the task row and the PR cite it for the disclosure bundle. The content of the disclosure is governed by A1025 and OD-P-159, not by that REQ block. Needs: the REQ for REC-15.

## Pre-work for the next agent
- Exact next step: the Architect's answers to 1 to 5; then the event, the authorised caller and the signature check.
- Files to read first: `services/core/record/disclosure/dbexport/export.go`, `services/core/record/disclosure/README.md`, A1025, A1047, OD-P-159.
- Do not touch: `record/bundle`, `record/chain`, `testdata/rapid`, the allowlist's members.

# Session 2026-12-18 19:20 WAT · REC-15 (C2 as co-author under A1021, A1477: audit; EL owns; no residual is buildable)

## Audit (A1477 §1) against `done_when`, main `ae9161e2a`

`done_when`: "A tenant-scoped, redacted export of a Record range, with the failed controls taken from the Record's events and the versions in force". Owner of record: EL (tasks.csv). Needs REC-12 (merged, noema#1178).

| `done_when` item | What main already satisfies (noema#1167, merge `9d165e4c2`) | What is missing |
|---|---|---|
| A range of the Record | `record/disclosure/disclosure.go:24` `SelectRange` (a range that is short at the start, middle, end or tail, or holds a duplicate, is refused); `dbexport/export.go:56` `Range(ctx, db, Session{TenantID}, from, to)` | nothing |
| Tenant-scoped | `Range` reads through `record_read_chain_t()` under the `record_read` login (no tenant argument, A20, INV-12); a pool wired to another tenant is a mismatch, not an integrity break; `dbexport/export_test.go` (15, no database) and `db_test.go` (6, PostgreSQL, CI: tenant isolation by the login and row security, tamper cases, read-only, non-`record_read` logins refused) | nothing |
| Redacted | `allowlist.go:57,68` `Allowlist()` and `Disclose` (A1025: an allowlist, never a pattern; `DECISION_MADE`: `decision_outcome`, `reason_codes`, `policy_version`; `VERDICT`: two members); the body, actor, object reference, correlation ID, schema version and signature are removed; `verify.go:55` `Verify` of a disclosure and `:138` `Cut` (verifies the whole bundle first); `allowlist_test.go` (20 tests), `disclosure_test.go` (3) | nothing |
| "The failed controls taken from the Record's events" | `reason_codes` of `DECISION_MADE` leave through the allowlist | **the derivation of a failed-control list** (no event type, member or rule says which events are a failed control) and the tripwire firings OD-P-159 names: undecided (the Record's payloads are not fixed by a contract, PERD 32.2) |
| "The versions in force" | `policy_version` of `DECISION_MADE` leaves through the allowlist | pack, provider, model and prompt versions: not in any allowlisted member; which leave is a decision (point 3 of the 2026-12-08 session) |

Overlap with #1516: none of `record/disclosure/**`, `record/bundle/**` or `status/REC-15.md` is in the integ/gw1 diff. This PR is documents only. #1540 (REC-12's anchor check) is independent: `Cut` still calls `bundle.Verify`, so a disclosure is `NOT_CHECKED` for anchors until a decision says an anchor set travels with it; nothing here wires it.

## Why no residual is built (AGENTS section 14; A1477 section 8)
The five decisions the 2026-12-09 session listed are still open on docs `main` (read 18 Dec):
1. `DISCLOSURE_BUNDLE_EXPORTED`: OD-P-180 is OPEN and A1161 dropped the event: "no source text exists; the entry stays open with its default (no event, no export path)".
2. Who may request an export and through what: OD-P-159 (provisional): "a Founder-authorised operator action"; the Founders' F5 (REC-15's route) is recorded as not received through `DEC-2026-12-12-rulings-a1224-a1225`.
3. The failed-control derivation and the versions in force: no ruling.
4. The signature check on this path: no ruling (`record_read_chain_t` returns no signature; the choice is a migration or the REC-12 export under `record_verify`).
5. The REQ for REC-15 (the task row cites REQ-AUD-004, whose PERD text is "Correlation chain everywhere"): no ruling.
Building any of them means inventing a member name, an event type or an authorizer; no ID covers them (AGENT-02), and a route that releases a range of a tenant's Record is a Founder decision.

## Session summary
- What changed (PR links): this audit section only. Why: A1477 section 1. Risks: none (documents only). Tests added: none. Debt entries: none. Conflicts raised: none (a missing decision, not a conflict).

## Adversarial QA (A1477 section 4)
- (a) No code in this PR. The disclosure package's own hand mutants were killed in noema#1167 (PR comment); not re-run here. (b), (c) not applicable. (d) `git diff --stat`: `status/REC-15.md` only. (e) gitleaks, (g) trace check: in the PR. (f) CI: in the PR.

## Not done
- Everything in the table's "missing" column; the route, the event, the authorizer, the signature check.

## Pre-work for the next agent
- Exact next step: the Founder's answer F5 (the route) and the Architect's answers to points 3 to 5; then EL (owner) builds the authorised route and the failed-control derivation on `dbexport`.
- Do not touch: the allowlist's members (a decision), `record/bundle`, `record/chain`.

# Session 2026-12-22 WAT · REC-15 (EL, worker wrec15): ruling A1753, continue on the default

## Ruling applied
A1753 (`DEC-2026-12-22-rulings-a1751-a1759`, Interim): no new Record event and no export route (OD-P-180's default, A1161); the allowlist stays `DECISION_MADE` and `VERDICT`; the path checks the chain only, not signatures, and the document says so. A Founder-named route or a trace requirement would change it.

## Audit against `done_when` on the default (main `12d73a1a3` merged in, no rebase)

`done_when`: "A tenant-scoped, redacted export of a Record range, with the failed controls taken from the Record's events and the versions in force".

| `done_when` item | What main + this PR satisfy | Missing on the default |
|---|---|---|
| A range of the Record | `record/disclosure/disclosure.go:24` `SelectRange`; `record/disclosure/dbexport/export.go:56` `Range`; tests `TestARangeWithAnEventMissingAnywhereIsRefusedAsShort`, `TestAFullRangeHasExactlyItsEventsFirstFromLastTo`, `TestARangeThatIsEmptyInvertedOrOutsideTheRecordIsRefused`, `TestTheWholeRecordAndASingleEventAreRanges` | nothing |
| Tenant-scoped | `dbexport/export.go:56-74` (`record_read_chain_t()` under the `record_read` login, A20; `ErrTenantMismatch`); tests `TestAnotherTenantsRecordIsRefusedAsAMismatchAndNothingLeaves`, `TestAnotherTenantsRowsNeverAppear` (PostgreSQL), `TestOnlyARecordReadLoginMayExport` (PostgreSQL) | nothing |
| Redacted | `allowlist.go:51` `payloadMembers` (`DECISION_MADE`, `VERDICT`, unchanged per A1753), `allowlist.go:68` `Disclose`; `verify.go:55` `Verify`; tests `TestTheAllowlistIsDataAndIsTheSmallestDefault`, `TestAMemberNotOnTheAllowlistIsRemovedEntirelyWhateverItHolds`, `TestNothingButTheAllowlistLeaves` | nothing |
| The failed controls taken from the Record's events | On the default the failed controls are what the allowlist carries: `decision_outcome` and `reason_codes` of `DECISION_MADE`, `verdict` of `VERDICT` (`allowlist.go:51`); stated in `record/disclosure/README.md`, section "The default it is built on" | nothing on the default; a derived control list or tripwire firings would need a decision (not built) |
| The versions in force | `policy_version` of `DECISION_MADE` (`allowlist.go:51`); stated in the same README section | nothing on the default; pack, provider, model and prompt versions would need an allowlist widening (a decision, not built) |
| Chain only, not signatures, and the document says so (A1753) | `dbexport/export.go:54-55` (Go doc), `record/disclosure/README.md` ("This path checks the chain only, not the event signatures"), `dbexport/README.md` "Not done"; `Verify` reports `Attestation: NOT_CHECKED` (`verify.go:23`; tests `TestTheResultSaysTheAttestationWasNotChecked`, `TestTheExportIsTheExactRangeOfTheSessionTenantsRecordAndVerifiesOffline`) | nothing on the reading "the document" = the package documentation (see below) |
| No event, no route (A1753) | `dbexport` writes nothing and is no route (`dbexport/export.go:1-9`; tests `TestTheDatabaseExportIsReadOnly` (PostgreSQL), `TestImportsStayWhereTheyBelong`) | nothing |

## Reading taken, and the one alternative
"The document says so" is read as the package documentation (both READMEs and the Go doc of `Range`). The other reading, that the disclosure document itself (`noema/record-disclosure/v1`) carries a statement of the checks made, would add a member to a format that no `/contracts` file defines (AGENTS §7 APIs; point 2 of the 2026-12-08 session) and was not built. If the Architect meant the output document, that is a format and contract decision.

## Session summary
- What changed (PR noema#1551): merge of `main` (no rebase); `services/core/record/disclosure/README.md` (a section "The default it is built on (ruling A1753)" and the signature line tied to A1753); `services/core/record/disclosure/dbexport/README.md` ("Not done" restated on A1753); this section. No code, so no red commit.
- Why: A1753. Under its default every `done_when` item is satisfied by code already on main (noema#1167); what remains is outside the default (an event, a route, a derived control list, more versions, signatures).
- Risks, and how they are contained: documents only; no event type, route, contract or migration added; the allowlist is unchanged.
- Tests added: none (no behaviour change). Regression cases: none. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- (a) Hand mutants: no behaviour change in this push; the package's mutants were killed in noema#1167. (b), (c) not applicable (no code).
- Local runs at the merged head: `go test -count=1 ./record/disclosure/...` passes, including the five PostgreSQL tests of `dbexport/db_test.go` against a local PostgreSQL.
- (d) `git diff --stat origin/main...HEAD`: `status/REC-15.md`, `services/core/record/disclosure/README.md`, `services/core/record/disclosure/dbexport/README.md` only. (e) gitleaks over `origin/main..HEAD`: see the PR. (f) CI at the head: see the PR.

## Pre-work for the next agent
- Exact next step: EL marks the PR Ready once CI is green (Tier 1 by path, `record/`; SR reads it once); the title can drop "audit".
- Open questions (owner): an export route (Founders, F5/OD-P-159); the `DISCLOSURE_BUNDLE_EXPORTED` event (OD-P-180); a failed-control derivation beyond the allowlist, more versions in force, signatures on this path (Architect); whether "the document says so" means the output format (Architect).
- Do not touch: the allowlist's members, `record/bundle`, `record/chain`, `testdata/rapid`.

# Session 2026-12-24 WAT · REC-15 (evidence stream): the output says that signatures are unchecked

- The review of noema#1551 asks that the disclosure output itself say its signatures are unchecked, or say why not. It does now: `Document.Signatures`, always `NOT_CHECKED` (`allowlist.go`), required by `Verify` (`verify.go`), written by both `Cut` and `dbexport.Range`. This takes the other reading of A1753 ("the document says so") named in the section above.
- `noema/record-disclosure/v1` gains the member without a new version: no contract file defines the format, nothing serves it (no route, no command) and no document has left. If the Architect gives the format a contract, the member goes into it.
- Tests: `TestTheDocumentSaysItsSignaturesAreNotCheckedAndNoOtherWordIsAccepted`; `TestAnEventCarriesOnlyTheNamedFields` and `TestTheExportIsTheExactRangeOfTheSessionTenantsRecordAndVerifiesOffline` name the member. Red `9b480bb32`: `allowlist_test.go:441: the document says "" of its signatures; want NOT_CHECKED`.
- Mutants: the member not set; the verifier not refusing another word. Both are caught by the first test.
- `done_when` is unchanged from the table above: met on A1753's default. Open: the export's caller (Founders), a failed-control list beyond the allowlist and more versions in force (Architect).
- Overlaps: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of the code change. Do not touch: the allowlist's members, `record/bundle`, `record/chain`.
