# evidence/caseread

Outcome's read-only view of the case system (A1047): `Reader` implements `verifier.CaseReader` over the case adapter's find, and `Build` makes it from the two case settings, `NOEMA_CASE_URL` and `NOEMA_CASE_READ_TOKEN_FILE`. It lives under `evidence` because the case adapter is one that only `execution` and `evidence` may import (A949); the verifier never imports it.

- Implements: REQ-VER-001, REQ-EXE-003. INV-04, INV-14, AGENT-13, AGENT-16.
- A query is passed as asked, with no page size of its own. A page keeps its items, cursor and completeness marker. A failed read is a `*verifier.ReadError` of kind UNAVAILABLE, MALFORMED or REFUSED, never an empty complete page (INV-19). The reader can only find: no write, no single-case read.
- `Build`: no settings give no reader, no gap and no error; one gives the name of the other; an unusable one is an error that names the settings and quotes no value. Nothing is dialled.
- Tests: `cd services/core && go test ./evidence/caseread`.

## A1316: the evidence reader and the two keys of a case

- `AttachmentReader` is Outcome's read-only view of the evidence a case holds, over the adapter's `FindEvidence` and `GetCase`. A record is a generic target record: `ID` the attachment id, `SubjectRef` the case id, attributes `case` and `payload_hash`. `payload_hash` is `crypto.HashOf` of the payload actually received, the hash a HASHED plan param is disclosed under, never the target's own claim. The payload text never leaves the reader (AGENT-13).
- Principal scope (INV-12): the case is read before its evidence is returned; a case of another tenant, or one that names no principal, is refused, and a case of another principal gives no records on a read by subject.
- A case holds two keys, the one it was created under and the one of its latest route. A read by key returns the record under the asked key; a read by subject carries the receipt's key as `KeyHint` (never a filter), and the record holds the hint when it is one of the two. A case created and routed is found once under each key.
- Tests: `cd services/core && go test ./evidence/caseread`; the real-target fault tests are in `adapters/outcome_e2e/follow_up_verification_test.go`.

## EXE-05: the complaint reader

- `ComplaintReader` is Outcome's read-only view of complaint references, over the adapter's `FindComplaints`, `FindCases` and `GetCase`. The target's complaint row names its case only, so the record's principal, subject and epoch are the case's (a case is the subject and epoch, A185). The record has no status and no creating intent, because the target gives none for a complaint; the pack's `effective_at` (a Timestamp the logged predicate does not read) is not served.
- A read by key asks for the key. A read by subject reads the principal's cases of the subject, then the complaints of each; it needs both the principal and the subject (INV-12).
- An incomplete list is never absence (INV-19). When one case's complaint list is incomplete, the page is incomplete and has no cursor, so the verdict is UNKNOWN. The reader does not page through one case's complaints: the outcome allows exactly one.
- A complaint or a case of another tenant, a complaint of another case, a case of another principal or subject, and a case that names no principal or no subject are refused.
- Tests: `complaints_test.go`; against the real target, `adapters/outcome_e2e/four_writes_verdict_test.go`.
