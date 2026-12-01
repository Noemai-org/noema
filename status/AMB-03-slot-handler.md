# Session 2026-11-29 · AMB-03 · A586, A591, A743, A786 (C1, interim, relayed): the SLOT answer handler

## Session summary
- What changed: `orchestrator/portadapters/slotanswer.Handler.Answer(ctx, session, clarificationID, text)`: the handler EL's route (POST /v1/conversations/{conversation_ref}/messages, a message that carries a `clarification_id`) calls for a SLOT answer. Ports: the question (`trustpg2.Clarifications.ByID`, #1084), the Interpreter (untrusted text to the slot's typed value), the intents (latest version; save the next), the gate (`understanding.Gate`), Trust's re-evaluation and the clock. Order: the request is checked (nothing is called for a bad one); the question is found for the session's tenant; SLOT mode, not expired; the intent is the session's principal's (another's is NOT FOUND) and still the version the question was asked about (used once: after the save the latest version moves on); only then the Interpreter is asked; `understanding.SupersedeWithSlot` builds v(N+1) (it never overwrites a held slot); the gate admits or the answer is rejected and nothing is saved; save; Trust runs again over `<id>@<N+1>` (A743).
- Why: A786 ruling 1 (C1 supplies the handler behind EL's route), A591 (the answer is untrusted text, bound to its card, same session and principal, used once, refused when expired).
- Risks: the Interpreter port for a SLOT value, the intents adapter (latest and save-next over `intentstore`), the Trust re-evaluation adapter and the composition are not built here: ports and fakes only, so nothing runs in production until they are given. A CLARIFICATION_ANSWERED Record event is NOT written: it needs the same transaction as the intent save (`intentstore.Save` owns its transaction), listed. The question itself is written by the Recorder (#1101).
- Tests added (REQ-AMB-001, REQ-AMB-004; INV-02, INV-12; AGENT-09): `handler_test.go` (four, over the real gate; the fakes record the order of the calls). Regression cases: the red at `b7df6f8fe`. Five hand mutants, each caught (no expiry check, no principal check, no used-once check, no SLOT-mode check, Trust run after a failed save). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: (1) the Interpreter's SLOT call (the model service's schema for one slot); (2) the intents adapter: `Latest` over `intentstore.Reader` and `SaveNext` over `intentstore.Save` with the session's actor, the prior's node, subject and epoch; (3) the Trust re-evaluation adapter; (4) EL's route calls `Answer` when the message carries a `clarification_id`.
- Open questions (Architect): the CLARIFICATION_ANSWERED event in the same transaction as the save (needs `intentstore` to take a transaction or an event).
- Do not touch: `understanding/slotanswer.go` (#1049).

# Session 2026-12-01 13:30 WAT · AMB-03 · A806 item 1: the SLOT handler is idempotent after the save

## Session summary
- What changed (PR #1105): `slotanswer.Prior` gains `AnsweredBy`, the id of the clarification whose answer created the stored version (read by the intents adapter from the CLARIFICATION_ANSWERED event the version was saved with; empty when no answer created it). `Answer`: when the stored latest version is not the one the question was asked about but was created from this very clarification id, it skips the Interpreter and the save and runs Trust again over the stored version (`reevaluate`), returning its outcome. Any other moved intent (created from another clarification, or by no answer) is still `ErrSuperseded`; the principal and tenant checks come first and are unchanged, so another principal's version is still `ErrNotFound`; the expiry check also comes first, so a retry after the question expired is still `ErrExpired` (the ruling is silent on that: the safer reading is kept and listed as a question).
- Why: Codex P2 at `76dab92db` (handler.go:157) and A806 (DEC-2026-11-30-architect-rulings-a802-a807): "if the intent is already at version N+1 created from this clarification id, a retry skips the save and re-runs the Trust evaluation, returning its outcome."
- Risks: the intents adapter does not fill `AnsweredBy` yet (the adapter over `intentstore` is not built; `intentstore.SaveAnswering`, #1110, writes the event). Until it does, `AnsweredBy` is empty and the retry is superseded, as before: fail closed.
- Tests added (REQ-AMB-001, REQ-AMB-004; INV-02, INV-12; AGENT-09): `TestARetryAfterAReevaluateFailureSkipsTheSaveAndRunsTrustAgain` (the red), `TestARetryNamingAnotherClarificationOrAnotherPrincipalIsStillRefused` (guards; green on the old code too). Regression case: the red at `47f7608f6`. Four hand mutants, each caught (no created-from check, the retry path always, no principal check, the retry saves again). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the intents adapter's `Latest` fills `AnsweredBy` from the CLARIFICATION_ANSWERED event of the latest version (same Trust login, same tenant).
- Open questions (Architect): should a retry after the question's expiry still re-run Trust over an answer that was saved in time? Kept refused (`ErrExpired`) until ruled.
- Do not touch: `understanding/slotanswer.go` (#1049).

# Session 2026-12-01 15:20 WAT · AMB-03 (Codex on 591dd691: the expiry and the recovery)

## Session summary
- What changed: `slotanswer.Handler.Answer` reads the intent and checks the principal first, then recovers an answer this clarification already saved (skips the interpreter and the save, runs Trust again), and only then applies the question's expiry to a new answer. An expired question of another principal is `ErrNotFound`, not `ErrExpired` (A590, INV-12). A806 stands; the Codex P2 at `handler.go:103` is addressed.
- Why: a retry after the question expired returned `ErrExpired`, so Trust could not be re-run for an answer already saved.
- Risks, and how they are contained: the expiry is not checked on the recovery path, which applies no new answer and writes nothing but Trust's own evaluation; another clarification's version, a version no answer created and a new answer still meet `ErrExpired` or `ErrSuperseded` before anything is called.
- Tests added (REQ-AMB-005; INV-12): `TestARetryAfterTheQuestionExpiredStillRunsTrustAgain`, `TestAnExpiredQuestionIsStillRefusedUnlessItsOwnSavedAnswerIsBeingRecovered`. Red `e7a4501e9`. Hand mutants: 3 run (expiry before the recovery, no expiry check, no principal check), 3 killed.
- Regression cases added: the two tests above.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the intents adapter over `intentstore` must fill `Prior.AnsweredBy` (from the CLARIFICATION_ANSWERED event of the latest version), or the retry still ends as `ErrSuperseded` (fail closed).
- Open questions (owner): none new.
- Files to read first: `services/core/orchestrator/portadapters/slotanswer/handler.go`.
- Do not touch: the Interpreter port and the gate.

# Session 2026-12-01 15:45 WAT · AMB-03 (SR on e7a4501e: the mode check after the principal)

## Session summary
- What changed (PR link: #1105): `Answer` now reads the intent and compares the session's principal before it checks the question's mode, so another principal's question is `ErrNotFound` whatever its mode or expiry (A590, INV-12). The order is: the principal, the mode, the recovery of an answer this clarification already saved (no expiry check), the expiry, superseded. The red (`802aced10`) decides the order of the retry; the Architect may overrule it.
- Why: SR NOT READY at `e7a4501e`: principal B learned from "not a slot question" or "expired" that principal A's `clr_` id exists.
- Tests added (REQ-AMB-005; INV-12): `TestAnotherPrincipalsQuestionIsNotFoundWhateverItsModeOrExpiry` (four cases). Hand mutants: 3 run (mode before the principal, no mode check, no expiry check), 3 killed.
- Risks, debt, conflicts: none new.

## Pre-work for the next agent
- Exact next step: the intents adapter fills `Prior.AnsweredBy`, read only for the session's tenant.
