# EXE-15 · connector runtime and tier gate

State: In progress (started Fri 4 Dec 2026 on Founder order A859, which starts every task now; the merge order still holds).

# Session 2026-12-04 WAT · EXE-15

## Session summary
- What changed: this status card, the plan of the task in the form AGENTS §3 step 6 asks for. No code in this commit.
- Why: A859 (start every task now, build against the contract or pack field as the plan specifies it, stack on the branch that holds an input).
- Risks, and how they are contained: documents only in this commit; the PR is a draft; it merges after its blockers below.
- Tests added: none yet. Regression cases: none. Debt entries: none. Conflicts raised: none.

## Plan (the allowlist, the tests first, the faults, the Record events)
- Files: `services/core/migrations/0050_connector_qualification.sql` (Tier 1 migration, number taken here), `services/core/execution/connector/**` (new package), `services/core/execution/controller` (bind and E7 tier check only).
- Tests first (seen failing before the code): a tier-A write does not dispatch through a connector qualified lower for that command; an expired or missing qualification is a shortfall (`CONNECTOR_TIER_INSUFFICIENT`, a CONFIRM or a hand-off, never a write); a tier-C command issues a work order and the outcome is verified independently; the tier is read from the signed qualification record, never from a request or a model.
- Faults: a planted command that fails qualification; an expired record; a qualification record signed by the wrong key.
- Record events asserted: `CONNECTOR_QUALIFIED`, `WORK_ORDER_ISSUED`, the tier-shortfall refusal.
- Requirement IDs: REQ-EXE-010, REQ-OPS-006; SoT: INV-33, INV-34, INV-03, AGENT-08.

## Blocker and input
- CON-11 (IL, Mon 7 Dec): `action-connector.v1` and `qualification-record.v2`; this branch builds against `qualification-record.v1` and merges CON-11 in when it lands.

## Pre-work for the next agent
- Exact next step: write the red tests above against the contract or pack field as the plan specifies it, push the red alone, and push the green 20 minutes later (A770).
- Open questions (owner): any contract member the plan row does not specify is an [OPEN] entry before it is built (AGENT-02).
- Files to read first: the PERD REQ blocks REQ-EXE-010, REQ-OPS-006; the plan row of EXE-15 in `docs/poc/execution/tasks.csv` in the docs repository.
- Do not touch: code the G1 path composes, before G1 passes (merge order, A849, A859).

# Session 2026-12-08 WAT · EXE-15 (C2, co-author under A1021; EL owns)

## Session summary
- What changed (PR https://github.com/Noemai-org/noema/pull/1166): main merged in (a merge, no rebase): contracts, generated code and the migration chain are main's, this PR's files kept, `contracts/INVENTORY.md` taken from main (this branch's copy had the three CON-11 rows in the wrong table); regenerated with `generate.py --write` and `shape_refusals.py --write`, which changed nothing (the only conflict was the migrations README, resolved by hand: both paragraphs kept). Then A1024: the new package `execution/connector/qualsig` (`Verifier`: key ring and `Verify`, no way to sign), `qualsig/sign` (`Signer.Sign`, `Signer.Seal`; only `cmd/ops` may import it), `qualsig/internal/ring` (key files, message); `connector.FromSigned` (reads the stored bytes, verifies the signature, then `FromRecord`); migration 0050 edited in place (unmerged): the table stores the signed record bytes (`record`) and their hash (`record_sha256`), the five columns are derived from the bytes and a BEFORE INSERT trigger checks each on every insert, and the one way in is `connector_qualification_provision(record bytea)`, SECURITY DEFINER owned by `record_append`, EXECUTE for `record_emitter`, refused inside unless the login is a tenant's admin emitter login.
- Why: ruling A1024 (DEC-2026-12-08-architect-rulings-a1021-a1033) and SR's hold at 7bf0c104 (the columns were not tied to the stored record; no login or function could insert, and the migrating role is not a superuser, A920). SR's earlier note: say where the caller verifies the signature (it is `connector.FromSigned`) and test an unsigned or forged record and a valid record of another command (done).
- Also fixed in 0050: the column patterns for `connector_id` and `command` were stricter than the contract's (a connector id with a hyphen, such as the fixtures' `ledger-a`, was refused); they are the contract's now, and a test stores every valid contract fixture.
- Risks, and how they are contained: the key ring has no default (missing setting means nothing loads or signs); the bench runner and the model service never name the key settings (a test scans every tree outside `services/core`, `docs` and `status`); the signer is not imported anywhere yet (the ops route is later, after G1). The database holds no key, so it cannot verify the signature: the caller does, before it reads the tier.
- Tests added (REQ, INV, A IDs in each test's comment): `execution/connector/qualsig/sign/sign_test.go` (label, HMAC recomputed independently, forged and unsigned refused, rotation, no default, key-file refusals), `execution/connector/qualsig/boundary_test.go` (importers of the signer, no `Sign*` in the verifying half, no file outside the core names the key settings), `execution/connector/signed_test.go` (FromSigned: unsigned, forged, another connector or command), `platform/db/connector_qualification_test.go` (five column-tie refusals, hash, non-JSON bytes, every contract fixture, definer function as the admin emitter login, other emitters and powers refused, no direct insert, non-superuser migration login).
- Regression cases added: the refusal of a row that claims tier A over a record that says C is the first of the column-tie tests.
- Debt entries: none filed. Noted for the owner: the key-file reader is repeated a third time (Execution may not import Trust); a shared reader in `platform` is a refactor of its own.
- Conflicts raised: none. Points for the Architect are in the PR body.

## Pre-work for the next agent
- Exact next step: the ops route that loads `sign.FromEnv` and calls `Seal` and `connector_qualification_provision` (cmd/ops, after G1), and the core's start-up that loads `qualsig.FromEnv`; the reader of the latest row that calls `connector.FromSigned` (EL, with the composed core).
- Open questions (owner): whether the migrating role should also provision (it holds no path in now); the name of the admin role (read as the tenant's admin emitter login, A699 and migration 0042).
- Files to read first: migration 0050, `execution/connector/qualsig/README.md`, `platform/db/connector_qualification_test.go`.
- Do not touch: the contract copies (main's `connector-qualification-record.v1`), the generated code.

# Session 2026-12-09 WAT · EXE-15 (C2 as co-author under A1021; EL owns): A1040, the signature bytes

## Session summary
- What changed (PR noema#1166): red `b27804d2` (the independent recomputation in `TestTheSignatureIsHMACSHA256OverTheLabelAZeroByteAndTheCanonicalRecord` omits the whole `sig` member; it failed locally: `signature = e93f8010..., want 9a607418...`); the green makes `ring.Message(rec)` delete `sig` from the canonical form (it kept `sig.key_id` before) and drops the key-id argument from `Message`, `Sign` and `Verify`. The stored bytes (`Seal`) still include `sig`.
- Why: A1040: "#1166: the signature covers the RFC 8785 form without `sig`. The stored bytes include `sig`." The key that signed is named by `sig.key_id`, outside the signed bytes: naming another active key only makes the check fail (`TestARecordSignedUnderAnotherKeyOrARetiredKeyIsRefused`).
- Risks, and how they are contained: P0 path; nothing loads the ring yet, so no stored record exists under the old bytes. The one assertion A1040 changes is the expected message in the signature test (disclosed in the red commit); the forgery, key-rotation and Seal tests are untouched and pass.
- Tests added: none new; one expectation changed on A1040's ruling. Regression cases: `qualsig/sign/sign_test.go`. Debt entries: DEBT-72 (docs#310), the key-reader copy (A1040). Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the ops route that calls `Seal` and the provision function, and the start-up wiring (after G1).
- Do not touch: the signed form again without a ruling (it also fixes the stored `record` bytes' meaning in migration 0050).
