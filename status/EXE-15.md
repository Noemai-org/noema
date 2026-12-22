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

# Session 2026-12-09 WAT · EXE-15 (C2 as co-author under A1021; EL owns): the slice A1046 un-held, qualification wired into the composed core

## Session summary
- What changed (PR noema#1166): the connector tier gate in the Controller (bind E5 and revalidation E7), the reader of the latest signed qualification row, the ops route that signs and stores a record, and the core and deploy wiring. Plan-step fields `ConnectorRef`, `ConnectorCommand` and `MinConnectorTier` on `controller.PlanStep` and a `Qualifier` port; `execution/controller/tiergate.go`; `execution/connector.Check` (a signed record's own consistency, applied before the tier is read); `execution/connector/qualstore.Reader` (latest row for tenant, connector and command, read as the tenant's execution login, verified through `connector.FromSigned`; an unsigned, forged or invalid latest row is no qualification and never falls back to an older row); `cmd/ops` `POST` route for qualifications over the admin Caller (operator certificate) calling `connector_qualification_provision(bytea)`; `cmd/core` loads the key ring from `NOEMA_QUALIFICATION_KEY_DIR` and `NOEMA_QUALIFICATION_KEY_MAX_ACTIVE` (no default) and passes a per-tenant Reader to the Controller; `deploy/compose` bench values (SYNTHETIC) for the settings, one local secret `core_qualification_hmac_1`, netcheck pins and mutation cases.
- Why: Founder ruling A1046 (un-holds the slice), A1024 (key ring and settings), A1040 and A1041 (signature bytes; an attestation's expiry shortens the record's expiry), REQ-EXE-010, REQ-OPS-006, INV-03, INV-33, INV-34, AGENT-08, AGENT-16.
- Behaviour: a write after a recorded approval needs tier B or better, any other write needs tier A, and either must meet the descriptor's `min_connector_tier` (a floor). A shortfall voids the grant: `BINDING_MISMATCH` at bind, `STATE_CHANGED` with `REVALIDATION_FAILED` `connector_tier:<reason>` at E7, a recovery request to Trust, nothing dispatched, the verdict in `Outcome.Connector`. A qualification that cannot be read voids at E7 (`REVALIDATION_UNAVAILABLE`) and stops bind with nothing spent. A governed step with no connector, command, minimum tier or Qualifier is refused at bind.
- Risks, and how they are contained: P0 path (Execution, deploy, keys). `cmd/core` imports no adapter (A949); the signer is imported only by `cmd/ops` (boundary test, three allowlist lines added for `bench-stack.yml`, `secrets_local.sh` and `netcheck/profiles.py`, flagged for the Security Reviewer: the bench core needs the verifying half's settings and the brief puts bench values in the bench stack). The signing half stays out of the core and the bench runner. No threshold, TTL or budget was changed; the settings have no code default.
- Tests added (IDs in each test's comment): `execution/connector/check_test.go`, `qualstore/reader_test.go` and `reader_db_test.go`, `execution/controller/tier_gate_test.go`, `sim_world_test.go`, `governed_write_slot_test.go`, `cmd/ops/opslistener/qualifications_test.go`, `cmd/ops/qualifications_test.go`, `cmd/core/compose_qualkeys_test.go`, `compose_writepath_test.go`, `execution_side_test.go`, `compose_plansource_test.go`, `deploy/compose/test_secrets_local.sh`, netcheck mutation cases.
- Regression cases added: a revived grant after a void replays and never dispatches; a later row that does not verify does not fall back to an older one; an offset-form timestamp and a duplicated attestation are refused by `Check`.
- Local red: the red commit does not compile before the green (`connector.Check`, `controller.Controller.Quals`, `opslistener.Config.Qualifications`, `qualificationProvisioner` undefined). Environment: pgsodium is missing locally, so the Record-append tests of `cmd/core`, the control plane and the DB tests run in CI only; `deploy/compose/core-keys/test_init.py` has 3 failures identical on the baseline (running as root).
- Debt entries: none new. Conflicts raised: none.

## Open decisions (named, not guessed)
- Who signs production qualification records and how an operator obtains the signing key outside the bench (A1024 sets the key ring; the operator procedure is a runbook, not written because the command exists only in this PR).
- The chain writer is on record-event.v3, so it refuses `CONNECTOR_QUALIFIED` and `WORK_ORDER_ISSUED`: the Record events for qualification and work orders are not appended by this slice (no event type is invented here).

## Pre-work for the next agent
- Exact next step: a record-event version that carries `CONNECTOR_QUALIFIED` (Architect), then append it in the provision path; runbook for the ops command once merged.
- Files to read first: `execution/controller/tiergate.go`, `execution/connector/qualstore/reader.go`, `cmd/ops/qualifications.go`, `cmd/core/compose_writepath.go`.
- Do not touch: the signed form (A1040), migration 0050 (merged order), the contract copies.
