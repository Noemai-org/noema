-- 0126: one question per round of a slot (AMB-02; the second reviewer's condition on noema#1666; PERD REQ-AMB-004, REQ-AMB-006; INV-21, EC-E16). Forward-only: never edited after merge.
--
-- The round of a question is one plus the questions the Record holds for the conversation and the slot. Two turns evaluated at once read the same history and would both record the same round,
-- so a slot could be asked about more often than the two rounds REQ-AMB-006 allows. This unique index refuses the second one: its transaction, with its decision and its events, is undone.
--
-- The correlation id, the slot and the round are read from the signed document, as migration 0044 reads the clarification id. A CLARIFY that carries no clarification object (written before
-- questions were stored) has NULL there and is not compared. The table is insert-only, so the index is only ever added to.

CREATE UNIQUE INDEX decision_record_clarification_round_key ON decision_record
  (tenant_id, (json ->> 'correlation_id'), (json #>> '{clarification,slot}'), (json #>> '{clarification,round}'))
  WHERE outcome = 'CLARIFY';
