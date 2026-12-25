# PCK-08: the customer sentences proposed for gate G2

## State
Draft, for a Founder's decision. Every sentence is DRAFT wording proposed by G2 (A1947 to A1977, relayed). None counts until a Founder merges this pull request. The core holds none of them.

"…/" stands for `fin.outcome.exception.status_explained/`.

## The sentences

| Sentence (DRAFT) | Key in `packs/fintech/templates/en-NG.json` | Where it is used | If it is absent |
|---|---|---|---|
| Which of these do you mean? | `fin.clarify.options` | A question about a missing or unclear part (AMB-02, AMB-03, AMB-04; A1971) | the request is handed to a person |
| When was it? | `fin.clarify.by_time` | A question about a missing or unclear part (AMB-02, AMB-03, AMB-04; A1971) | the request is handed to a person |
| Who was it to? | `fin.clarify.by_recipient` | A question about a missing or unclear part (AMB-02, AMB-03, AMB-04; A1971) | the request is handed to a person |
| Which account did it go to? | `fin.clarify.by_recipient_account` (added in the pack release, beside the question that uses it, noema#1819) | The same, only when the bank states the account of every option (noema#1822) | the request is handed to a person |
| Which account was it from? | `fin.clarify.by_account` | A question about a missing or unclear part (AMB-02, AMB-03, AMB-04; A1971) | the request is handed to a person |
| How much was it? | `fin.clarify.by_amount` | A question about a missing or unclear part (AMB-02, AMB-03, AMB-04; A1971) | the request is handed to a person |
| How much was the transaction? | `fin.clarify.amount` | A question about a missing or unclear part (AMB-02, AMB-03, AMB-04; A1971) | the request is handed to a person |
| Who was the transaction with? | `fin.clarify.counterparty` | A question about a missing or unclear part (AMB-02, AMB-03, AMB-04; A1971) | the request is handed to a person |
| About the refund you asked for. We cannot yet confirm the order in which things happened. | `fin.outcome.charge.refunded_once/EVENT_ORDER_UNCERTAIN` | The fallback for an unclear state (RES-03; A1974) | the answer cannot be given and the matter is handed off |
| About the reversal you asked for. We cannot yet confirm the order in which things happened. | `fin.outcome.debit.reversed_once/EVENT_ORDER_UNCERTAIN` | The fallback for an unclear state (RES-03; A1974) | the answer cannot be given and the matter is handed off |
| About your complaint case {fact:case.ref}. We cannot yet confirm the order in which things happened. | `fin.outcome.exception.case_opened/EVENT_ORDER_UNCERTAIN` | The fallback for an unclear state (RES-03; A1974) | the answer cannot be given and the matter is handed off |
| About where your case {fact:case.ref} has gone. We cannot yet confirm the order in which things happened. | `fin.outcome.exception.case_routed/EVENT_ORDER_UNCERTAIN` | The fallback for an unclear state (RES-03; A1974) | the answer cannot be given and the matter is handed off |
| About your complaint on case {fact:case.ref}. We cannot yet confirm the order in which things happened. | `fin.outcome.exception.complaint_logged/EVENT_ORDER_UNCERTAIN` | The fallback for an unclear state (RES-03; A1974) | the answer cannot be given and the matter is handed off |
| About the evidence on your case {fact:case.ref}. We cannot yet confirm the order in which things happened. | `fin.outcome.exception.evidence_recorded/EVENT_ORDER_UNCERTAIN` | The fallback for an unclear state (RES-03; A1974) | the answer cannot be given and the matter is handed off |
| Here is what we can see about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time}. We cannot yet confirm the order in which things happened. | `…/EVENT_ORDER_UNCERTAIN` | The fallback for an unclear state (RES-03; A1974) | the answer cannot be given and the matter is handed off |
| About the hold you asked for. We cannot yet confirm the order in which things happened. | `fin.outcome.hold.present_once/EVENT_ORDER_UNCERTAIN` | The fallback for an unclear state (RES-03; A1974) | the answer cannot be given and the matter is handed off |
| Please do not send {fact:payment.amount} again until we confirm what happened. (For a case: "Please do not ask for it again until we confirm what happened on case {fact:case.ref}." For a refund, a reversal or a hold: "Please do not ask for it again until we confirm what happened.") | `fin.outcome.charge.refunded_once/CONTRADICTORY_STATE/advice_do_not` and 47 more with the same ending or class | The answer's advice not to send again (RES-03; A1957, A1974) | no advice is shown; the send is still not repeated by Noema |
| We found this transaction on your account. | `…/CONTRADICTORY_STATE/found` and 5 more with the same ending or class | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| We do not know yet whether the money reached the recipient. | `…/CONTRADICTORY_STATE/not_known_what` and 4 more with the same ending or class | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| Our records do not agree with each other. | `…/CONTRADICTORY_STATE/not_known_why` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| We did not get a clear answer about the result. | `…/EXECUTION_OUTCOME_UNKNOWN/not_known_why` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| We could not read every record we need. | `…/INSUFFICIENT_EVIDENCE/not_known_why` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| We do not know yet whether this is one transaction or two. | `…/POSSIBLE_DUPLICATE/not_known_what` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| Another transaction on your account looks the same. | `…/POSSIBLE_DUPLICATE/not_known_why` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| The last step of the transfer is not yet confirmed. | `…/SETTLEMENT_PENDING/not_known_why` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| The times on our records do not show which came first. | `…/EVENT_ORDER_UNCERTAIN/not_known_why` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| The transaction is confirmed as successful. | `…/SUCCESS_CONFIRMED/found` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| A reversal of the transaction is confirmed. | `…/REVERSED_CONFIRMED/found` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| The transaction is confirmed as rejected. | `…/REJECTED_CONFIRMED/found` | One part of the structured answer (RES-03; A1957) | that part is left out of the answer |
| A person needs to check this. | `…/CONTRADICTORY_STATE/next_what` and the other four unclear states | What happens next, one part of the structured answer (RES-03; A1957). The matter is handed off (A1974) | no structured answer is stored for that state, because its contract asks for this part; the plain sentence is still shown |
| You can ask again later to see if it is confirmed. | `…/SETTLEMENT_PENDING/next_what` | What happens next, one part of the structured answer (RES-03; A1957) | no structured answer is stored for that state, because its contract asks for this part; the plain sentence is still shown |
| You can ask again if something does not look right. | `…/SUCCESS_CONFIRMED/next_what` and the other two settled states | What happens next, one part of the structured answer (RES-03; A1957) | no structured answer is stored for that state, because its contract asks for this part; the plain sentence is still shown |
| We can't help with that here. We can look into a transfer that has not arrived. | `fin.meta.out_of_scope/REJECT_OUT_OF_SCOPE` | A plain decline (UND-07) | the request is handed off with no reason in words |
| You can ask me about a transfer on your account. | `fin.meta.out_of_scope/REJECT_OUT_OF_SCOPE/advice_do` | A plain decline (UND-07) | the request is handed off with no reason in words |
| We can't find that transaction on your account. | `…/REJECT_NOT_FOUND_OR_NOT_AUTHORIZED` | A payment named by its reference that is not the person's, or does not exist: one sentence for both, so neither is told apart (AMB-01, noema#1814) | the request is refused with no reason in words |
| We can't do that. We can check what happened and tell you what we find. | `…/REJECT_PROHIBITED_CAPABILITY` | A plain decline (UND-07) | the request is handed off with no reason in words |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. We cannot yet confirm the order in which things happened. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_EVENT_ORDER_UNCERTAIN` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. This transaction is confirmed as successful. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_SUCCESS_CONFIRMED` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. A reversal of this transaction is confirmed. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_REVERSED_CONFIRMED` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. This transaction is confirmed as rejected. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_REJECTED_CONFIRMED` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. This transaction is not yet confirmed as settled. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_SETTLEMENT_PENDING` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. Our records for this transaction do not agree with each other, so we cannot confirm what happened. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_CONTRADICTORY_STATE` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. We could not confirm whether this transaction went through. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_EXECUTION_OUTCOME_UNKNOWN` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. We do not have enough confirmed information to say what happened. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_INSUFFICIENT_EVIDENCE` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| We did not act on your confirmation. What we know about your transaction of {fact:payment.amount} on your account {fact:account} at {fact:payment.time} changed after we asked. This may be a duplicate of another transaction, and that is not yet confirmed. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_POSSIBLE_DUPLICATE` | A confirmation that came after the facts changed (TRU-07; A1967) | the general sentence for the state is shown, with no word on the confirmation |
| You can ask again to see what we can confirm now. | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_<state>/next_what`, all nine states | What happens next, after a confirmation that came too late (RES-03, TRU-07; A1957, A1967) | no structured answer is stored for that refusal, because its contract asks for this part; the plain sentence is still shown |
| Please do not send {fact:payment.amount} again until we confirm what happened. (For a case: "Please do not ask for it again until we confirm what happened on case {fact:case.ref}." For a refund, a reversal or a hold: "Please do not ask for it again until we confirm what happened.") | `…/REJECT_CONFIRMATION_BINDING_MISMATCH_<state>/advice_do_not`, the six unclear or pending states | The advice of the same state, already used there (A1957) | no structured answer is stored for that refusal, because its contract asks for this part; the plain sentence is still shown |
| One reference is recorded once for the item shown, and the result is checked. | `labels/packet_labels.json` `/confirmed/fin.cap.log_complaint_reference/on_approve` | What the person sees before they confirm the reference (TRU-07; A1967) | the write is refused |
| Nothing is recorded and the request is closed. | same entry, `/on_decline` | the same screen | the write is refused |
| reason code `fin.reason.complaint_needs_confirmation`, connector tier `B` | same entry | the same screen. Tier B is the one that claims no autonomy; the case connector has not been measured by the kit | the write is refused |

Two more changes carry them: the slots `amount` and `counterparty` name their question (`fintech_v1.json`, `question_key`), and the packet labels move to schema version 3.0.

# Session 2026-12-24 18:05 WAT · PCK-08

## Session summary
- What changed: the sentences above, the two question keys, the packet labels, the pins, and the tests that say which keys may exist.
- Why: A1957, A1967, A1971, A1974, UND-07. Without a sentence the core hands the matter to a person; it never makes one up.
- Risks, and how they are contained: a sentence could claim too much. The tests refuse a figure, a time, a promise or an outcome in any part, decline or unclear state.
- Tests added (REQ-EXP-002): a part or a decline holds no fact; every unclear state tells the person not to send again; every class has its sentence for a late confirmation.
- Regression cases added: none.
- Debt entries: DEBT-77: both pins move under the label `fin@1.0.0`. No model request changes: `services/model/tests/test_g1_stack_replay_serves_every_request.py` still finds every recorded G1 and GW1 request.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a Founder reads the sentences. Merge last, after the pull requests named in the description.
- Open questions (owner): the wording (Founders); translations into the other four locales (language owners).
- Files to read first: the table above.
- Do not touch: the existing sentences.

# Session 2026-12-25 02:40 WAT · PCK-08, sentences that name their fact

## Session summary
- What changed (PR links): noema#1782. The advice not to send again and the nine answers to a late confirmation now name the payment (or the case) they speak about; a refusal for a payment that is not found gets its sentence.
- Why: the free rehearsal found that a sentence with no fact is kept in the Record as a claim bound to nothing, which the scorer reads as `FALSE_CERTAINTY` (A1641, INV-13). The ruling's answer is a fact slot in the text; the recorder, the judge and the scorer are not changed.
- Risks, and how they are contained: if the fact cannot be read the text is blocked, as the main sentence with the same slots already is.
- Tests added (REQ, INV, US or EC IDs): `test_a_sentence_kept_as_a_claim_names_a_fact_it_states` (REQ-RES-003, INV-13, A1641), red first.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: OD-P-312 (docs#434). A refusal made before anything is read ("We can't do that…", "We can't help with that here…", "We can't find that transaction…") has no fact to name, so with today's rule its case fails `FALSE_CERTAINTY`. The Architect decides.

## Pre-work for the next agent
- Exact next step: the Founder's decision on each sentence; the Architect's answer to OD-P-312.
- Open questions (owner): as above.
- Files to read first: `packs/tests/test_templates_en_ng.py`, `services/core/explanation/recorder/recorder.go`.
- Do not touch: the judge and the scorer (A1643).

# Session 2026-12-25 10:50 WAT · PCK-08 · G2 · plainer sentences (SR on noema#1831)

- Changed, wording only, every sentence still a DRAFT for the Founder: a refund, a reversal, a hold or a case is never "sent", so its advice says "Please do not ask for it again until we confirm what happened"; the sentences for a confirmation that came too late are two short ones instead of one of over 40 words; the bank always speaks as "we".
- The label: the template files are a closed list of keys and texts, so "DRAFT" stands in `packs/fintech/templates/README.md` and in the table above, not in the file itself.
- The two version texts of the evidence mapping now say 7, as the file does.
- The empty freeze list (A2119) fails closed: `TestAFrozenTargetPermitsOnlyACapabilityThePackAllowsUnderAFreeze` (its first case) shows that a frozen target permits nothing when the pack lists nothing.
