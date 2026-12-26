# EDG-02 · the SSE events route (A170)

Task row: proposed by the Steward in CR-2026-11-12-A170-sse-events-task-row (docs#159); owner EL. PERD REQ-API-001 (39.2).

## Session 2026-11-12 · EL

## Session summary
- What changed: `edge/events` (`Handler`, `Feed`, `Event`, `Options`). Tests first (`ce4a2222`, the red head), implementation after.
- Why: ruling A170 (the SSE events now, without waiting for the task row); PERD 39.2 and 40.
- Tests added (REQ-API-001, REQ-API-002, REQ-SEC-003, INV-12, AGENT-13): thirteen in `events_test.go` (exact frames; the feed asked with the token's principal and tenant; Last-Event-ID; the same 404 for foreign, missing and malformed; 503 before the stream and a safe error event after; masking and typed IDs; nine bad-event rules; keepalive, client leaving and the stream deadline; constructor refusals; only a customer; a writer that cannot flush). Fourteen mutants killed (cursor order, no mask, refs masked, no ref pattern, not-found as 503, no size bound, control characters, no keepalive, any Last-Event-ID, no conversation pattern, Done ignored (the test hangs, which is the failure), resume from zero, no member bound). Two first survived or did not compile and were redone compile-safe; the member bound had no test until a 17-member case was added.
- Debt: none new. The `Feed` over PostgreSQL and the mount line are next steps, not shortcuts.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after noema#486 merges, add the route to `apiRoutes` with role customer and a `Components.Events` feed; build the Feed from the per-tenant reader (OD-P-82) over the `investigation` table (noema#490) and the committed Record events; pass the platform redactor (noema#457) as `Mask`.
- Do not touch: `edge/session`.

## Session 2026-11-12 16:40 WAT · EDG-02 (fix round)

## Session summary
- What changed: Security Reviewer P1 on `d507cc13`: the ref pattern `[a-z]{2,6}_[0-9A-Za-z_]{2,64}` let `acct_0123456789` through as an unmasked "typed ID". Now each ref key has its contract prefix (`refPrefix`, from `common.v1`) and the value must be exactly `<prefix>_<[0-9A-Za-z]{2,32}>`; an unknown key is a bad event.
- Tests added (AGENT-13, REQ-SEC-003): four bad-event cases (wrong prefix for the key, a key naming no contract ID, a separator in the body, over 32 characters), red before the fix. Three more mutants killed (no body check, loose body pattern, unknown key accepted).
- Risks: a legitimate new ref key needs a line in `refPrefix` (fails closed until added).

## Pre-work for the next agent
- Exact next step: mount the route after noema#486 merges (see the README).
- Do not touch: `refPrefix` without checking `common.v1`.

## Session 2026-11-12 17:30 WAT · EDG-02 (fix round 2)

## Session summary
- What changed: Security Reviewer NOT READY on `2229520f`. (1) blocking: a stream outlived its token; now `min(MaxStream, token's remaining life)` from an injected clock, and an expired token gets 401. (2) blocking: no slow-consumer or concurrency bound; now a write deadline per write, a failed write ends the stream, a global and a per-principal stream cap (retryable 503), and a batch cap. (3) major: the handler checks the customer role itself (same 404). Note 6: `X-Accel-Buffering: no`.
- Tests added (REQ-SEC-003, INV-12, REQ-API-001): token expiry mid-stream, an expired token, a failed write with its deadline, a batch over the cap, per-principal and global caps with the place freed on finish, the handler-side role check, the header. Red first (did not compile: no `Clock`, `WriteTimeout`, `MaxStreams`, `MaxStreamsPerPrincipal`, `MaxBatch`). Ten mutants killed (token life, role check, ignored write error, no deadline, no release, no batch cap, no per-principal cap, no global cap, no expiry refusal); the global-cap one first survived and got its own test.
- Not done, stated in the README: note 4 (per-kind key allow-list, belongs with REC-04 and the Feed), note 5 (only a fake Feed). A rate-limit error code (429) would need an `errors.v3` code; the cap answers the retryable 503 until then.

## Pre-work for the next agent
- Exact next step: mount the route after noema#486 merges, with a real per-tenant Feed (OD-P-82) and the platform masker (noema#457); set all new Options from configuration (no defaults).
- Do not touch: `refPrefix` without checking `common.v1`.

## Session 2026-11-12 23:00 WAT · EDG-02 (fix round 3)

## Session summary
- What changed: Security Reviewer NOT READY on `e87e38c2`, blocking (d): `Numbers` was never masked and its keys only had to match `keyRe`, so `{"account_number": 123456789012345678}` was written whole; `Fields` keys were unconstrained. Now a configured `Vocabulary` per event kind lists the allowed `Fields` keys and the allowed `Numbers` keys with a maximum each (0 to max, at most `MaxNumberDigits` digits); anything else is a bad event. Note 2: a writer that cannot take a write deadline gets 500 and no stream. Notes 3 and 4 and the empty-tenant check are stated in the README.
- Tests added (REQ-SEC-003, AGENT-13): a number under an unlisted key (an account number), over its maximum, negative, under a kind that lists none; a field under an unlisted key or a kind with none; `New` refusing seven bad vocabularies; a writer with no write deadline; each kind its own vocabulary. Red first (did not compile). Mutants killed: no maximum, negative allowed, no number check, no field allow-list, no deadline probe, no digit bound (two forms), wrong kind's vocabulary (two of these first survived and got tests).
- Risks: the vocabulary has no default, so the mounting task must set it (and `MaxNumberDigits` from the shared masking limit once noema#468 lands).

## Pre-work for the next agent
- Exact next step: mount the route after noema#486 merges, with the real Feed, the platform masker, a vocabulary per kind and all options from configuration.
- Do not touch: `refPrefix` without checking `common.v1`.

# Session 2026-12-23 · EDG-02 · G2

The `clarification` event only. Stacked on AMB-03 (noema#1670), whose parent AMB-02 (noema#1666) stores each question. The `answer` event is not part of this session.

## Audit

| Done-when item | What `main` and the parents had | What this adds | What is missing |
|---|---|---|---|
| The route serves progress | the feed over the Record, `cmd/core/wire_events.go` | nothing | nothing |
| The route serves a clarification | the handler frames `sse-event.v1` clarification; the feed never made one | the producer: the one open question, from the stored question and the pack's words | pack text for the candidate questions, labels a card may show, and the frame for a slot question (below) |
| The route serves a confirmation | the card from the pack's labels (A1573) | nothing | nothing |
| The route serves an answer | nothing | nothing | decisions; not this session |
| Masked | the handler refuses a text the mask would change | the feed also applies the card contract's stricter digit rule | nothing |
| Unmounted until the reader is configured | done | nothing | nothing |

Overlap with open pull requests: noema#1397 changes `edge/events/events.go`, which this does not touch; a trial merge of the two is clean. `compose.go`, `compose_surfaces.go`, `wire_readiness_test.go` and the core's README are also changed by the BEN-39 stack, CAP-01, OBS-05, OBS-06, SEC-20, TRU-15, TRU-23 and TRU-24; the edits here are one line or two each.

## Session summary
- What changed: `cmd/core/wire_events_clarification.go` (which question is open, its card, what is withheld), `wire_events_batch.go` (the cursors, moved out of `wire_events.go`), `compose_events_questions.go` (stored questions per tenant login, the options' life, the pack's words per tenant). No contract, migration, pack or `edge/events` code change.
- How it behaves:
  - Only the latest question can be open. It closes when the Record shows an answer, an expiry, a new intent version, a new candidate set, a new decision, or the investigation leaving `AWAITING_CLARIFICATION`.
  - The options end at the earlier of the question's expiry and the pack's life of the options, the same life the answer route uses. The card's `expires_at` is that time.
  - Every recorded question keeps one cursor whether it is shown or not. So an answered question moves no later event, and `Last-Event-ID` neither repeats nor loses one.
  - A question that cannot be shown is withheld, counted once and logged with a fixed reason. A store that cannot be read ends the read with an error, so the reader comes back.
- Why: US-02 needs the person to see the question they answer (A588, A757, A998; REQ-API-001, REQ-UI-002, REQ-AMB-004, REQ-AMB-006).
- Risks, and how they are contained: a question shown that the answer route refuses (the closing rules mirror it); internal data on the wire (the card type has no member for it, and a test looks for each one).
- Tests added: `wire_events_clarification_test.go` (REQ-API-001, REQ-UI-002, REQ-AMB-004, REQ-AMB-006, US-02; INV-12, INV-16, INV-21; AGENT-09, AGENT-13) and `compose_events_questions_test.go` (the same, over a real PostgreSQL, Record chain, edge and route; INV-14).
- Regression cases added: a stored label that is a bare instant passes the mask and is refused by `overlay-card.v1`. The contract validator found it on the first card this feed made.
- Debt entries: none.
- Conflicts raised: the label finding below.

## With the shipped pack no question is shown yet

1. The pack has no text for `options_key` or for any `question_key` of the attribute order. Wording is the Founder's and a native speaker's. Reason in the log: `NO_TEXT`.
2. Two matches told apart by time are stored with a bare UTC instant as the label, and a grouped amount such as `20,000.00` has five digits in a run. `clarification.v1` accepts both and `overlay-card.v1` refuses both. The safer reading was taken: withheld (`NOT_SHOWABLE`), never rewritten here. The label has to be made showable where Trust makes it, or the contract has to allow it.
3. A question for one slot's value has its text, and the feed builds its `clarification-view.v1`. The route cannot carry it before noema#1397. Then `viewEvent` returns `events.Event{ClarificationView: v}, true`, its test is updated, and nothing else changes. Reason in the log: `VIEW_NOT_FRAMED`.

## QA
- Red, seen locally in commit `0a3736ad8`: `wire_events_clarification_test.go:134: events 1:understanding, 2:working, 3:needs_input, done false; want the question third`. CI has not run.
- Green, local: `go test ./cmd/... ./edge/events ./trust/packset ./explanation`; the EDG-02 and events tests of `cmd/core` with `-race`.
- Hand mutants: 56 killed, each by a named test. The first run left six alive, because a test closed the question twice and the cursor beyond the end was not asked for. Both tests were repaired and the six were then killed. Two more mutants did not compile and were not replaced: a fixed options life, and ignoring an unreadable state change in `openQuestion` (`derive` refuses such a row first).
- Contract: the card made by the composed test passes `tools/contracts/validate.py --instance sse-event`; the slot view passes the `sse-event.v2` schema. Both were checked by hand, not in a test.
- With noema#1397's `events.go` and the one change in `viewEvent` applied for a moment, the slot question is sent at its cursor and only the test that names the gap fails.
- Empty (no options, blank label), huge (over each limit, over the batch cap), replayed (`Last-Event-ID` before, at and after the question), concurrent (the shared count, with `-race`), wrong tenant and wrong person (404, store not asked): tested. A crash at each step: not applicable, the feed only reads.
- Try to break: a stored question that disagrees with its Record row in any field is withheld; a row with a missing field is an error; a clock at the exact end shows nothing.
- `core_frozen_diff.py scope`, the neutrality guard and lint are clean. gitleaks over the three code commits: no leaks.

## Pre-work for the next agent
- Exact next step: after noema#1397 merges, make the one change in `viewEvent`. When the pack has its texts and labels, change the two tests that name the gaps.
- Open questions (owner): the wording (Founder, native speaker); the form of a time and an amount label (Architect); whether `CLARIFICATION_EXPIRED` also closes a slot question on the stream, as it does here (Architect).
- Files to read first: `cmd/core/wire_events_clarification.go`.
- Do not touch: the cursor rule in `wire_events_batch.go` without the reconnect tests.

# Session 2026-12-24 · EDG-02 · G2

## Session summary
- What changed: noema#1397 is merged into this branch, so a question for one slot's value is now sent as `clarification-view.v1` (A998). The life of the options is that of the pack that declares the intent the question was asked about; the feed reads the intent's node from the Record (A1972).
- Findings 2 and 3 above are closed: the labels carry the pack's local form (AMB-02) and the route carries the view. Finding 1 stands: the pack has no text for the candidate questions.
- Tests added or changed: `TestEDG02ASlotQuestionIsSentAsAView`, `TestEDG02TheOptionsLifeIsAskedForTheIntentTheQuestionIsAbout`, `TestEDG02AQuestionAboutTwoTimesIsShownInThePacksLocalForm` (replaces the test that named the label gap). The composed test answers "none of these", because a choice now settles the reference (A1969).
- Risks, and how they are contained: a Record row that names no node gives the shortest time, never a longer one.
- Regression cases, debt entries, conflicts: none.
- Stacked on noema#1670 (AMB-03) and noema#1397 (STM-01).

## Pre-work for the next agent
- Exact next step: the wording of the candidate questions in the pack.
- Files to read first: `cmd/core/wire_events_clarification.go`.
- Do not touch: the cursor rule in `wire_events_batch.go` without the reconnect tests.

# Session 2026-12-24 (later) · EDG-02 · G2 (A1957: the answer, live and after a reload)

## Audit
| Done-when item | On `main` | This session | Missing |
|---|---|---|---|
| The stream serves an answer | the frame only | the feed sends the answer recorded with the explanation (`cmd/core/wire_events_answer.go`) | the pack's `next_what` parts; without them no answer is stored |
| A reload shows it | `GET /v1/investigations/{id}` gives the stage alone | `last_answer`, read from the Record | the same pack text |

## Session summary
- What changed: `readAnswer`, `currentAnswer` and `answeringReader` in `wire_events_answer.go`; one step kind in `wire_events_batch.go`; `last_answer` in `investigation.go`; `withAnswers` in `compose.go`.
- How it behaves: the last explanation of the conversation stands until a newer version of the request, a later explanation or a blocked one. A withdrawn answer keeps its cursor and is not shown. The reload looks in the Record only in COMPLETED, REJECTED, ESCALATING and ESCALATED.
- Why: A1957, REQ-API-001, REQ-UI-002; INV-11, INV-12, INV-21.
- Risks, and how they are contained: an answer that is not the explainer's or not of the contract's shape is an error, never a part of an answer; a Record that cannot be read is 503, never "no answer"; ownership is decided before the Record is read. The reload reads the tenant's whole chain, as the stream does (DEBT-60).
- Tests added: `wire_events_answer_test.go`, and `wire_events_answer_pg_test.go`: Trust's refusal of a late confirmation, the composed explainer with its own login and key, the Record, the stream and the reload, over a real PostgreSQL, for the owner and another person.
- Found by it: a pack that gave a refusal a part (`REJECT_<REASON>/next_what`) stopped the explainer from starting. Fixed in feat/RES-03-stored-answer with the same line as feat/UND-07-decline-text.
- Debt entries, conflicts: none.
- Stacked on feat/INP-01-plain-text-follow-up; feat/RES-03-stored-answer is merged in.

## QA
- Red, local: the first red commit, `a7bbd548d`, did not build (an unused variable in the stub), so it proves nothing. The red that counts is the commit named "RED again": `wire_events_answer_test.go:73: ... want understanding, working, the answer, answered`, the reload without `last_answer`, and `wire_events_answer_pg_test.go: the stream: 200` with no answer. CI has not run.
- Hand mutants: 16 killed by named tests; the one that left the reader uncomposed survived at first and `TestTheReadBoundIsRequiredWhenTheOrchestratorSettingsAreGiven` now asks for it.

## Pre-work for the next agent
- Exact next step: the pack's `next_what` text for each class and each refusal; a refusal whose class has advice also needs `/advice_do_not`, or the explanation is blocked.
- Files to read first: `cmd/core/wire_events_answer.go`.
- Do not touch: the cursor rule in `wire_events_batch.go` without the reconnect tests.
## Session 2026-12-24 · mutants of the question event

- Nothing changed in code or tests. Nine hand mutants of the question event were run and all nine are caught. Two of them did not compile at first and were written again: a slot question that is withheld (`TestEDG02ASlotQuestionIsSentAsAView`) and a text with a long run of digits that is shown (`TestEDG02AQuestionThatCannotBeShownIsWithheldCountedAndNamed`).
