# Status · GOV-28 (W1) · init.sh follow-up

State: In review (this change). Owner: Engineering Lead role agent. Reviewer: the Security Reviewer validates.

## Session 2026-11-03 · init.sh: migrator credential and database owner (W1 D14a, §6.1 second deviation)
## Session summary
- What changed: `deploy/compose/postgres/init.sh` creates `noema_migrator` (NOLOGIN) and `noema_migration_login`, makes `noema_migrator` the owner of the `noema` database, gives `noema_core` only CONNECT and USAGE on `public` (no CREATE, no TEMPORARY), and reads the new secret `noema_migrator_password`, mounted into `postgres` only. `assert_roles.sql` pins it; `netcheck/matrix.py` runs it against the stack and checks which services hold the secret; `postgres/test_init.sh` runs init.sh on a throwaway cluster and connects as `noema_core`.
- Why: the Architect's order of 3 Nov 2026 (item 6), W1 D14a and the second deviation of §6.1: the core's login owned the database.
- Risks, and how they are contained: (1) Migration `0001` runs `CREATE ROLE` and `GRANT record_append TO CURRENT_USER`, which `noema_migration_login` (no CREATEROLE) cannot do. Nothing runs migrations in Compose today, so nothing breaks; the choice between that login and the superuser for the migrate step is W4's (EXE-08, W1 D14), and EXE-08 must either pre-create the six power roles in the bootstrap or grant CREATEROLE narrowly. (2) W4's migration must create `noema_migrator` with `IF NOT EXISTS`, because the bootstrap now creates it. (3) `noema_core` has no membership of the power roles yet; W4 grants them `NOINHERIT`.
- Tests added: `assert_roles.sql` (owner, no CREATE or TEMPORARY, no owned objects, no recursive membership of `noema_migrator`, role attributes), `test_init.sh` (connects as `noema_core`; CREATE TABLE, CREATE SCHEMA, temp table and SET ROLE noema_migrator are refused), `check_migrator_boundary` in `matrix.py`. Seen failing first: owner was `noema_core` (commit "failing test first").
- Debt entries: closes the database-owner part of DEBT-04.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EXE-08 (W4) builds `cmd/migrate`, the one-shot `migrate` service and the `core` dependency on it; it holds the second copy of `noema_migrator_password`.
- Do not touch: `noema#94`, `noema#90`.

## Session 2026-11-03 (later) · Architect's decision 6: init.sh creates all roles; no migration may need CREATE ROLE
- Done: `init.sh` creates the six power roles (`trust_rw`, `execution_rw`, `outcome_rw`, `record_append`, `evidence_rw`, `orchestrator_rw`, NOLOGIN) and gives `noema_migrator` `record_append` with the admin option. `assert_roles.sql` pins that they exist, cannot log in and are not members of anything that reaches `noema_migrator`. `test_init.sh` now applies migration `0001` as `noema_migration_login` (a plain role) and passes: no CREATE ROLE is needed.
- Finding to resolve with the Security Reviewer: with a non-superuser migration login, `0001` line 207 (`ALTER TABLE record_event OWNER TO record_append`) fails with "permission denied for schema public", because PostgreSQL requires the new owner to have CREATE on the schema (a superuser is exempt). Options: (a) the migrate step runs as the bootstrap superuser (a superuser credential in the migrate step; larger blast radius); (b) the bootstrap grants `record_append` CREATE on `public` until W4's migration transfers the tables to `noema_migrator` and revokes it (done here; the window ends before any runtime login can use the schema, and EXE-08's test 7 must pin it). **Recommendation: (b).** `0001` is immutable, so it cannot be edited out.
- Debt entry proposed: DEBT-05, `record_append` holds CREATE on `public` until EXE-08. Owner: Engineering Lead (EXE-08 is C1). Closes with EXE-08 test 7. (The Steward adds it to `debt.md`; I do not edit the register from here.)

## Session 2026-12-28 · EL · the real status of the signing design (GOV-28 itself)

The sections above are about `init.sh` and stay as they are. This section says where the **signing design** of GOV-28 stands. It is an agent's claim, read at `origin/main` `a27d88f95` (28 Dec 2026) and at `Noemai-org/docs` `main` through the API. It decides nothing. **No invention:** where I did not read a thing, it says so.

### The task row

`tasks.csv` (docs `main`, read 28 Dec): GOV-28, owners EL and FND, REQ-AUD-006 and REQ-EXE-004, needs SEC-12, status "In progress", `blocked` true. Done when: "Decision record and PERD amendment text approved by the founders". The Steward owns that status; I do not edit it.

### Audit table (AGENTS §3a)

| done_when item | What exists | Evidence | What is missing |
|---|---|---|---|
| The decision record | The record is on `docs` `main`: `docs/decisions/DEC-2026-11-01-receipt-and-record-signing.md` (388 lines; D1 to D20 and the PERD amendment text of its §12). Its Status line says it was merged by both Founders' approval on 7 Nov 2026 (Block E, E6), so it counts as a record, and that the pgsodium dependency "stays subject to OD-P-72" | the file itself | the pgsodium part (below) |
| OD-P-72, pgsodium | **Still `[OPEN]`** on `docs` `main`: "Approved by DEC-2026-11-06-architect-rulings A2, conditional on the independent validation of the 66 of 66 spike by Core Engineer 2 (A16); it closes when C2's result is posted on [docs#117](https://github.com/Noemai-org/docs/pull/117) and the record is merged". A separate draft, `DEC-2026-12-06-od-p-72-pgsodium.md`, is **Proposed, for the Founders**: it decides nothing until a Founder ticks a box in its §3 | `docs/open-decisions.md` (OD-P-72); the 6 Dec draft's header | whether C2's result was posted on [docs#117](https://github.com/Noemai-org/docs/pull/117): **NOT VERIFIED** (I did not read that pull request). Whether a Founder ticked the 6 Dec draft: **NOT VERIFIED**; its header says it was a draft |
| The PERD amendment text approved | **Not in force.** `docs/poc/perd/README.md` on `docs` `main` names v1.23 as the "Last version in force"; v1.24 to v1.45 are listed as **proposed drafts that take effect on stated conditions, and "until then the rulings and decisions govern" (A448)**. DEC-2026-11-01 §12 was written for PERD v1.20 | `docs/poc/perd/README.md` rows for v1.23 to v1.45 | the Founders' acceptance of a PERD version that carries the signing text. I did not check which proposed version carries it |
| Ed25519 signing of Record events by each power (D6 to D8, REC-08) | **Built and on `main`.** `chain.Appender` signs every event with a `Signers` set per emitter, and refuses to append without one; the database trigger of migration `0019_record_event_signature.sql` refuses an unverified event; `record/verify/signatures.go` checks every signature (finding kinds `SIGNATURE`, `UNTRUSTED_KEY`) | `status/REC-08.md` (sessions of 7 and 11 Nov); `services/core/migrations/0019_record_event_signature.sql`; `status/SEC-21.md` cites `record/chain/chain.go:73,128,144` and `record/verify/signatures.go:61` | REC-08's own limits, stated in its file: a revoked key's later events halt the tenant (the "safer reading", a Founder call); an event signed after its key's `retired_at` is not flagged; reconstruct says "consistent, not authenticated" until it can read keys. I did not check whether later work closed these |
| Ed25519 receipt signing (D6, EXE-07) | **Built and on `main`**, receipts under `core-execution.ed25519.N`; verified in the database by migration `0013_receipt_signature.sql` | `status/SEC-21.md` audit table (`execution/signing/signing.go`, `cmd/core/execution.go:66`); `services/core/migrations/0013_receipt_signature.sql` | I did not read EXE-07's status file for its own evidence |
| Ed25519 verdict signing | **Built**, under `core-outcome` | `status/SEC-21.md` (`cmd/core/compose_verifier.go:281`) | the same |
| Grants and confirmations (SEC-20, SEC-21-1b) | **Ed25519 on `main`, HMAC signing and live HMAC verification removed.** [#1625](https://github.com/Noemai-org/noema/pull/1625) merged 25 Dec 2026 (`a743a5b28`): `trust/custody`, `trust/grants/trustkey`, `platform/sigverify/keydir`, Execution holding Trust's public key only, two lint rules and a no-handle test. [#1896](https://github.com/Noemai-org/noema/pull/1896) (SEC-21-1b, merge `42f76176a`) makes Trust's confirmation-request signature live, with migration `0229` | `status/SEC-20.md`; `status/SEC-21-1b.md`; `git log` of `origin/main` | SEC-20's open questions (4) and CONFLICT 1 (the frozen-diff exemption) were for the Founder; whether they were answered: **NOT VERIFIED** |
| Key management procedures | A document is cited as written by SEC-20: `docs/security/key-management.md` (in `noema` per its status file) | `status/SEC-20.md` "Pre-work" | I did not open it |
| Option C fallback, migration of [noema#94](https://github.com/Noemai-org/noema/pull/94) and [noema#90](https://github.com/Noemai-org/noema/pull/90) | Option C is in §11 of the record and is **not taken** if pgsodium stays; [noema#94](https://github.com/Noemai-org/noema/pull/94) and [noema#90](https://github.com/Noemai-org/noema/pull/90) are not read here | the record's §11 and §9 | **NOT VERIFIED** |

### The conflict that decides what GOV-28 means now

1. **DEC-2026-11-01 D1 said grants and confirmations stay HMAC-SHA-256 under REQ-SEC-005 "until before Phase 2" and that Ed25519 signs receipts, Record events and verdicts only.** The Founder decision F-5 of 22 Dec 2026 (SoT v1.18, §47.4) says **per-power Ed25519 now**, including grants and confirmations, with HMAC "removed completely". SEC-20 built that: it moved grants from HMAC to Ed25519, against D1 of the 1 Nov record. The SoT outranks a decision record only when it is itself in force. Both facts are in the sources: `DEC-2026-12-22-founder-decisions-io` carries the line "Status: **Interim.** … counts only once a non-author Founder approves and merges this pull request", and the file is on `docs` `main` today. **Whether its Status line was updated after the merge is NOT VERIFIED**; the SoT's own §47.4 paragraph reads "[DECISION, v1.18, F-5]". The SoT revision table I read shows v1.18 to v1.20 as "Interim until that record merges".
2. **F-5 also says no new pgsodium use, and `DEC-2026-12-22-founder-decisions-io` records a CONFLICT block about it.** Migration `0013` keeps in-database verification with `pgsodium.crypto_sign_verify_detached`. The record applies the safer reading: keep `0013` and the extension, add no new pgsodium use, and leave the question to the Founders (withdraw it, or keep it as defence in depth). **Nothing I read shows that the Founders answered.** DEBT-01 stays open (SoT §47.4).

### What the done_when still needs, and who must decide

| Needed | Who decides | My recommendation |
|---|---|---|
| Close OD-P-72: post C2's validation on [docs#117](https://github.com/Noemai-org/docs/pull/117) and merge the record, or tick the 6 Dec draft | Founders (a non-author Founder merges, A111) | Close it. Everything on `main` already runs on the extension; leaving the register entry open while the migrations depend on it is the unsafe state. Keep it limited to `crypto_sign_verify_detached` as the record says |
| Answer the CONFLICT of 22 Dec: keep migration `0013`'s in-database check beside the Go-side verification (alternative 1), or withdraw it (alternative 2) | Founders | Alternative 1. Alternative 2 changes the trust model of DEBT-01, DEBT-03 and DEBT-07 (the database would trust the writer) and needs a forward migration and a new CI image |
| Say that SEC-20's move of grants from HMAC to Ed25519 supersedes D1 of DEC-2026-11-01 | Founders, by committing the F-5 record as non-Interim and noting D1 as superseded for grants | Do it in the same change that accepts a PERD version, so the PERD text and D1 agree |
| Accept a PERD version that carries the signing text (v1.24 to v1.45 are proposed drafts) | Founders | I cannot say which one; the Steward should name it |
| Answer SEC-20's four open questions: the frozen-diff exemption, `KEY_ROTATED` for `trust.ed25519.N`, the HMAC connector qualification ring (`qualsig`), and the contract text | Founders, through the IO | These are the IO's to list; I did not check whether they were answered |

### What I did not do

I ran no test and read no CI check. I did not read [noema#94](https://github.com/Noemai-org/noema/pull/94), [noema#90](https://github.com/Noemai-org/noema/pull/90), `status/EXE-07.md`, [docs#117](https://github.com/Noemai-org/docs/pull/117) or `docs/security/key-management.md`. GOV-28 stays "In progress" in my reading: the design is built and on `main` (signing of Record events, receipts, verdicts, grants and confirmations), and the **approvals** its done_when names are not shown.

### Attack on this section

I tried to find a statement that could mislead: (a) the "approved" word: I wrote what each source says (a merged record, a draft, `[OPEN]`) and no more; (b) I checked the F-5 and D1 conflict in the SoT paragraph, the 22 Dec record and the SEC-20 file rather than from memory; (c) I did not claim any of the open questions was answered where I had not read an answer.

## Pre-work for the next agent (2026-12-28)
- Exact next step: the Steward reads [docs#117](https://github.com/Noemai-org/docs/pull/117) and the 22 Dec record's merge state and tells EL whether OD-P-72 and the F-5 CONFLICT are answered.
- Open questions: the five in the table above (Founders).
- Files to read first: `docs/decisions/DEC-2026-11-01-receipt-and-record-signing.md`, `docs/decisions/DEC-2026-12-22-founder-decisions-io.md`, `status/SEC-20.md`, `status/SEC-21.md`.
- Do not touch: `services/core/migrations/0013*`, `0019*`.
