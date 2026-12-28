# services/core/execution/ledger

Date: 2026-12-06 · Status: built: Postgres ledger, grant source, binder, spend lock

## What this is for

The ledger is the one place that writes Execution's database tables and appends Execution's Record events. It implements the controller's `Ledger` and `GrantSource` ports as the `execution_rw` database role. It makes single use real: the database refuses a second spend of one grant, refuses a third dispatch of one logical write, and a spent grant can never be spent again.

## Tasks and requirements

- EXE-02 – Execution Controller E1 to E11: grant checks – tasks.csv says Done
- EXE-03 – Idempotency key exactly as PERD §27.2: "idk_v1_" + hex(SHA-256(LP(tenant_id) ‖ LP(principal_id) ‖ ... – tasks.csv says Done
- EXE-04 – Conditional writes with expected version – tasks.csv says Done
- RCV-02 – Recovery budget (2 dispatches) and escalation when spent – tasks.csv says In progress (blocked: true)
- TRU-08 – Policy publication does not void grants eagerly (Block D, D8 – tasks.csv says In progress (blocked: true)
- EXE-06 – Tenant kill switch: no grant issued and no write dispatched while on – tasks.csv says Backlog
- EXE-07 – W3: Ed25519 receipt signing in core-execution: private key outside PostgreSQL from the secret store – tasks.csv says In progress (blocked: true)
- EXE-08 – W4: database-side verification of receipts with the approved extension – tasks.csv says In progress (blocked: true)
- No separate task ID for the spend lock and the serialization retry: status note `status/EXE-RETRY-714.md` and `status/EXE-ledger-deadline-fake-clock.md`.
- PERD REQs in code: REQ-EXE-001, REQ-EXE-002, REQ-EXE-004, REQ-EXE-006, REQ-EXE-008, REQ-RCV-003, REQ-AUD-001, REQ-TRU-005. SoT: INV-03, INV-07, INV-08, EC-E06, EC-E16; PERD §27.1 E8 and E11.

## What is done

- `Spend` (E8): SERIALIZABLE; checks the grant is ISSUED, reads the kill switch, upserts the idempotency record, inserts `grant_spend`, marks the grant SPENT, appends `GRANT_SPENT` and `DISPATCH_ATTEMPTED`. A key collision raises a security event and voids the grant. It also reads the newest version of the intent under the same lock: a grant for an earlier version is not spent (REQ-INT-004, A1973).
- `Void`, `Complete` (E11: receipt, state `RECEIPTED`, outbox event `outcome.verify`; a stale-version receipt also voids the spent grant with a recovery request), `Dispatching` (the sweeper's input).
- Dispatch budget in the database: migration 0023 refuses the third spend of a key (ceiling 2 per the earlier README, rulings A3, A62, A153).
- A per-tenant advisory spend lock held on one connection, and a bounded retry on SQLSTATE 40001 (`lock.go`, `retry.go`); persistent failure is `controller.ErrSpendRetryable`.
- `binder.go` StoreBinder: reads the active policy version and the decision outcome as the tenant's Execution login; fails closed.
- Fixed public error texts (`errors.go`).
- Tests against a real PostgreSQL: 100 concurrent executes of one grant give one dispatch, crash and sweep, kill switch between E6 and E8, key collision, first-writer-wins receipts, the spend-lock suite (`spendlock_test.go`, `retry_test.go`, `errtext_test.go`, `budget_test.go`).

## What is not done

- `StoreBinder`'s intent hash (E3) and stored plan (E5) come from `IntentSource` and `PlanSource`; an unwired source is `ErrBinderNotWired`. Whether `cmd/core` plugs both is not re-checked here.
- The sweeper's age threshold (so it does not race an in-flight dispatch) is configuration and was not built per the earlier README; not re-verified.
- The setting `NOEMA_DB_SERIALIZATION_ATTEMPTS` (ruled value 3): `cmd/core/execution_side.go` builds the Ledger with `SerializationAttempts`; whether the setting is in `deploy/` is recorded in `status/EXE-RETRY-714.md` (not re-read).
- Several rulings quoted in this folder (A317 to A328, A339, A347, A348) are labelled interim in the source.

For a governed write, or any grant that names a slot key (EXE-14 slice 2, A943, A1005), `Spend` also reserves the grant's effect slot in the same transaction, after the grant is spent: `effect_slot_reserve(slot_key, capability, idempotency key as the logical key, grant, decision)` (migration 0049) and, on RESERVED with the epoch the grant signed (any other epoch is `SLOT_EPOCH_STALE`), `effect_slot_advance` to DISPATCHED for the holding grant. Any other answer (REMEDY_SLOT_TAKEN, VERIFY_BY_KEY, ALREADY_CORRECTED, SLOT_EPOCH_STALE) rolls the whole spend back and is returned as `SpendResult.SlotAnswer`; the controller answers `Outcome.SlotHeld`, the grant stays ISSUED and nothing is dispatched. The slot's Record events wait on the Record chain moving to record-event.v4. Tests: `governed_write_spend_test.go`.

The database refuses the third spend of a key: migration `0023` puts a guard on the insert into `grant_spend` that counts the key's `DISPATCH_ATTEMPTED` events in the Record (the key is the grant's tenant, correlation, capability and target; the ceiling is 2, ruling A3 and A62) and raises `NS002`. `Spend` rolls back as a whole, reports `SpendResult.BudgetSpent` and writes nothing; the controller answers `Outcome.BudgetSpent`, the grant stays ISSUED, and the database refuses it again each time. An earlier dispatch event whose key cannot be read counts against every key of its correlation, and a grant whose key cannot be read is refused. Tests: `budget_test.go`.

## Blockers and constraints

- The import rules in `execution/doc.go`: Execution may import `platform/*`, `internal/contracts`, `adapters` and `evidence`; it must never import `trust` or `outcome` internals, a model or provider client, or an adapter for a prohibited capability (INV-01, SoT §51). The CI check is `arch-lint.yml`.
- Execution carries out exactly what a grant allows, once. It has no discretion: no retry without a new grant (AGENT-08), a timeout, a 5xx or silence is `OUTCOME_UNKNOWN` (INV-07), an HTTP 200 is not an outcome (INV-04, AGENT-21), and it cannot declare success (Outcome does).
- No write without a valid, unspent, revalidated grant (INV-03, INV-17). No float anywhere in the money path (arch-lint `money-float-area`).
- `/services/core/execution/` is a protected path in `.github/CODEOWNERS` and a Tier 1 path for review (AGENTS.md section 11): SR READY, green CI, a Founder approval.
- INV-14 / AGENT-04: no industry or country term and no hard-coded pack identifier in core code. Limits, budgets and thresholds come from pack data (AGENT-16, REQ-AGT-005).
- Every method is one transaction run as the `execution_rw` role; only `execution_rw` writes `decision_grant.status`.
- Migrations are forward-only and never edited after merge (AGENTS.md section 7). Unique constraints enforce single use.

## What it needs

- A reachable PostgreSQL for the tests. The deploy step supplies per-login secrets (SEC-15, tasks.csv: Backlog, blocked true).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/controller | defines the ports | [services/core/execution/controller/README.md](../controller/README.md) |
| migrations | tables, triggers and the budget guard | [services/core/migrations](../../migrations) |
| record/chain | appends the Record events | [services/core/record/chain/README.md](../../record/chain/README.md) |
| adapters/outcome_e2e | tests it with the controller | [services/core/adapters/outcome_e2e.md](../../adapters/outcome_e2e.md) |
| trust/policystore | publication source for the binder | [services/core/trust/policystore/README.md](../../trust/policystore/README.md) |
| cmd/core | builds the Ledger | [services/core/cmd/core](../../cmd/core) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../.github/CODEOWNERS) |
| As-built map | module to REQ to SoT section | [docs/architecture.md](../../../../docs/architecture.md) |

## The agent key-list check (BEN-39 P4)

For an agent's grant (decision-grant.v2, signed: `actor_kind` AGENT, or any grant that carries a `delegation_ref`, whatever its kind says; a missing kind is never read as human, A1677), `spend` reads the tenant's agent key list through `Ledger.AgentKeys` as the last read before the commit, after the kill switch, the scoped brake, the policy read and the Record appends (OD-P-228 point 4; S4). An INVALID list, no list wired or no delegation refuses the spend; the non-Spent result rolls the whole transaction back, so the grant stays ISSUED. A grant with neither (a human or service grant, v1 or v2) never reads the list and keeps its path unchanged. A file read cannot join the serialisable snapshot: a key removed between this read and the commit is not seen by that one spend (D13's residual window); the principal brake is the atomic layer. The check appends nothing inside the spend transaction (it holds the Record's chain head); after the transaction ends, `Spend` calls the key list's `Settle`, when it has one, to record the transition outside it (A1674, SR B1). `record` writes a SecurityKind that only record-event.v6 lists (CREDENTIAL_REVOKED, DELEGATION_INVALID, PROPOSAL_REPLAYED) at major 6.

## How to run its tests

From `services/core/`: `go test -race ./execution/ledger/...` (the command in the earlier `execution/README.md`; the Makefile `test` target runs `cd services/core && go test ./...`, and `core.yml` runs the packages sharded with `-race`). Tests that need PostgreSQL build a throwaway database through `internal/testpg`; they need a reachable PostgreSQL server. 

## Sources and gaps

- Read: the earlier README (long, condensed here; the spend-lock design is in `lock.go` and `retry.go` comments and `status/EXE-RETRY-714.md`), `doc.go`, file and test lists, importers.
- Not recorded: the current state of the sweeper threshold and the deploy setting.
