# GW1 · the governed-write path, end to end (A1320; owner EL)

State: **IN PROGRESS. GW1 has NOT passed. No GW1 case has been run, and none is claimed.** Written 2026-12-15 by EL. Branch `integ/gw1` (not yet a PR).

## What this file records

1. The integration branch and what it holds (below).
2. The gap list: what the red composition tests fail on today (below). Each row is a task still owed.
3. The order of the remaining work.

## 1. integ/gw1: branches merged, in order (A941: each base PR confirmed still open at the merge)

Cut from `origin/main` at `12c291bc` (#1511 merged). Merged with `git merge`, no rebase, nothing pushed to any of these branches (A771).

| Branch (PR) | Task | Result |
|---|---|---|
| `feat/CON-10-evidence-finding-ref` (#1290) | CON-10 | merged clean |
| `refactor/EXE-17-key-subject-ref` (#1173) | EXE-17 | merged; 3 test-file conflicts resolved (kept main's side, `TransactionID` to `SubjectRef`); `compose_plansource.go`, `compose_plansource_test.go`, `execution/e2e/g2_test.go` updated for the renamed key field |
| `feat/STM-01-escalation-sla-queue` (#1386) | STM-01 | merged clean |
| `feat/STM-01-plan-key-fields` (#1391), `feat/STM-01-plan-pins-reader` (#1395) | STM-01 | merged clean |
| `feat/BEN-35-trip-rules` (#1240), `feat/BEN-40-a1057-refuse-authorised` (#1462) | BEN-35, BEN-40 | merged clean |
| `feat/CON-12-packet-answer-binding` (#1419; with #1179, #1200) | CON-12 | merged; README conflicts kept both sides |
| `feat/ENV-23-vellum-proxy` (#1320) | ENV-23 | merged; README conflict kept both sides |
| `feat/UI-07-approval-packet` (#1189) | UI-07 | merged clean (after CON-12) |
| `feat/ENV-21-fault-kinds` (#1212), `feat/ENV-21-crash-driver` (#1262) | ENV-21, EXE-15 stack | merged; README and status conflicts kept both sides |
| `feat/STM-01-watch-window-and-sweeps` (#1506; carries #1493 TRU-17 and the OUT-06 emitters) | STM-01, TRU-17, OUT-06 | merged; `compose.go`, `compose_test.go`, `wire_readiness_test.go`, `writer_versions_test.go` resolved by keeping both sides' parts; the duplicate `EnvOutcomeKeyDir` and `EnvOutcomeKeyMaxActive` consts removed from `compose_outcomewatch.go` (declared in `compose_verifier.go`); `adapters/exposure_e2e` tests moved to `WindowMS` (A1207 (10)) |

Fixes on the integration branch, test files only: `cmd/core/approval_packet_route_test.go` uses `session.RoleEndUser` (main renamed the role). `go vet ./...` is clean at the head.

**Not merged, with the reason:**

| Branch (PR) | Why |
|---|---|
| `feat/EVD-07-gwsyn-source-reader` (#1504; with #1466) | 14 files, 30 conflict hunks in the evidence reader that the G1 path composes (`evidence/portread`, `standinsource`, `candidates_api`). A semantic merge there risks G1; deferred until the gap tests show which read the Vellum targets need. Owed. |
| `feat/PCK-06-pack-v2-intent-node-v2` (#1310) | Superseded: main already carries `pack.v3` with intent nodes at `intent-node.v2` (PCK-07, A1049). Its conflicts are in the contract fixtures main has since changed. |
| `feat/PCK-08-packet-labels-manifest` (#1370) | Stale against main (`manifest.v1.json` is `manifest.v3.json` on main; five files conflict). Main already checks packet labels in packcheck; this PR adds only the manifest pin of them (A947). Owed as a pin, not needed by a case. |

Not on the path and not merged: `feat/STM-01-clarification-sse`, `feat/UND-19-*`, `feat/BEN-36-soak`, `bench/BEN-39-*`, `feat/ENV-26-vellum-read-path`, `feat/EXE-12-*`, `feat/EXE-13-*`, `feat/UI-01`, `feat/UI-02`.

## 2. The gap list (red tests, written first)

Run: `cd services/core && go test ./cmd/core -run TestEveryGovernedWrite`; `python3 -m pytest packs/tests/test_gw1_capabilities.py`.

| # | Gap | Test that fails |
|---|---|---|
| 1 | The fin pack has none of `reverse_failed_debit`, `refund_unmatched_charge`, `place_dispute_hold` (it carries only the prohibited `reverse_transaction`, `initiate_refund` and the G1 writes) | `test_the_fin_pack_has_the_three_governed_corrections_un_prohibited` |
| 2 | The acct pack's `update_contact_channel` has no outcome binding, so no Outcome request and no single outcome entity (a) and (c) | `TestEveryGovernedWriteOfTheFinAndAcctPacksIsComposable/<acct contact update>` |
| 3 | Not composed in `cmd/core`: the effect slot settlement (`execution/slotsettle`), the effect finding writer (`outcome/effectfinding`) and `outcome/effectverify`, finality and exposure in Trust (`trust/finality`, `trust/exposure`, `trust/lattice`), the approval packet (`trust/approvalpacket`) | to be written: one composition test per component, in `cmd/core` |
| 4 | Pack set per tenant for two packs in one tenant (case 9): `packset` is composed for one pack per tenant; two in one tenant is untested | to be written |
| 5 | The reference-build connector bindings for the fin commands on `mock_ledger` and `mock_switch` (acct on `mock_customer`) | to be written |
| 6 | The nine cases as committed generator cases and drivers; `bench-gw1-stack.yml` | none yet |
| 7 | CLOSED, no migration needed: `effect_slot_settle` is already granted to `outcome_rw` by migration 0059 (`GRANT EXECUTE ON FUNCTION effect_slot_settle(text, integer, text) TO outcome_rw`), which this branch carries | none |

Tests (a) to (f) of the brief are written for (a), (b), (c), (d), (e) and (f) as far as the pack data goes. (d) a connector bound with a tier high enough, and (e) revalidation reads, are checked as pack declarations only; the runtime check (a bound connector with a qualification record) is part of gap 5.

## 3. Order of the remaining work (same task, same branch)

1. Gaps 1 and 2: the fin pack v2 and the acct binding, with the §5 values as pack data only, never in code, and packcheck, the manifest pins and every golden regenerated under A752. Apply the G1 lesson to every binding (declared `subject_variable`, VERBATIM or HASHED chosen per plan param, the entity the target stores).
2. Gaps 3 and 4: the composition and its tests (gap 7 is closed: no migration).
3. Gap 5: the connector bindings and the qualification records.
4. Gap 6: the nine cases, their drivers, and the workflow.
5. Local database-backed runs where a database exists; read the rest in CI. The G1 lesson: the stack is not the debugger.

## Conflicts raised

None.

## Not done

Everything in gaps 1 to 6. No GW1 result is claimed.
