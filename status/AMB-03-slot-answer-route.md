# Session 2026-11-28 · AMB-03 · A779 (C1, interim, relayed): the clarification lookup and its index; the route is not built

## Session summary
- What changed: migration `0044_decision_clarification_index.sql` (the named partial index `decision_record_clarification_idx` on `(tenant_id, json -> 'clarification' ->> 'clarification_id')` where `outcome = 'CLARIFY'`, not unique) and `trustpg2.Clarifications.ByID`, the read of a question by its id for one tenant: it returns the decision, correlation, intent, slot, mode, question key, round and expiry; another tenant's, an unknown id and a record of another outcome are not found; two records with one id are `ErrClarificationAmbiguous`; a malformed tenant or id, no pool and no deadline are `ErrRequestForm`.
- Why: A779 (1) and (2). The answer to a clarification names it by id, and the Decision Record is the only place the question is stored.
- NOT built, stopped on purpose (the directive's stop rule): the route. See the [OPEN] list below.
- Risks: the migration is Tier 1 and needs the independent role read (A685; EL or C2). The number 0044 may be taken first; renumber at merge, content unchanged.
- Tests added (REQ-AMB-005, REQ-TRU-003; INV-12): `clarification_index_test.go` (platform/db), `clarifications_test.go` (trustpg2, real PostgreSQL, two tenant logins). Regression cases: the red at `555dd3ab9`. Debt entries: none.

## [OPEN] for the Architect (AGENT-02; nothing here is decided)
1. **The path.** A779 names `POST /v1/clarifications/{clarification_id}`. `/contracts` defines no such route. The follow-up route it does define (PERD 39.2, `contracts/README.md`) is `POST /v1/conversations/{conversation_ref}/messages` with `message-request.v1` (`request_id`, `text?`, `option_id?`, `clarification_id?`), and `main` has no implementation of it. Which path carries a SLOT answer?
2. **The body.** `clarification-answer.v1` is a typed map slot to value (DEC-2026-10-18), with no route and no codegen root; `message-request.v1` carries free `text`, and the SLOT-mode text of A591 says the answer is ordinary untrusted text through the normal intake and schema gate. Is the SLOT answer typed (then `SupersedeWithSlot` takes it directly, and something must validate the slot type) or text (then the Interpreter reads it, and the route is the follow-up route, not a new one)?
3. **Nothing writes a CLARIFY record yet.** `trust/recorder/doc.go` says "Not built here: CLARIFY (its clarification is not mapped to the contract)". Until the Recorder writes the `clarification` member, `ByID` finds nothing outside its tests. Who builds that, and under which ruling (A574, A577 cover the null basis)?
4. **Unique?** Should two CLARIFY records of one tenant be allowed to carry one `clarification_id`? This migration makes the index non-unique and the reader refuses an ambiguous id; a unique index would be a write rule and is the Architect's call.

## Pre-work for the next agent
- Exact next step: rulings 1 and 2, then the route over `Clarifications.ByID` and #1049's `SupersedeWithSlot`.
- Do not touch: `contracts/` (both Founders), migration 0043.
