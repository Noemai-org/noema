# Session 2026-12-07 19:10 WAT · CON-12 follow-up for 0053 (A1012: the answer is bound to the stored packet)

## Session summary
- What changed (PR noema#<this PR>, stacked on noema#1200): migration 0053 (unmerged, edited in place): the trigger compares `correlation_id`; `confirmation_answer.packet_hash` (nullable, the contract's hash form) and the trigger `confirmation_answer_requires_packet`: an ACCEPT of a request with no stored packet is refused (class 23), an answer that names another hash is refused, a DECLINE that names one is refused, and the database fills `packet_hash` from the one stored packet. A NOT VALID CHECK (`response <> 'ACCEPT' OR packet_hash IS NOT NULL`) is the second guard for new rows. `platform/db/approval_packet_binding_test.go`, `cmd/core/approval_packet_store_test.go`; `internal/testpg/packet.go` (a shared helper that stores the packet of a request); the `answer` helper of `platform/db` and the answering tests of `trustpg2` store the packet first.
- Why: A1012 (SR findings P2 1 to 5 on #1200); REQ-TRU-015, REQ-AUD-001, INV-25: an approval is the answer to the packet the approver was shown, and the Record must be able to name that packet.
- Risks, and how they are contained: (1) Nothing writes the packet table from a live decision yet (CON-12 later slice), so until the writer lands an ACCEPT through `trustpg2.Requests.Answer` is refused; no running stack answers a request today. (2) An ACCEPT of a request that has no packet and is also expired or superseded now gets the generic class 23 refusal, not 23E01 or 23S01 (the packet trigger sorts first); `mapErr` turns it into `ErrRequestConflict`. A DECLINE is unchanged. (3) Existing answers recorded before the column have none; the CHECK is NOT VALID for that reason.
- Tests added (REQ-TRU-015, REQ-AUD-001, INV-25): `TestAnAcceptOfARequestWithNoStoredPacketIsRefused`, `TestADeclineOfARequestWithNoStoredPacketIsRecorded`, `TestAnAcceptRecordsTheHashOfTheStoredPacket`, `TestAnAnswerThatNamesAnotherPacketHashIsRefused`, `TestTheAnswersPacketHashIsOfTheContractsFormAndNeverEdited`, `TestAPacketMissingNullOrMistypedInAComparedMemberIsRefused` (40 cases), `TestAPacketsRecordedAtIsTheDatabasesClock`, `TestAPacketOfAnotherCorrelationIsRefused`, `TestAPacketForAnotherTenantsRequestAndForNoRequestRefuseAlike`, `TestTheBuiltPacketIsTheOneTheDatabaseAcceptsAndAnAcceptRecordsItsHash`.
- Regression cases added: the above. The red (`31f23737`) failed on the unchanged 0053 for the answer, hash and correlation tests; the P2 1, P2 2 and foreign-or-missing cases pass on it and pin it.
- Debt entries: none.
- Conflicts raised: none. To confirm with the Architect: (a) the amount cannot be compared by the database (the parameters hash is a hash), so it stays bound in `Build` (A892); (b) the packet writer from a live decision must land before an ACCEPT can pass through the production path.

## Pre-work for the next agent
- Exact next step: the writer that stores the packet when a CONFIRM decision opens a request (so an ACCEPT can pass in a running stack), in the same transaction as the request.
- Open questions (owner): none new.
- Files to read first: `services/core/migrations/0053_approval_packet.sql`, `services/core/internal/testpg/packet.go`.
- Do not touch: the 0032 triggers.

# Session 2026-12-08 13:00 WAT · CON-12 (A1029 on noema#1419)

## Session summary
- What changed (PR links): noema#1419, migration 0053 (unmerged, edited in place): the packet trigger is renamed `confirmation_answer_requires_request_packet`, so it sorts after `confirmation_answer_requires_request` and the request's typed refusals come first: an answer to an expired request is 23E01 and to a superseded request 23S01, with or without a stored packet. The generic class 23 refusal stays for a live request whose packet is missing (the "To confirm" item of the PR is answered).
- Why: A1029. A caller must be told the request is stale, not that its packet is missing; the typed codes are what the store maps to its errors (A368).
- Risks, and how they are contained: the packet is now read after the request check, which holds the request's advisory lock, so it is read under that lock too. Trigger order is by name; the test pins the order by its outcome.
- Tests added (REQ, INV, US or EC IDs): REQ-TRU-015: `TestTheTypedRefusalsOfAnAnswerComeBeforeTheMissingPacketRefusal` (red `edac107a`, first failing assertion `approval_packet_binding_test.go:203`: an ACCEPT of an expired request with no packet was class 23000, want 23E01).
- Regression cases added: the same test; it fails if the trigger is renamed back.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the packet writer (a later CON-12 slice) stores the packet before the answer; until then a live ACCEPT is refused.
- Open questions (owner): none.
- Files to read first: `services/core/migrations/0053_approval_packet.sql`.
- Do not touch: merged migrations.
