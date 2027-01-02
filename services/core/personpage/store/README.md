# personpage/store

Date: 2027-01-01 · Status: built, tests written first (red `2487003d9`, `1730893ef`)

## What this is for
The person origin's store over PostgreSQL and the Record (PGE-02; REQ-PGE-003, REQ-AUD-001, REQ-SEC-004; INV-12; design v3.4 8.3A to 8.3C). It implements `connect.Invites`, `connect.Keys`, `connect.Store`, `connect.Record` and `pages.Pending`, and lists connections for My agents.

## How it is written
One login: the edge's own emitter login (`core-edge`). No new role, and nothing in `deploy/` changes. The tables are reached only through the `person_*` functions of migration 0241, which refuse any other login and take the login's own tenant. The final step is one transaction: the Record event (`CONNECTION_CHANGED`, record-event.v4 minor 4.20) is appended first, then the invitation is used, the key bound and the connection stored. If any of it fails, none of it is kept.

## Rules
- An invitation or a consent is stored only as the digest of its handle or token. A consent is taken once, inside its lifetime, by its own tenant.
- A key bound anywhere else reads as bound, with no name and no tenant.
- A changed connection is saved only at the version the caller read, and its Record event is appended with it.
- The consent lifetime is a Founder value: zero refuses to keep a consent. Every call needs a context deadline.

## Tests
`cd services/core && go test ./personpage/store ./platform/db` (needs Docker; in CI it runs with the other database tests).
