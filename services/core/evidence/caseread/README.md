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

## A1949 (EXE-05): the logged-reference reader

- `ReferenceReader` is Outcome's read-only view of the references logged on a target: what a write of the archetype `LOG_REFERENCE` leaves behind. It names no kind of reference; the pack says which capability logs one and under which entity it is read. The adapter's own method and type names stay in one function (`portread.LoggedReferences`); the reader is in `attachments.go`, beside the reader of attachments.
- A logged reference names its target only, so its principal, subject and epoch are the target's (A185). A reference or a target of another tenant, another target's reference, and a target that names no principal or subject are refused, never filled in (INV-12).
- An incomplete list, of targets or of one target's references, is never a complete page (INV-19). A read that names neither a key nor a subject with its principal is refused before anything is read.
