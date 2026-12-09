# evidence/caseread

Outcome's read-only view of the case system (A1047): `Reader` implements `verifier.CaseReader` over the case adapter's find, and `Build` makes it from the two case settings, `NOEMA_CASE_URL` and `NOEMA_CASE_RUNTIME_TOKEN_FILE`. It lives under `evidence` because the case adapter is one that only `execution` and `evidence` may import (A949); the verifier never imports it.

- Implements: REQ-VER-001, REQ-EXE-003. INV-04, INV-14, AGENT-13, AGENT-16.
- A query is passed as asked, with no page size of its own. A page keeps its items, cursor and completeness marker. A failed read is a `*verifier.ReadError` of kind UNAVAILABLE, MALFORMED or REFUSED, never an empty complete page (INV-19). The reader can only find: no write, no single-case read.
- `Build`: no settings give no reader, no gap and no error; one gives the name of the other; an unusable one is an error that names the settings and quotes no value. Nothing is dialled.
- Tests: `cd services/core && go test ./evidence/caseread`.
