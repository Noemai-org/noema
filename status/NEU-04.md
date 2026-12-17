# NEU-04 · core vocabulary: compensation, item and counterparty words on the files noema#1516 does not touch

Date: 2026-12-17 · Owner: C2 (rulings A1385, A1398) · Status: the renames that change no stored value are done; the stored values, the pinned digests and the held file are not (below)

This file records what was done and what was not. It defines no requirement, contract or decision. The inventory it builds on is `status/NEU-01.md` (noema#1518).

## Done

| Where | Change |
|---|---|
| `services/core/execution/controller/precedence.go` and its test | `FactReversal`, `ReversalReader`, `Reversed`, `Reversals`, `AllowedAfterReversal` are now `FactCompensation`, `CompensationReader`, `Compensated`, `Compensations`, `AllowedAfterCompensation`. Nothing else uses them. The prose says compensation. 16 findings → 1 (the stored value, below); the test file 20 → 0. |
| `services/core/trust/reconcile/freeze_row.go`, `orchestrator/portadapters/trust/freeze_row.go` and their tests | `CauseReversal` → `CauseCompensation`, `NewReversalFreeze` → `NewCompensationFreeze`, test names and comments. The cause's stored value `REVERSAL` is unchanged. No file in noema#1516's diff uses either name. |
| `cmd/ops/freezes.go`, `cmd/ops/opslistener/listener.go` | Comments say "a compensation freeze". |
| `trust/reconcile/reconcile.go`, `mapping/lists.go`, `mapping/mapping.go` | Comment examples: an item, an option, a pending completion, "the pack's own conflict condition". |
| `evidence/injection/pack.go` | "a counterparty name". |
| Five freeze and intake test files | The synthetic target and rule-set ids of the fixtures use the `sim.` prefix, not `fin.` (opaque strings; the freeze code reads no prefix). |
| `tools/ci/neutrality_baseline.json` | Lowered from 4,249 findings in 559 files (main) to 4,140 findings in 552 files. |

Tests run locally with the pgsodium shim (not committed): `./trust/...`, `./orchestrator/...`, `./cmd/...`, `./execution/...` of the core module. The guard and its own test pass.

## Not done, and why

| What | Files | Why |
|---|---|---|
| Stored value `"reversal_observed"` (the changed fact the Record already holds in `changed_fact`) | `execution/controller/precedence.go` (1 finding); asserted in `tools/contracts/test_rec20_record_event_v45.py`, named in `contracts/README.md` | Changing it changes the Record's content and a contract test. It needs a decision record and AGENT-15 steps. **Decision needed (Q17):** keep the value, or rename it with a migration note. |
| Stored cause value `REVERSAL` (freeze rows, `freeze_row.go` in both packages, the freeze tests) | 7 files, 12 `REVERSAL` findings and one lowercase `"reversal"` negative case | A stored value (`freeze_row` payload `cause`). Same decision as Q17. |
| The role value `customer` | `edge/session/session.go`, `edge/edge_test.go`, `edge/session/{principal_fields,principaltype,session}_test.go`, `orchestrator/investigations/*_test.go`, `orchestrator/recovery/*_test.go`, `orchestrator/lapse/pgread/pgread_test.go`, `orchestrator/portadapters/recoverypg/reader_test.go`, `orchestrator/session_role_test.go` | A stored and wire value (token roles claim, migration 0036). A1072 D6 renames it to `end_user`; that is a migration and a token change, not a vocabulary edit. No file renamed or edited. |
| Pinned digests that name `debit`, `credit`, `payment`, `ledger`, `NGN` | `evidence/snapshot/content_hash.go`, `content_hash_test.go`, `facts_digest.go`, `facts_digest_test.go` | Each pinned digest is the hash of its inputs. Renaming an input changes the digest and the pin; AGENTS §8 forbids editing an assertion to go green, and A752 allows regeneration for one named pull request only. **Decision needed (Q18):** may these four files regenerate their pins with neutral entity names? |
| `trust/intake/steps_t10_t12.go` | 5 findings | In noema#1516's diff. Held until GW1 merges. |
| `adapters/fin.go`, `fin_test.go`, and `EntryReversal`, `SettlementReversalPending` | outside NEU-04 | Held (noema#1516). |

## Questions

- **Q17.** Keep the stored values `reversal_observed` (changed fact) and `REVERSAL` (freeze cause) as pack-neutral stored words with a documented exemption, or rename them with a version bump and migration note (AGENT-15)? Until decided they stay and stay in the baseline.
- **Q18.** Regenerate the four snapshot digest pins with neutral entity names, in one PR that changes identifiers only (the A752 pattern)?

## Pre-work for the next agent

- Exact next step: Q17 and Q18 decided; then the rename of the stored values (with migration) and the digest pins.
- Files to read first: `status/NEU-01.md` sections 5 and 8, `contracts/README.md` (the `changed_fact` note).
- Do not touch: the files in noema#1516's diff; `adapters/fin.go` and `fin_test.go`.

## Rulings A1413 and A1414 (relayed by the Architect, 17 Dec 2026; not yet committed)

- Q17 (A1413): the stored `REVERSAL`, `reversal_observed` and the stored role `customer` stay. They stay in the baseline as N entries marked "stored"; no rename and no migration. The Steward lists an [OPEN] entry next to DEBT-73.
- Q18 (A1414): the four snapshot digest files regenerate their pins in one pull request, identifiers only (A752), with the production hash code unchanged and an independent script that first reproduces the old pins. Done in noema#1527 (`status/NEU-04b.md`): 4,249 to 4,235 findings.

