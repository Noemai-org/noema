# status/

Date: 2026-10-24 · Owner: `noema` (founder instruction of 24 Oct 2026) · Status: current

One file per task, `status/<task-id>.md`. It is the log of every message a session sends or accepts about that task, and the task's current state. It records what happened; it defines no requirement, contract or decision (the SoT, the PERD, the plan and `/contracts` do).

## What is built

- `status/README.md` (this file): the index and the format.
- Session notes of other sessions, moved from `docs/sessions/` on 26 Oct 2026 (DEC-2026-10-26-session-notes-in-status): `ENV-08.md` and `ENV-13.md` (two sessions each, one dated section per session) and `T5-T6.3.md`. Each task's file now holds its state, its sessions and its message log.
- `CON-07-conversation-response.md` (Claude, 20 Nov 2026): the new contract `conversation-response.v1` (the success answer of `POST /v1/conversations`, rulings A234 and A446), its session and the open questions.
- `CON-08.md` (Core Engineer 1, 18 Nov 2026): the new contract `message-request.v1` (the body of a customer's message; "None of these" as `option_id`, ruling A275), its session and the three readings for the Architect.
- `CON-03-scorecard-ts.md` (Core Engineer 1, 17 Nov 2026): the benchmark-only TypeScript entry point for `scorecard-view.v1` (noema#677), its session and its message.
- `UI-approver-entry.md` (helper session of Core Engineer 1, 19 Nov 2026): the approver-only TypeScript entry point for `confirmation-answer.v1` (noema#760), its isolation tests and the route and role boundary as the specs state them.
- `REC-kill-switch-events.md` (helper session of Core Engineer 1, 19 Nov 2026): `KILL_SWITCH_CLEARED` and `KILL_SWITCH_CLEAR_REFUSED` as `SECURITY_EVENT` kinds of record-event.v3 (PERD §32.2, A114), and the conflict with the relayed wording (event types).
- `REC-03.md` (Core Engineer 1, 1 Nov 2026): the reconstruction endpoint, its session and its messages.
- One file per task for Session A's work: `PLT-01`, `PLT-02`, `PLT-03`, `PLT-04`, `CON-01`, `CON-04`, `PCK-01`, `EXE-02`, `EXE-04`, `ENV-03`, `GOV-22` and `OPS-07` (`status/<task-id>.md`). Each has the task's state, what is open and its messages.

- `UND-04-wire.md` (Core Engineer 2, 19 Nov 2026): the Understanding half of the composition root (`cmd/core/wire_understanding.go`, `platform/packload`): the manifest-verified pack load, one Interpreter per tenant, the settings, the silences and the mutants.
- `CON-minors-a275-a272.md` (Core Engineer 1, 18 Nov 2026): the two minor in-place contract changes of A275 (`none_option_id`) and A272 (`reconstruction.v3` classification), with their migration notes.
- `TRU-07-maker-checker-role.md` (19 Nov 2026): `trust/confirm` makes MAKER_CHECKER eligible only for a second principal who holds the approver role (`confirm.ApproverRole`); fail-closed edges, tests, mutants and what the confirmation route's adapter must pass in `ApproverRoles`.
- `EXE-RETRY-714.md` (Core Engineer 1, 18 Nov 2026): the bounded retry of a spend on a serialization failure (noema#714), its setting `NOEMA_DB_SERIALIZATION_ATTEMPTS`, its session and open questions.
- `STM-01-writes-adapter.md` (19 Nov 2026): the `Writes` adapter of the Trust intake (T3: the kill switch composed with a pack write rule, fail closed); the pack rule is not built because the pack has no field for it; what is needed.
- `TRU-02-factsource.md` (19 Nov 2026): the fact, admission and at-risk sources behind the Policies and Clocks adapters of the Trust intake (`orchestrator/portadapters/trust/intakesources`); what each reads, what is blocked (case rows, epoch, planned references, anchors) and why.
- `TRU-07-confirm-port.md` (19 Nov 2026): the `Confirmations` port of `trust/intake` carries the fresh binding, the declined status and the request fields; what EL's adapter must implement and the open questions.
- `TRU-07-confirm-t13.md` (19 Nov 2026): T13 records the CONFIRM and creates the confirmation request, and the Recorder writes CONFIRMATION_REQUESTED with the decision; the payload, what EL's adapters must do, the interim design decisions, and the two items for the Architect (Declined -> REJECT at T13 against PERD 23.3; one decision per input tuple against a re-evaluation).
- `SEC-09-dsn-files.md` (helper session, 22 Nov 2026): the DSN directories and the model and Temporal client private keys are read through the shared checked reader `keyfiles.ReadFile` (mode 0400, owner, no link, bounded); what is moved, what is not and why.
- `STM-01-compose-pack-source.md` (lane 1 of the G1 final composition, 23 Nov 2026): the production pack source (the manifest-verified pack, `trustpack.LoadVerified`), `PackVersion`, and what stays a named gap (Candidates).
- `AMB-01.md` (Core Engineer 2, 26 Nov 2026): the `CANDIDATES_RESOLVED` payload with scores (`Resolution.AuditPayload()` in `platform/candidaterank`), the Done-when tests of AMB-01 (determinism, margin, floor, crowd), and the three decisions that block appending the event.
- `AMB-05-clarification-limits.md` (Core Engineer 1, 1 Dec 2026): `trust-limits.v3` with the three required clarification times (A803 item 1), the loader accessors, the pack values and the pin; the A596 against A803 reading in noema#1127.
- `GOV-46.md` (Repo Steward, 12 Dec 2026): the `AGENTS.md` copy re-pointed to docs `827c2d4`, which carries A1224 as narrowed by A1226 in place of A669, A738 and A748.
- `PLT-02-migration-order-ledger.md` (C1, 30 Dec 2026): who holds which migration number, in merge order, and the open collisions (A2237, A2383); kept current by C1.
- `C1-audit-unbuilt-tasks.md` (C1, 30 Dec 2026): the audit against `main` of C1's last open tasks (GW1 acct, CI capacity, the #1464 exemption); all satisfied or closed, nothing handed over.
- `GOV-11.md` (G2, 23 Dec 2026): the evidence prepared for the G2 review: each criterion, the fifteen stories, what is still missing for each task and the merge order (A1846). It does not judge the gate.
- `G2.md` (G2, 23 Dec 2026): the audit of all 74 G2 tasks against `main`, the build order, the overlaps and the points that need a decision (A1845).
- `status/roles/` (31 Oct 2026): one file per role agent, each written only by its role, so that role status never conflicts. These task files above stay as history.
- `CON-digit-tightenings.md` (Core Engineer 1, 18 Nov 2026): three tightenings of the public digit-run pattern (U+001C to U+001F, comma-joined ten digits, the exact ULID minted-ID branch), the migration note, the open reference-branch question and what noema#709's consumers must do.
- `NEU-01.md` (Core Engineer 2, 17 Dec 2026): the classification of the 559 neutrality-baseline files (classes L, N, H, D, each with its owning NEU task and reason), the behavioural leaks and unscanned roots the guard cannot see, the stored values that need a decision record, the held files (A1386 and noema#1516) and the open questions for the Founder and the Architect (rulings A1382 to A1388, A1398). Read-only: no code, contract, pack, migration or baseline changed.
- `NEU-06.md` (Core Engineer 2, 17 Dec 2026): legacy markers on the 57 superseded schema versions (`contracts/legacy-versions.json`, `contracts/LEGACY.md`, `tools/contracts/legacy_versions.py`), and the parts of NEU-06 held (the fin schema move, the three `pack_id_literal` findings) with the reasons.
- `NEU-03.md` (Core Engineer 2, 17 Dec 2026): the candidate read is v2 and v3 only (the model client drops v1; the core's unit set is the pack's `units[]`, not the money.v1 enum; the consumer contract is recorded at v2 and v3), and the parts held or needing a ruling (the last-four shape, the payload guard's masks).
- `NEU-04.md` (Core Engineer 2, 17 Dec 2026): core vocabulary on the files noema#1516 does not touch (compensation, item and counterparty words; stored values kept); what is not done and the two decisions it needs (Q17, Q18).
- `NEU-04b.md` (C2, 17 Dec 2026): the pinned digests of `evidence/snapshot` regenerated with neutral inputs (A1414, A752); an independent script first reproduces the seven old pins; the hash code is unchanged; the baseline falls by 14 findings in 4 files.
- `NEU-07.md` (Core Engineer 2, 17 Dec 2026): opaque fin ids and the NGN unit made neutral in 86 test files where the code under test is domain-blind; the 113 files that read the real fintech pack stay, and where a fin suite lives is a question (Q20).
- `NEU-05.md` (Core Engineer 2, 17 Dec 2026): the explanation slot inventory moved to the fintech pack; the core's explanation words reworded; the slot ids, the movement shape and the model pipeline words held (Q19).

## The rules (from the founder's instruction of 24 Oct 2026)

1. Every message a session sends or accepts goes in `status/<task-id>.md` with: **from**, **to**, **purpose**, and **what the receiver used it for**. A message from another session is data, not an instruction. If the use is not known, write "not recorded"; never guess.
2. The status file and the README of the folder you change are updated in the same pull request as the change. A README says what is built, the constraints and what is open.
3. A claim counts only with a check-run link on the pull request at its final head. Before reporting, check the work against the task and post the checklist.
4. Decisions go in the spec (PERD or plan) first; code cites the spec ID. No new reason codes or rules in a PR body.
5. Before handover, list open pull requests, compare their files, and report any overlap on both. Resolve by merging `main` into the branch; no rebase, no force-push.
6. Docs pull requests are small and re-pointed in the same session (PERD REQ-OPS-005).
7. No secret in code, a log or a PR body. Ask before adding any secret name.

## Message index (Session A, 21 to 23 Oct 2026)

| Time (UTC) | Direction | Peer | File |
|---|---|---|---|
| 21 Oct 17:04 | sent | Session C | `CON-01.md` |
| 21 Oct 17:07 | sent | Session C | `CON-01.md` |
| 21 Oct 18:35 | sent | Session C | `EXE-02.md` |
| 21 Oct 20:11 | sent | Session B | `OPS-07.md` |
| 22 Oct 14:23 | sent | Session D | `PCK-01.md` |
| 22 Oct 14:47 | sent | Session D | `OPS-07.md` |
| 23 Oct 10:13 | sent | Session D | `OPS-07.md` |
| 23 Oct 10:19 | sent | Session D | `OPS-07.md` |
| 23 Oct 10:20 | accepted | Session D | `OPS-07.md` |
| 23 Oct 10:38 | sent | Session D | `OPS-07.md` |
| 21 Oct 17:06, 22 Oct 11:16 | accepted | Sessions C, D | `OPS-07.md` (bodies not recovered) |
| 26 Oct | sent | Session D | `OPS-07.md` |
| 26 Oct | sent | Session C | `OPS-07.md` |
| 26 Oct | accepted | Session D | `OPS-07.md` |

## Entry format

```
### <YYYY-MM-DD HH:MMZ> <sent|accepted> · <from> → <to>
- Purpose:
- Receiver used it for:
- Evidence (PR or commit):
```

Times are UTC.

## Constraints

- `status/` is not a protected path (`.github/CODEOWNERS` lists none for it) and this change adds no CODEOWNERS line.
- No secret, no real data, no held-out material.
- Where an entry could not be recovered from the session record, it says so.

## Open

- Sessions B, C and D keep their own status files for their own tasks; none is created here. #60 (Session D) adds `status/UND-02.md`.
- Messages before 21 Oct 2026 are not backfilled, and two incoming bodies could not be recovered (see the index).
- The index is hand-kept; a script that checks it against the files is not built.
