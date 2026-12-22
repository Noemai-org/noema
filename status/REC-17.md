# REC-17: the emitter registry migration

State: in review (draft noema#1236). Do not merge before G1. Needs EL's independent read (A906), SR and one Founder. EL's read is not recorded yet.

# Session 2026-12-05 23:00 WAT · REC-17

## Session summary
- What changed (PR links): noema#1236. `0056_emitter_registry.sql` (number: A902): table `emitter_registry`; `noema_sig.signing_identity` and `provision_emitter_login` read it instead of the lists in their bodies; foreign key from `tenant_login.emitter`.
- Why: REQ-AUD-008 (the emitter becomes a registry).
- Risks, and how they are contained: adding an emitter is now an INSERT by the migration role, not a reviewed migration (for SR and EL). A later-applied migration that restated a list in either function would undo the registry: migrations merge in ascending order (A113), and the drift test compares the seeded rows with `actors.json` and the test signers.
- Tests added (REQ, INV, US or EC IDs): `platform/db/emitter_registry_test.go` (REQ-AUD-008, REQ-AUD-001, REQ-AUD-006; INV-11). `tenant_isolation_test.go`: one entry added to the reviewed list of tables with no `tenant_id` (`emitter_registry`), for EL and SR to check.
- Regression cases added: none (no bug).
- Debt entries: none.
- Conflicts raised: merge timing, "after G1" against A882 (in the PR). The safer reading (wait) applies.

## Pre-work for the next agent
- Exact next step: EL's independent read. If noema#1168 (0051) merges first, merge main into this branch and add its emitter as a row.
- Open questions (owner): keep or drop the seven `mock-*` names, unsigned today (Architect, EL; decide before merge, rows are append-only); a registry with no `tenant_id` (EL); `adapter-<name>` in the contract and `actors.json` (CON-10 owner).
- Files to read first: `services/core/migrations/0056_emitter_registry.sql`, `0046_core_explainer_emitter.sql`, `0019_record_event_signature.sql`.
- Do not touch: migrations already merged.

## Evidence and limits
- Local runs: PostgreSQL 17 without pgsodium. The pgsodium image could not be built here (the container did not trust the package mirror's certificate; verification was not switched off). Append paths were run on a separate throwaway server whose `pgsodium.crypto_sign_verify_detached` is a stub that returns true: it shows the wiring, not any signature check. Signature evidence is CI's.

- Local green on that stub server: the new tests and the existing emitter tests pass. Full `platform/db` and `record/chain` there fail only where a forged or unverifiable signature must be refused (the stub accepts it), plus one real finding since fixed (`emitter_registry` on the reviewed list of tables with no `tenant_id`). Four hand mutants of 0056 killed (no foreign key; signing ignores the flag; trigger not ENABLE ALWAYS; no power refusal).
- CI on the red head 2cfabc09: the test shards were cancelled by the next push, so the red was not observed there; `arch-lint` failed on a term in the new test file, fixed after. gitleaks was not run locally (not installed).

## Messages
No message sent to or accepted from another session about this task, other than the task given to V.

# Session 2026-12-06 · REC-17 (A928)

## Session summary
- What changed: the seven `mock-*` names are no longer seeded in `emitter_registry` (A928; A876: a target never writes into Noema's Record). A login cannot be bound to them; the registry holds ten emitters. `record/chain/actors.json` and the event contract are unchanged and still list the mock names (the registry test compares the core's set less the mocks). The append-only test now targets `model-service`.
- Why: A928.
- Risks: a deployment that had bound a login to a mock name aborts the migration (the foreign key fails closed); none is known on this branch.
- Tests added: `TestNoMockIsAnEmitter`; the preservation, registry and drift tests exclude the mocks. Not run locally (the DB tests need pgsodium, absent here); `go vet` is clean. CI runs them.
- Regression cases added: those tests. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: EL's independent read; merge only after G1.
- Open questions (EL): a registry with no `tenant_id`. The mock question is closed by A928.
- Files to read first: `services/core/migrations/0056_emitter_registry.sql`.
- Do not touch: migrations already merged.

# Session 2026-12-07 · REC-17 (A952, A920, A951)

## Session summary
- What changed: the seven `mock-*` rows are out of `actors.json` `emitters` (A928, OD-P-73). `record-event.v3` still lists the names, so they are in a new `contract_only` list: the contract set includes them, the core and the database refuse them, and the contract is not changed. 0056 states the privileges of `provision_emitter_login` (revoked from PUBLIC, granted to `noema_migrator`). New tests: the grants, a tenant login cannot execute it, and 0056 applied and used by a non-superuser migration login.
- Tests: not run locally (A961: CI is the runner). `go vet` clean. Red commit `684edb3e` on noema#1332 (RED CHECK ONLY).
- Risks: `contract_only` is a new key of `actors.json`; removing the names from the contract itself is a contract change nobody has asked for.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read CI on the green head; post the red run's link on noema#1236 and close noema#1332; then SR and EL read. Merge only after G1.
