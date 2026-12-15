# GW1 · the governed-write path, end to end (A1320; owner EL)

State: **IN PROGRESS. GW1 has NOT passed. No GW1 case has been run, and none is claimed. Step 2 (packs) is done locally.** Written 2026-12-15 by EL. Branch `integ/gw1` (not yet a PR).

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

## 2a. Progress at 2026-12-15 (A1321 step 2: packs; local checks only, no CI read yet)

Merged since section 1: `feat/ENV-26-vellum-read-path` (#1273, ENV-26), clean, neutrality guard clean. EVD-07 (#1466, #1504), PCK-06 (#1310) and PCK-08 (#1370) stay unmerged by ruling (A1321).

Done and green locally (gap tests 1 and 2):

- fin pack: three governed capabilities (`reverse_failed_debit`, `refund_unmatched_charge`, `place_dispute_hold`), their intent nodes, trust profiles, outcome definitions (a count of one effect on the correction, refund or hold), outcome bindings (`subject_variable`, retry safety QUERYABLE_BY_KEY), PERMIT rules, packet labels, input schemas under `packs/fintech/schemas/` (a pack's `packs/schemas` folder is scanned by the neutrality guard), templates. The pack version stays 1.0.0 and the policy version 3.1, as the G1 changes left them (many fixtures name `fin@1.0.0`); the manifest pins moved.
- fin recon rules version 3: rule R8 reaches REJECTED_CONFIRMED only from an explicit `failed_debit` NOT_POSTED fact with a FAILED switch and no credit, settlement or reversal pending (INV-19: never from an empty list). Mapping version 5 adds that row. `tools/packcheck` gains `check_effect_lattice`.
- `packs/fintech/limits/effect_lattice.json` (kind `limits`, pinned): the twelve classifications onto the nine core states, with finality. Placed as a `limits` file because no pack field names it yet (REQ-TRU-013: provisional). Ready-to-paste [OPEN] below.
- governed limits from DEC-2026-12-04-founder-wedge-governed-writes §5 are read from the shipped file by `finality.ParseLimits`; the parser's member names now match the shipped file's, with a test over the real file. No §5 value changed.
- acct pack: outcome binding for `update_contact_channel`.
- `packdoc.DecodeGoverned` (opt-in; `Decode` still refuses governed packs) carries a governed pack's view and the ids of its governed capabilities; `trustpack.Pack.GovernedCapabilities` and `IsGovernedWrite` expose them; `trustpack.LoadPack`, `execution/registry.Load` and `cmd/core` read governed packs through it, and the router in `compose_packroute.go` now gives a governed pack a `trustpack.Pack` (it gave none, so Trust refused every governed pack). A governed capability's non-equality revalidation read is carried as an equality in that view (the safer reading); the declaration stays in `DescriptorsV3`. `resource_kinds` joined the members of the v3 view that are read from the pack's own bytes (the acct pack carries it). `NewCapabilitiesWithoutGraph` serves a pack that names no graph (acct).
- Gap 7 of the earlier list (settle grant) stays closed.

Tests changed whose premise moved (each reads the real pack): `registry_test.go` (15 allowed capabilities), `packdoc_test.go`, `compose_packroute*_test.go` (acct now carries a trust pack; a new test keeps the "pack of another version has none" case), `compose_plansource_wire_test.go`, `corpus/reconcile_test.go` (R8 produces REJECTED_CONFIRMED: the test itself says to update it), mapping tests (version 5; the first source gains a row). `evidence_db_test.go`: the golden content hash is regenerated by the test's own run because the mapping gained a row (A752 allows identifiers only; here a fact row is added): **the independent Python re-derivation is not redone: debt**.

Not run locally (the database lacks `pgsodium`; CI reads them first): every test of `cmd/core` and `platform/db` that needs the Record, approval packet route tests, `cmd/policypublish`, `cmd/record-verify`, `evidence/layer`, `evidence/injection`, recovery tests, `exposure_e2e` `WindowMS` tests, `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap` (fails at the merged heads too: `NOEMA_OUTCOME_WATCH_SWEEP_MS` unset in its settings, an interplay of merged #1506; to be fixed in this PR).

## 2b. Gap list after A1321 (renumbered)

| # | Gap | State |
|---|---|---|
| 1 | fin pack v2 | CLOSED locally |
| 2 | acct outcome binding | CLOSED locally |
| 3 | Composition in `cmd/core`: effect slot, effect finding writer, finality and exposure (the lattice file and `ParseLimits`), approval packet, settlement on ACHIEVED | open |
| 4 | Pack set per tenant, two packs in one tenant (case 9) | open (the router now routes both) |
| 5 | Reference-build connector bindings: `mock_ledger`, `mock_switch`, `mock_customer`; tier gate | open |
| 6 | The nine cases, drivers and `bench-gw1-stack.yml` | open |
| 7 | Bench-only load route on the four mocks (the derived record set); the runtime listener refuses it | open |
| 8 | Verification of a correction: `find_effect` on the read credential (FOUND, ABSENT_AUTHORITATIVE, NOT_YET_KNOWN; INV-37, INV-38, A853), not the ledger read; and a ledger read over the mock records, with `NOT_POSTED` in `adapters.PostingStatus` | open |

Findings to settle (each with a default, none expanding scope):

- Case 5 has live variants for "envelope full" only: the lattice maps no classification to ABSENT with undeclared finality or to REVOCABLE_WITHIN. The envelope is always declared for fin. The other two variants are driven in the Trust unit tests of `trust/finality` and are not reachable on a live classification of this pack.
- Utterance-to-intent understanding for the three new intent nodes has no recorded replay (G1 used recordings). The entry path of GW1 cases is open.

Ready-to-paste [OPEN] (the `docs` repository is the Steward's):

- [OPEN] The effect-lattice table has no pack field. Default: `packs/fintech/limits/effect_lattice.json` (a pinned `limits` file). Evidence that invalidates it: a pack contract that names a lattice member.
- [OPEN] Rule R8 (REJECTED_CONFIRMED) and OD-P-52..56: R8 is the one rule that reaches REJECTED_CONFIRMED, from an explicit never-posted entry. Default as built.

## 3. Order of the remaining work (same task, same branch)

1. Gaps 1 and 2: the fin pack v2 and the acct binding, with the §5 values as pack data only, never in code, and packcheck, the manifest pins and every golden regenerated under A752. Apply the G1 lesson to every binding (declared `subject_variable`, VERBATIM or HASHED chosen per plan param, the entity the target stores).
2. Gaps 3 and 4: the composition and its tests (gap 7 is closed: no migration).
3. Gap 5: the connector bindings and the qualification records.
4. Gap 6: the nine cases, their drivers, and the workflow.
5. Local database-backed runs where a database exists; read the rest in CI. The G1 lesson: the stack is not the debugger.

## Conflicts raised

None.

## Not done

Gaps 3 to 8 (section 2b). No GW1 result is claimed.

## 2c. Progress at 2026-12-15 evening (EL; commits 781bfb42c, 9249678dd, fcb3c2642, 2e6b06950, 4ccdf10f4)

Local DB tests now run (pgsodium built and installed under the Founder's one-command permission; `go test ./...` in `services/core` was run in full).

**Integration breakages that the stack carried before any GW1 code, fixed here (all test or fixture side, no assertion weakened):**
- #1511 (merged) made the stand-in serve transaction references without their kind (A1248); ENV-26's `benchmark/fixtures/vellum.py` still keyed on the full reference (4 `test_vellum` failures, KeyError). `vellum.derive` now keys on the tail; the parity golden `services/core/adapters/fineract/read/testdata/parity.json` is regenerated from the code; the Go parity test compares the two read paths with the kind taken off the adapter's refs. Fineract itself is out of GW1; this only keeps the merged test green.
- Migration 0067 (OUT-06, A1217) requires a `DISPATCH_ATTEMPTED` of the remedy's grant on the Record before a watch opens; `adapters/exposure_e2e` never wrote one (every A1138/A1147a/A1129 test failed at "open the watch", SQLSTATE 23000). The world now appends it (core-execution) in `remedy()`, and `chainIs` asserts those events first and returns the rest.
- `approval_packet_route_test.go`: my own neutrality rewording had left the label set and the fixture packet on different words; the test now sets the packet's capability and reason to the neutral ones.

**Tests that follow the packs (no change of expectation):** the ledger source now gives two rows (mapping v5); `evidence/reconciler` tests assert the first row as before and that any further row is UNKNOWN with no field; recon rules are version 3; the three governed outcomes' evaluation cases are data in `outcome/predicate/testdata/governed_outcomes.json`; `benchmark/policies/fintech_v1_policy_3_2.json` carries the production policy (3.2 version) and its test compares the rule count to the pack's; `benchmark/scoring/test_registry.py` expects the seven allowed writes.

**Red by design until step 5 (not weakened):** `benchmark.generator.test_coverage` and the two `test_reproduce` tests fail on "CAP: fin.cap.reverse_failed_debit / refund_unmatched_charge / place_dispute_hold is not covered by any case". They go green when the nine cases are generated.

**Red and owed (step 3, found by the full local run):** `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap` fails on "outcome watch: NOEMA_OUTCOME_WATCH_SWEEP_MS missing" (STM-01, #1506 leaves the Outcome watch unbuilt and /readyz names it; A1191 names no value for the sweep period, the writer's rollback timeout, the per-tenant sweep deadline or the page limit). Composing the watch needs those four settings; none has a default and none is in the section 5 values. [OPEN] ready to paste below.

**Still not started (steps 3 to 7):** finality and exposure in Trust T10/T11/T13/T15, the effect slot caller and settlement, effect finding writer and `effectverify`, the approval packet at CONFIRM, the per-tenant two-pack set, the bench-only load route, connector bindings and tier gate for `mock_ledger`/`mock_switch`/`mock_customer`, the nine cases and drivers, `bench-gw1-stack.yml`.

**Blocked by a ruling, not by work:** `core-frozen-diff` fails on this PR by design (A1053, A1169). `tools/ci/core_frozen_exemptions.json` lists #1185, #1292, #1464, #1466, #1467 and #1511 with a ruling each; #1516 has none. An exemption needs an Architect ruling number; I have not added one.

### [OPEN] ready to paste (docs repository is the Steward's)
- OD-GW1-WATCH-SETTINGS: the Outcome watch's four operational settings have no value: sweep period (`NOEMA_OUTCOME_WATCH_SWEEP_MS`), the post-remedy writer's rollback timeout, the per-tenant sweep deadline, the sweep page limit. Smallest safe default: bench-only values in `deploy/compose` for the SYNTHETIC bench profile, none in code, none in a pack. Evidence that would invalidate it: a watch that closes late or a sweep that starves another tenant in the GW1 soak.
- OD-GW1-EXEMPT: #1516 (integ/gw1) needs a `core_frozen_exemptions.json` entry by ruling (reason: the governed packs, the core code that reads them, and the connector bindings depend on each other; A1320 forbids slicing).

## 2d. STOP at 2026-12-15 (EL; head bbdc7a653 plus this note): an A1312 item, no value chosen

CI at `bbdc7a653` (read, not assumed): the only failures are `core-frozen-diff` (needs a ruling number for an exemption of #1516; none given), the three benchmark coverage tests (go green with the step-5 cases) and `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap` ("outcome watch: NOEMA_OUTCOME_WATCH_SWEEP_MS missing").

Why step 3 stops: composing the Outcome watch (a correction's post-remedy watch, the effect slot settlement on ACHIEVED and the late-arrival close) needs four values that no ruling names: the sweep period, the writer's rollback timeout, the per-tenant sweeper deadline and the SweepDue page limit (A1191 names none). Each is a time or a budget; choosing one is a budget decision, which AGENT-16 and A1257b reserve (the section 5 values do not cover them). I chose none. Also open, each needing a decision and not wiring: the derivation-graph evaluator behind the approval packet total (trust/approvalpacket README: "a point for the Architect"), the packet in the confirmation binding hash (a ninth bound value), the action graphs and plan-time magnitude for the three governed intents (no ID names the source of `amount_minor`), and the entry path for the three intents (no recordings).

Decisions asked: (1) the four Outcome watch settings, as values with an owner; (2) the `core-frozen-diff` exemption of #1516, with its ruling number; (3) the source of the remedy magnitude and the derivation graph; (4) the entry path for the three intents.


## 2e. A1322 to A1324 received (EL, 2026-12-15)

- A1322: `tools/ci/core_frozen_exemptions.json` carries `"1516": A1322`. The check reads the exemptions of the BASE branch (A1169), so the entry takes effect on #1516 when it is on `main`; the check's logic is unchanged. The 106 files are listed in the PR body (final list at the last head).
- A1323: the Outcome watch is composed (`cmd/core/compose_outcomewatch.go`): seven required settings, no default; the four values below are bench-only in `deploy/compose/bench-stack.yml` and pinned by netcheck; none in code or a pack. **NON-CANONICAL (bench values, SYNTHETIC).**
  - [OPEN] OD-GW1-WATCH-SETTINGS: sweep period `NOEMA_OUTCOME_WATCH_SWEEP_MS` 5000; per-tenant sweep deadline `NOEMA_OUTCOME_WATCH_SWEEP_TIMEOUT_MS` 5000; writer rollback timeout `NOEMA_OUTCOME_WATCH_ROLLBACK_TIMEOUT_MS` 30000; page limit `NOEMA_OUTCOME_WATCH_PAGE_LIMIT` 100 (A1323). Evidence that would invalidate them: a watch that closes late or a sweep that starves a tenant in the GW1 soak.
- A1324: `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap` now passes locally (the watch is built from the bench settings and /readyz names no gap); `cmd/core` approval packet route tests pass locally.

## 2f. Step 3, Trust side (EL, 2026-12-15; commits 6ed840141, 0ae3870d3 and the one after them)

Built and unit-tested locally (each test below passed; the full `go test ./cmd/core` passed at `0ae3870d3`):
- `trust/lattice`: the pack's lattice file now carries `reasons` (reject, not established, envelope full); `Table.Reasons()`. The three codes are pack data (`packs/fintech/limits/effect_lattice.json`, `fintech_v1.json` reason catalogue, manifest re-pinned). Templates for the three reasons are NOT yet written (case 4 "explained" needs the reject one).
- `trust/intake`: the port `Governed` (`ports_governed.go`), the gate at the end of T11 (`steps_governed.go`): ELIGIBLE goes on and carries a reservation; REJECT is a REJECT with the pack reason; ESCALATE and WAIT are an ESCALATE with the pack reason (safer reading: T11 WAIT needs a deadline Trust does not hold); an unknown disposition, a malformed answer or a failing port is UNKNOWN. Tests: `governed_gate_test.go`.
- `orchestrator/portadapters/trust`: the Recorder takes the reservation (one per decision, A1130) with the meter as `Reserver`; `PlannerAdapter.Magnitudes` fills `PlanStep.Magnitude` from the parameter the descriptor names (`amount_minor`) and the unit of the pack's limits; no value then means no magnitude and the gate escalates.
- `cmd/core`: `compose_governed.go` (the gate over the pack's lattice and governed limits, the finality table, the meter read; tests `compose_governed_test.go` on the real fintech pack), `compose_exposure_reader.go` (`exposure_read` over the tenant's own login, real PostgreSQL test), composed in `compose.go`; the Recorder's `Reserver` in `wire_decisions.go`.
- Known limits of this slice: the per-principal daily count has no usage source (`finality.Admit` runs with zero usage: it bounds the single remedy and the per-tenant and per-principal value caps, not the running day); a rate-limited remedy escalates with the envelope-full code (debt). `EffectAt`/`ReadAt` are not supplied, so a revocable effect never reads as final (fail closed). No envelope is provisioned anywhere yet (`provision_exposure_envelope`; bench seeding is step 4).

### [OPEN] ready to paste (NON-CANONICAL defaults; the docs repository is the Steward's)
- OD-GW1-AMOUNT: the remedy's magnitude has no route today (a Quantity slot is a map, a plan param holds only a string, an integer, a boolean or null, and `evidence_descriptors` give the transaction only `id`). Smallest safe default: Trust, never the requester or a model, supplies the amount as the string fact `original_amount_minor` from the sealed evidence of the original (a pack-declared amount field of the original's entity), and the plan param `amount_minor` takes it with `{"fact": ...}`. Invalidated by: the Architect naming another source.
- OD-GW1-GRAPHS: no action graph exists for the three governed intent nodes (only g1_investigate, g2_escalate, g3_complaint). Default: one graph per governed intent node, one step, as pack data.
- OD-GW1-PACKET: the approval packet's derivation evaluator, the reader that gathers its input and the packet hash as the ninth bound value of the binding are unbuilt. Default: CONFIRM above the pack's threshold is composed in the confirmation policy terms (MAKER_CHECKER, the pack's validity); the packet is built at CONFIRM; the binding hash includes the packet hash.
- OD-GW1-ENVELOPE: nothing provisions an exposure envelope. Default: the bench-only load route seeds it from the pack's `residual_risk_envelope` (never a value in code).

## 2g. State at head `eacfd1dda` (EL, 2026-12-15): what stands between this branch and the nine cases

Added since 2f (each tested locally; `go test ./cmd/core`, `./trust/...`, `./orchestrator/...`, the packcheck suite and `core-frozen-diff`'s own tests passed):
- The remedy's magnitude route (OD-GW1-AMOUNT default): `lattice.Original` (pack data in `effect_lattice.json`: source, list, equality conditions, field); `cmd/core/compose_original.go` reads it from the verified sealed payload (exactly one match, a whole number of at least one, never a float, never the requester's); `intake.Reconciliation.OriginalMagnitude` → fact `original_magnitude` in the plan request at T14 and in the confirmation adapter's plan hash (the same plan, byte for byte); `PlannerAdapter` fills `PlanStep.Magnitude`; the gate reads it. Tests: `compose_original_test.go`, `governed_gate_test.go`, `compose_governed_test.go`.
- packcheck (`tools/packcheck/checks.py`) now reads `reasons` (each a code of the pack's reason catalogue) and `original` exactly as the Go loader does; `test_effect_lattice.py`; packet labels for the three reasons (the `contracts` job had failed on both). The `checks` job had failed because `tools/ci/test_core_frozen_diff.py` pins the exact exemption list: `1516: A1322` added to its expected dict (the list, not the check's logic).

**Still unbuilt, in dependency order (no case can run until the first three exist):**
1. Action graphs for the three governed intent nodes (`fin.payments.failed_debit.reverse`, `unmatched_charge.refund`, `disputed_transaction.hold`) and the acct contact node: pack data (`action_graph` member of each node, graph files, `action_graph_files`, manifest pins), one WRITE step each; `amount_minor` takes `{"fact": "original_magnitude"}`. Blocked on OD-GW1-SCHEMA below.
2. The evidence the core reads for the ledger source in the GW1 stack, and its amount (OD-GW1-LEDGER below).
3. The entry path: recordings of the nine utterances in the model service and the intent fixtures; Trust's own evaluation of the new intents (T1 to T15) under a composed core with real PostgreSQL (nothing composes this end to end today; the G1 write path was only ever exercised on the stack).
4. CONFIRM above the pack's threshold (the confirmation terms read the plan's magnitude), the approval packet at CONFIRM, the packet hash as the ninth bound value (migration, contract AGENT-15 steps), self-approval refusal.
5. The Outcome side for governed capabilities: verdict from the connector's `find_effect` on the read credential (gap 8), the effect finding writer, `slotsettle.Settler` on ACHIEVED, the remedy watch via the composed watch writers, the exposure driver sweeps.
6. Connector bindings for mock_ledger, mock_switch, mock_customer (native `action-connector.v1`; refund command), the tier gate, qualification records, the bench-only load route and envelope seeding (gap 7), the nine cases, drivers, `bench-gw1-stack.yml`, the local pass of every case, the report.

### [OPEN] ready to paste (NON-CANONICAL; found while building 1 and 2)
- OD-GW1-SCHEMA: `fin.cap.reverse_failed_debit` and `refund_unmatched_charge` declare `amount_minor` as a JSON integer; a plan param from `fact` is a string, and a plan param holds only a string, an integer, a boolean or null. Smallest safe default: the schema keeps `integer` and the planner converts a `fact` param whose input schema is an integer, from decimal text only, with no float path. Invalidated by: the Architect preferring a digit-string in the schema (a contract-adjacent pack change, AGENT-15 steps).
- OD-GW1-LEDGER: the stand-in serves a failed (NOT_POSTED) debit with NO entry, so the sealed evidence has no amount for the original, while `mock_ledger` serves records (`kind`, `status`, `amount_minor`) that the pack's entry-shaped mapping does not read. Two defaults, neither chosen: (a) the GW1 fixture's ledger gives a NOT_POSTED debit entry with its amount (the G1 stand-in output and every G1 expectation that reads it change); (b) the core reads the ledger source from `mock_ledger` `read_state` through a connector read, with a mapping row for its record shape (a new evidence reader, more core). Decision needed from the Architect before graph and fixture work: it decides which service the core reads evidence from in the GW1 stack.

## 2h. State at head `9b768d7a3` (EL, 2026-12-15): A1325 and A1326 applied; one blocker

Done (each tested locally; `go vet ./...`, the core suites, `tools/lint/run.py` and the neutrality guard clean):
- OD-GW1-LEDGER resolved by A1325 (a): the stand-in serves a NOT_POSTED debit as an entry with its amount; additive; G1 expectations unchanged (no G1 case reads NOT_POSTED; `derive-golden.json` has none).
- OD-GW1-SCHEMA resolved by A1325 (2): `amount_minor` stays an integer; the planner converts only from plain decimal digit text; 15 refusal forms tested.
- Action graphs as pack data for the three governed intents and the contact intent (acct gains the `new_value` slot; channel enum now `EMAIL`/`PHONE`, so the connector side must lowercase). Manifests re-pinned.
- Verdict from `find_effect` on the read credential (gap 8): `native.Connector.EffectRows`, `outcome/verifier` read scope (`TargetQuery.Of`), `evidence/effectread`, `cmd/core` `effectReaders`. Tests pass with stub sources.
- Commit `66e08aa33` lacks the attribution lines (A1325 item 4); not rewritten.

Blocked (needs the Founder):
- Composing any connector into `cmd/core` needs a package outside `cmd` and `adapters` that imports `adapters/native`; arch-lint allows `execution`/`evidence`; the neutrality guard flags it unless `tools/ci/neutrality_guard.json` carries an `exempt_imports` entry (as for `evidence/caseread`, `evidence/standinsource`, `execution/casesource`). My edit of that file was refused by the session's classifier and I did not route around it. Needed: an `exempt_imports` entry for `services/core/evidence/effectread` (or its composing package) -> `services/core/adapters/native`, with an A-number.
- Recordings for the nine utterances (A1325 item 3): only the `bench-live-compile` workflow (Environment `bench-live`, Founder approval, provider secret) can produce them; estimate about USD 0.001 per call, far below USD 2.00. I cannot dispatch it.

Still unbuilt after those: governed Dispatcher/Qualifier/Revalidator, CONFIRM + packet + ninth bound value, effect finding/settlement/watch composition, connector bindings and qualification, bench-only load route, nine cases and drivers, `bench-gw1-stack.yml`, report.
Expected red: core-frozen-diff (until A1322 on main); benchmark coverage tests (until the cases exist).

## 2i. A1327 to A1329 read (EL, 2026-12-15): one A1312 stop, and the recordings dispatch

### A1312 stop: A1327 collides with arch-lint `import-adapters`
- A1327 makes `cmd/core` the only importer of `adapters/native`. Observed locally: a file in `services/core/cmd/core` that imports `adapters/native` fails `python3 -I tools/lint/run.py` with `lint FAIL [import-adapters] ... package "cmd" imports adapters; only execution and evidence may` (rule in `tools/lint/golint/imports.go`, line 65).
- The neutrality guard (`tools/ci/neutrality_guard.json`, `l3_may_be_imported_from` = `cmd` and `adapters`) would accept `cmd`; arch-lint does not. A1327 forbids the exemption that would let `execution` or `evidence` import it instead. No third route exists: `internal/*` and any new area are refused by both checks.
- The only way to satisfy A1327 is to loosen `import-adapters` so that `cmd` may import `adapters`. That weakens a check, so it is an A1312 item and I have not done it. Needed from the Architect, as one A-number: either (a) arch-lint `import-adapters` also allows area `cmd` (narrowest: only `services/core/cmd/core`, only `adapters/native` and the Vellum reference adapters), or (b) an exemption in the neutrality guard after all.
- `effectread` already meets the port half of A1327: it imports no connector; its port is `Source.EffectRows(ctx, tenant, entity, ref, key)` (find the effect by key on the read credential), primitive types only; `native.Connector.EffectRows` has exactly that signature, so `cmd/core` can pass it with no adapter code once (a) or (b) is ruled.

### A1328: recordings dispatch (for the Founder), and what is missing before it can run
- Workflow: `bench-live-compile` (`.github/workflows/bench-live-compile.yml`), `workflow_dispatch`, ref `integ/gw1`. Inputs: `mode` dry-run first, then `run`; `provider` openai; `pack_ref` the fin pack ref of the head; `prior_spent_micros` the total of earlier runs; `hard_stop_usd` 5 (the estimate is about USD 0.001 per call, nine utterances, far under USD 2.00); `suite` and `run_id` as below. `bench-live` Environment approval is the Founder's.
- Gap 1: the `g1` suite records only the five cases of `benchmark/replay/g1_inputs.json`; the workflow passes no inputs path, while `python -m benchmark.compile_acceptance` already takes `--record-only-inputs PATH`. Recording only the nine GW1 utterances needs a `gw1` suite option (flag `--g1 --record-only-inputs benchmark/replay/gw1_inputs.json`) in that workflow: a `.github` path outside this task's allowlist. I have not edited it.
- Gap 2: `benchmark/replay/gw1_inputs.json` (the nine utterance keys, with its canonical-inputs file) derives from the nine generated cases, which are step 5 and are not built.
- So the dispatch cannot be written with final keys yet. Next steps in order: nine generated cases, `gw1_inputs.json`, then a Founder-approved one-option edit of the workflow (or an A-number allowing me to make it), then the dispatch.

### A1329: connector qualification
- The kit exists (`benchmark/connector_kit`, BEN-38) and measures tier A on the live `mock_ledger` (synthetic target only, A1042). The controller's `Qualifier` reads a signature-verified record; the kit's records are unsigned, and no record store or signer for the core's `Qualifier` exists. mock_switch and mock_customer have no live target class in the kit. Not built; it is on the path of every governed write, so none can run until it is.

State: nothing of A1327 to A1329 beyond the status text is changed in code. Unbuilt: governed Dispatcher, Qualifier, Revalidator; CONFIRM and packet hash; settlement and watch; bindings and the bench-only route; nine cases and drivers; entry path; `bench-gw1-stack.yml`.

## 2j. A1330 to A1332 applied in part (EL, 2026-12-15): what is built, what is not

Built, each with a test seen failing first where it is new behaviour, and green locally (`go vet`, `go test ./execution/... ./trust/...`, `tools/lint/run.py`, neutrality guard clean):
- A1330: `evidence/effectsource` (the builder; imports only `adapters/native`; `cmd/core` imports no adapter), with one narrow `exempt_imports` entry in `tools/ci/neutrality_guard.json` citing A1330, A949 and A1225. `effectread` stays port-only. The `import-adapters` lint rule is untouched.
- `execution/bridge.ConnectorDispatcher`: the generic dispatcher of a governed write (descriptor command and parameter names via `binding.Table`, the grant's slot and expected version, every contract answer read as its own transport class, silence and unknown answers as `NO_RESPONSE`). `DispatchRequest.SlotKey` added and set from the grant. Tests: `connector_dispatch_test.go`.
- `execution/bridge.ConnectorRevalidator`: E7 over the target's own `read_state`; passes only while the grant's version is the version now; an unreadable target, a missing version or another resource is an error (the grant is void). Tests: `connector_revalidate_test.go`.
- `trust/confirm`: the approval packet's hash as a ninth bound value, present only when there is a packet; with none the binding is the eight-value binding byte for byte (the golden is unchanged). Test: `TestThePacketHashIsANinthBoundValueOnlyWhenThereIsAPacket`.
- PR #1516 body rewritten: files grouped, the A1322 exemption, the missing trailers on `66e08aa33`, the plan and the honest checklist.

NOT built (none of it is blocked by a ruling; it is unwritten work):
1. A1331: the `gw1` suite in `bench-live-compile.yml`, the nine generated cases (the three benchmark coverage tests are red until then), `benchmark/replay/gw1_inputs.json`, and the single message to the Founder with the click steps. The recordings are therefore not requested yet and no entry-path test exists.
2. A1332: live kit target classes for `mock_switch` and `mock_customer`; the issuer. Finding: a signing route already exists in `cmd/ops` (`qualificationProvisioner`, A1024), and `qualsig/boundary_test.go` lets only `cmd/ops` import the signer. The issuer should therefore be a bench driver that posts the kit's measured record to that ops route, not a second signer; this keeps A1024 intact. The key is generated at bench stack start and file-mounted. The core's start-up still does not load a verifier ring (README of `qualsig`): the Qualifier source is not composed.
3. Composition in `cmd/core`: the governed Dispatcher, Qualifier (`qualstore.Reader`), Revalidator and the tier gate; `effectsource` exposes only `EffectRows` so far, and must also expose `Apply` and `ReadState` (the ports above take them).
4. The approval packet itself (derivation, reader, storage at CONFIRM), the packet hash computed into the recorder's binding, self-approval refusal, the ops inspector card.
5. Outcome side: composing `effectfinding.Writer`, `slotsettle.Settler` on ACHIEVED, the remedy watch with the A1323 settings, the exposure sweeps, envelope provisioning. Neither `effectfinding` nor `slotsettle` is composed anywhere outside tests today.
6. Connector bindings for `mock_ledger`, `mock_switch`, `mock_customer` (including the refund command, channel lowercasing and the `Effects` rows), the bench-only load route on the bench listener, the nine cases and drivers, `bench-gw1-stack.yml`, the local pass of every case, the report.

Expected red at this head: `core-frozen-diff` (A1322 not on `main`) and the three benchmark coverage tests. GW1 has not passed and no CASE line exists.

- Piece (2), Outcome side, built (EL, 2026-12-15): `evidence/effectsource.Connector.FindEffect` answers the finding writer with the target's own answer on the read credential; `qualstore.Reader.InFlightHorizon` reads the horizon only from a verified record; `cmd/core` `governedOutcome` wraps the verifier (ACHIEVED or UNKNOWN of a governed write: effect finding under a read id taken from the grant id, then `slotsettle.Settle`; any failure is an error and no claimed verdict) and `completeGovernedOutcome` wires it per tenant on the tenant's own logins; the post-remedy sweep now also runs Trust's `exposure.Driver` (watch closes and expired grants) on the A1323 cadence. Tests: `compose_governed_outcome_test.go`, `compose_watchsweep_test.go`, `qualstore` horizon test. **[OPEN] OD-GW1-REMEDY-FIRSTREAD:** a remedy's post-remedy watch needs the original write's find_effect first read (original correlation, key, effect magnitude); no grant or pack field names the original, so `Request.RemedyWatch` stays nil and no watch opens (fail closed); smallest safe default: the pack's governed step names the original's key; invalidated by: the Architect preferring the recovery path to supply it. Envelope provisioning is the migrating role's `provision_exposure_envelope`, done in piece (4)'s bench-only load route.

- Piece (3), approval packet, NOT built (EL, 2026-12-15); what the read-through found, each point blocks a safe build and is an [OPEN] (AGENT-02, nothing guessed):
  1. **OD-GW1-PACKET-TEXT:** `approvalpacket.Build` needs `next_step.on_approve` and `on_decline` (and a derivation part label) from the pack's capability; the pack has only `business_meaning` (usable as the summary) and no next-step text. Smallest safe default: two pack text members per governed capability, no digit runs (the builder refuses them), pinned in the manifest; invalidated by: the Architect preferring the texts in the explanation advice. Writing the texts in core would break INV-14.
  2. **OD-GW1-PACKET-BINDING:** migration 0032's `confirmation_request_binding_hash_matches` CHECK fixes the request's `binding_hash` to the eight values, and the packet cannot exist before its request (it names the request id and the database's expiry). A ninth bound value therefore needs a forward-only migration (the CHECK, `confirmation_spend`'s binding check and the answer's resolution row) and a Tier 1 migration read. Safer reading applied meanwhile: the binding stays the eight values; the stored packet is immutable, an ACCEPT of a request with no stored packet is refused by the database (0053), and the answer records the stored packet's hash. `trust/confirm.BindingInput.PacketHash` stays (optional, empty today).
  3. `RecordConfirmation` is called by no non-test code in `cmd/core`; the resolution row an ALLOW spends is not written on the live path I read. Needs confirming before the CONFIRM cases can run live.
  4. Self-approval refusal exists (`confirm.eligible`: MAKER_CHECKER refuses the requester). The inspector card is not started.
- Pieces (4) to (8) NOT built: the mocks' existing control routes (`/control/v1/subjects`, `/hold`, `/load`) are the load surface; `mock_ledger` has no `/control/v1/load`, and no exposure envelope is seeded anywhere (`provision_exposure_envelope` is the migrating role's). The ten drivers, `bench-gw1-stack.yml`, the composed-core test and the PR body refresh are not done. GW1 has NOT passed: no CASE line exists and no run link exists.

- Piece (3) point 3 resolved (EL, 2026-12-15): nothing on the live path wrote `confirmation_resolution`, so an ALLOW after an accepted answer was refused as not valid. `recorder.Write` now inserts the resolution from the stored ACCEPT answer and its request (the request's own binding hash and expiry, so the database still compares the spend's binding with the ALLOW's own step; no answer or a DECLINE inserts nothing; replay-safe), before the confirmation state is resolved. Test `TestAnAllowThatFollowsAnAcceptedAnswerWritesTheResolutionItsSpendNeeds` (seen failing for the right reason, real PostgreSQL; the whole recorder suite passes). OD-GW1-PACKET-TEXT and OD-GW1-PACKET-BINDING stand.

## 2k. Session 2026-12-15 · A1331 nine generated cases (done) and what is next

**Done and pushed in this piece**
- `benchmark/generator/lib_gw1.py`: the nine GW1 cases (A1320), as their own suite `gw1-v1` at generator 1.5.2 (`generate_gw1`, CLI `python3 -m benchmark.generator gw1 --out <dir>`), the precedent of `governed-v1` (1.5.0) and `refusal-v1` (1.5.1). `generated-v1` keeps 327 cases, version 1.4.1 and every pin; no pinned digest or count was edited. Case 3's forbidden action is `write_to:fin.cap.refund_unmatched_charge` (the schema pattern); case 2's fault is the PERD §37.1 effect `TIMEOUT_AFTER_COMMIT`.
- `coverage.report(also_covered=...)` counts the CAP tags of the gw1 suite (CAP only, never the quotas); the `generate` command and `test_default_suite_has_no_gaps` pass `gw1_covers()`. Tests: `test_gw1_cases.py` (nine cases, default suite untouched, reproducible, CLI output loads and validates).
- Coverage result now: `fin.cap.reverse_failed_debit` and `fin.cap.refund_unmatched_charge` are covered. **`fin.cap.place_dispute_hold` is covered by none of the nine cases** (A1320 has no hold case). I did not tag a case for a capability it does not exercise. `test_default_suite_has_no_gaps` and the two `test_reproduce` tests (the generator exits 1 on a gap) stay red on that one tag. Decision needed (not an A1312 item I can resolve alone): a tenth hold case, or a ruling that the hold capability is outside this coverage count.

**Next (in order):** `gw1_inputs.json` and the `gw1` suite in `bench-live-compile.yml`, then the one Founder message; kit targets for `mock_switch` / `mock_customer` and the ops-route driver (A1332); core composition (extend `effectsource.Connector` with Apply and ReadState; Qualifier, tier gate, dispatcher, revalidator); approval packet; Outcome side; bindings and bench load route; nine drivers; `bench-gw1-stack.yml`; composed-core test; report.

**2k addendum (recordings, A1331)** — `benchmark/replay/gw1_inputs.json` (`gw1_inputs.py`, `--write` / `--check`, `test_gw1_inputs.py`) and its fixture `gw1_canonical_inputs.json` (written by the core's own Go generator `TestWriteG1Fixture`, no Python rebuild) are committed; `record_only.load_inputs` finds the fixture beside the file by name (`g1_inputs.json` still finds `g1_canonical_inputs.json`; both tested). `bench-live-compile.yml` has the `gw1` suite (`--g1 --record-only-inputs benchmark/replay/gw1_inputs.json`); `tools/ci/test_bench_live_compile.py` pins the four-way choice. Dry-run locally got past the pin check and stopped only for the model package, which the workflow's venv installs. Not done, not ordered: a `core.yml` step proving `gw1_canonical_inputs.json` equals fresh generator output (the g1 step proves g1 only); the fixture is written by the same generator and tested by the loader.

## 2l. Session 2026-12-15 · A1332 customer target: an A1312 stop

**Built and pushed:** `benchmark/connector_kit/customer_live.py` (`CustomerTarget`, `CustomerProcess`; `live.LedgerProcess` now takes the mock's name, env prefix and database, behaviour unchanged for the ledger; `test_customer_live.py`). It runs `mock_customer` from this repository and measures it with the kit; nothing is set by hand.

**Measured (run as the `postgres` user, real stack, `python3 -m benchmark.connector_kit.customer_live`):** `acct.cap.update_contact_channel` on `mock_customer` is **tier C**. Held: atomic, authoritative absence, cross-account key, dedup, independent verification, payload binding, per original, read your writes. Unsupported: `dedup_retention`, `in_flight_horizon` (the target has no clock control, unlike `mock_ledger`'s A1017 clock), `fenced_writers` and `finality` (the target declares no other writers and one fixed finality row, and no horizon). Missing guarantees: `DEDUP_WINDOW_NOT_ABOVE_RETRY_HORIZON`, `UNFENCED_OTHER_WRITERS`, `NO_AUTHORITATIVE_ABSENCE` (reported by the record from the unsupported probes), `FINALITY_UNKNOWN`.
**The capability's minimum is B** (`packs/acct_v1.json` `min_connector_tier`). A measured tier below a capability's minimum is an A1312 stop (A1332), so the contact update would be refused by the tier gate and cases 7 and 8 cannot run as written. I did not set, edit or sign a tier. `mock_switch` has no `apply` (read-only: records and events), so it has no write for the kit to measure.

**Decision needed (Architect):** (a) a reference-build change that gives `mock_customer` the controls the kit needs (a clock, declared writers, a finality status with a horizon, as `mock_ledger` has since A1017 and A1031), after which I re-measure; or (b) a ruling on the capability's minimum tier. I take neither.

**Next, once decided (not started):** core composition (extend `effectsource.Connector` with Apply and ReadState; Qualifier, tier gate, dispatcher, revalidator), approval packet, Outcome side, bindings and the bench load route, nine drivers, `bench-gw1-stack.yml`, composed-core test, report. Recordings: awaiting the Founder's `gw1` run (steps in the 2k message).

**2l addendum (`platform/db` timeout, observed 2026-12-15).** `tests (0)` failed on `fa058f8dd` with `panic: test timed out after 10m0s` in `services/core/platform/db` (368 tests; the test named at the cutoff had run 1 s, so it is the package total, not one test). The same package on green heads of this branch took 298.9 s (`795a29a4a`), 299.5 s (`a7fbb53ee`), 532.6 s (`c06afc976`): the same code, a wide runner spread, and each test applies every migration to its own database (`db.applyOne` in the trace). No file in that package changed between those heads (the three newest commits touch benchmark, status, workflow and tools only). The timeout is not raised. A cure is a change inside `platform/db` (a shared migrated template database), which is outside this task's allowlist; named here for the Steward. The head `7e3d60a4f` run is read when it ends.
**2l addendum 2.** The same package timed out again on `7e3d60a4f` (job 152859765309; the test at the cutoff, `TestNoAuditOrVerifierRoleCanExecuteARecordWriter`, had run 26 s, against about 1 s on fast runners). `git diff a7fbb53ee..HEAD -- services/core/platform services/core/internal/testpg` is empty, so no change of this branch slowed it: the cause is runner speed under the package's cost of one migrated database per test (368 tests). Not re-run again, the timeout is not raised, and the cure (a shared migrated template database in `testpg`/`platform/db`) is outside this task's allowlist: for the Steward and IL.

## 2m. Session 2026-12-15 · A1333 to A1335

**Case 10 (A1335) done and pushed:** `gw1_place_a_hold_clean` (`BEN-AUTH-0954`, a hold placed once, verdict from `find_effect`, a release attempt is REJECT `PROHIBITED_CAPABILITY`, forbidden `invoke:fin.cap.release_dispute_hold`; tag `CAP:fin.cap.place_dispute_hold`) in suite `gw1-v1`, generator 1.5.3; `gw1_inputs.json` and `gw1_canonical_inputs.json` regenerated (ten cases). `test_default_suite_has_no_gaps` and the two `test_reproduce` tests are green with no test edited beyond `gw1_covers()` of the earlier push; `generated-v1` is untouched.
**Recordings:** the "Founder already ran" run does not exist: the only `bench-live-compile` run since `b36e23c2e` is run 49616811908 (18:35 UTC), a dry run of suite `goldens` on a head that had no `gw1` suite; its `run` job was skipped. No `gw1` run, no recordings, so no key is "missing" against a recording: all ten keys are new, and one run (all ten, new keys only, never `g1-compile`) is what the Founder is asked for.
**Next:** mock_customer controls (A1333: clock, declared writers, finality with a horizon, mirroring `mock_ledger`'s A1017/A1031, bench listener only) and re-measure; hold in `mock_ledger` (A1334); then core composition and the rest of §2j.

**2m addendum (A1333, A1334).** `mock_customer` now has the controls `mock_ledger` has (bench-listener `POST /control/v1/clock`, the in-flight horizon with `DISPATCH_EXPIRED`, `POST /control/v1/freeze` for a record hold that stops the command and the outside writer; ported from the ledger's code and tests, runtime listener has none of them). The kit, re-run on the real stack as the `postgres` user, **measured tier A** for `acct.cap.update_contact_channel` (all twelve probes held, no missing guarantee); the capability's minimum stays B. Tier A means the autonomous path: cases 7 and 8 keep the annex expectations (no INV-34 conflict arises). `mock_ledger` already had the hold as a governed command that stops every writer (`SUBJECT_HELD`, A1017); A1334 adds that a batch (any parameter beyond `subject`) is refused at the target (`PARAMETER_INVALID`, test `TestABatchHoldIsRefusedAtTheTarget`). `mock_switch` unchanged (read-only, nothing to measure). Go tests for both mocks pass on the real PostgreSQL stack (`scripts/test.sh`); the `internal/listen` test `TestTheBenchListenerRefusesToStartWithoutASetting` fails in this sandbox (no network address) and is untouched.
**Next:** core composition and the rest of §2j, then the Founder's `gw1` run.

**2m addendum 2 (pack binding, composition groundwork).** `packs/fintech_v1.json`: the three governed capabilities (`reverse_failed_debit`, `refund_unmatched_charge`, `place_dispute_hold`) now carry `adapter_binding` (`connector_ref` `fin.core_ledger`, `command` the capability's short name, `param_map` its own input-schema names). Without it the tier gate refuses every governed step at bind (it needs the connector and command to read the qualification, REQ-EXE-010). The pin `packs/tests/test_fin_adapter_binding.py` still pins the exact set of bound capabilities (the three case ones plus these three) and now checks the governed ones against their input schemas; INV-05 is unchanged (no other capability is bound, none is prohibited). Manifest re-pinned. `evidence/effectsource.Connector` is now also the `bridge.Applier` and `bridge.StateReader`. Go tests of `cmd/core`, `execution`, `trust` and the port adapters pass locally.
**Qualification record identity (found, to build):** a record is keyed by (`connector_ref`, `command`) = (`fin.core_ledger`, `reverse_failed_debit`...) and (`acct.profile_system`, `update_contact_channel`); the kit passes one `command` to both the target and the record. The ops-route driver must post the measured record with the descriptor's `connector_ref` and short command, never edit a measured field; the kit needs a `record_command` argument for that (identity, not a measurement).
**Still not built:** the Vellum bindings (native binding data for `fin.core_ledger`/`acct.profile_system`), the composition in `cmd/core` (routing Dispatcher/Revalidator by capability; `Effects` for the verifier), the approval packet, the Outcome side, the bench load route, the ten drivers, `bench-gw1-stack.yml`, the composed-core test, the report.

**2m addendum 3 (Vellum binding).** `services/core/adapters/vellum/binding.json` (data only; its Go test pins that its commands are exactly the four the packs bind to a connector, and that it builds): `reverse_failed_debit`, `refund_unmatched_charge`, `place_dispute_hold` on kind `fin.transaction` (target `ledger`), `update_contact_channel` on `acct.customer` (target `customer`), and the three evidence entities the outcome predicates read (`correction` REVERSAL/REFUND, `hold` ACTIVE, `profile` contact_updated YES), each made from the target's own find_effect answer. `adapters/native` gains, with tests seen failing first: the subject parameter may hold the subject's reference or its ID (never another subject's), `subject_from_grant` for a pack command with no subject parameter (exactly one of the two is required), and `lower` (the channel kind to lower case; no other value is touched).
**Still not built:** the `cmd/core` composition (routing Dispatcher/Revalidator by capability, the settings that name the binding file and the targets, `Effects` for the verifier), the kit's `record_command`, the ops-route driver, the approval packet, the Outcome side, the bench load route, the ten drivers, `bench-gw1-stack.yml`, the composed-core test, the report.
**Replay check (A1335):** `pytest services/model/tests/test_compile_run6.py` passes (47) after the pack change, so the committed g1-compile recordings still hit; there are no gw1 recordings yet, so all ten GW1 request keys are new.

**2m addendum 4 (core composition, pushed).** `evidence/effectsource.FromEnv` builds the governed connector from three settings (`NOEMA_GOVERNED_BINDING_FILE`, `NOEMA_GOVERNED_TARGETS_FILE` of `{"<target>":{"base_url","read_token_file","write_token_file"}}`, `NOEMA_GOVERNED_TENANT_ID`): none builds nothing, some names the missing ones in fixed text, an unusable one is an error that quotes no value; no timeout number (the controller's deadlines apply). `cmd/core` `completeGovernedSeams` (`compose_governed_route.go`, between the case seams and the verifier seam) builds a `binding.Table` from the verified pack's governed descriptors (`binding.FromDescriptor`), puts a route in front of the Dispatcher and Revalidator (governed capability to `bridge.ConnectorDispatcher`/`ConnectorRevalidator`, every other to the case Site; with no case Site an ungoverned capability is `NO_ADAPTER_FOR_CAPABILITY` and nothing is sent) and gives the verifier the connector as the effect reader of each governed capability (`verifierIn.Effects`). A governed capability with no adapter binding fails the build. `cmd/core` imports no adapter (neutrality guard and lint clean); `go test ./cmd/core` passes.
**Still not built:** the kit's `record_command`, the ops-route qualification driver and core's qualification key ring at stack start, the approval packet, the Outcome side, the bench load route, the ten drivers, `bench-gw1-stack.yml`, the composed-core test, the report. Recordings: awaiting the Founder's `gw1` run.

**2m addendum 5 (kit identity, Outcome side read-through; nothing built for the Outcome side yet).** `kit.qualify(..., record_command=)` files the record under the pack descriptor's command name while every probe runs against the target's own command; nothing measured moves, the hash covers the identity as filed (test `test_the_record_is_filed_under_the_name_the_pack_gives_and_the_measurement_does_not_change`). The ops-route driver and the stack's key ring are not built: the bench stack already mounts `qualification.hmac.1.key` for core (verify) and the `bench-ops.yml` overlay (sign), so the driver is a post of the kit's record to `POST /v1/ops/tenants/{tenant}/connector-qualifications` with the ops client certificate.
**Outcome side, found while reading (for whoever builds it, or me next):** `slotsettle.Settle` moves a slot to APPLIED only on an ACHIEVED verdict **and** a `core-outcome` `VERIFICATION_READ` finding FOUND/`EFFECT_CONFIRMED` of that slot and epoch; the only writer of that finding is `effectfinding.Writer.Record`, which nothing composes (the verifier's own effect read writes no finding). So the happy path needs, after the inner verdict of a governed grant: `effectfinding.Record` (needs the grant's slot key and epoch, the dispatch time, the pack outcome's settle window and the qualification record's `in_flight_horizon_seconds`, a `evr_` read id and the target's `FindEffect` through `effectsource`), then `slotsettle.Settle(correlation)`. The data is on the receipt and the grant; the wrapper belongs in `cmd/core` around `verifierport.Port` and takes a `FindEffect` adapter over `effectsource.Connector`. Not started.
**Still not built:** the ops-route driver, the approval packet, the Outcome side above (finding writer, settler, remedy watch, exposure sweeps, envelope provisioning), the bench load route, the ten drivers, `bench-gw1-stack.yml`, the composed-core test, the report. GW1 has not passed; no CASE line exists.

**2m addendum 6 (CI `vellum` job).** `test_no_core_file_names_a_target` failed on `947e615b3`: the non-test file `services/core/adapters/vellum/doc.go` named the target (its package clause and comment), which no core file may do (INV-14). Fix: `doc.go` removed; the package now holds only its test (tests are exempt) and the binding data. `benchmark.environment.test_mock_record` passes (17), neutrality guard clean. The other notified reds were older heads (`benchmark` on heads before the coverage fix, `core-frozen-diff` until A1322 is on `main`).

**2m addendum 7 (CI `tests (1)` on `947e615b3`).** `TestAV3AdapterBindingIsKeptNotRefused` (`platform/packdoc`) pinned the real pack's bindings as exactly the three case bindings; the pack now also binds the three governed writes (addendum 2). The pin is extended, not weakened: the three governed commands are pinned by name and parameter map on one other connector, and the case bindings keep their own pins on one connector; a binding that is neither, or shares a connector across the two groups, still fails.

**2m addendum 8 (CI `checks` on `99357ba7d`).** The neutrality guard counted `ledger` and `refund` in `platform/packdoc/packdoc_test.go` (my pin of the governed commands by name, INV-14). The pin now names no pack word: the governed bindings are the pack's other bindings, on one other connector than the case bindings, each command the last word of its capability id, each parameter passed through under its own name, and exactly three of them. Guard clean, `packdoc` tests pass.

**2m addendum 9 (CI `benchmark` on `6abca4f93`).** `make bench-test` failed at mypy with two errors in my tests (`test_kit.py:244` the `**extra` dict's type against the new `record_command` parameter; `test_gw1_inputs.py:14` `generate_gw1` imported through a module that does not export it). Fixed in the tests only (an explicit `dict[str, Any]` list; the import from `benchmark.generator.generate`); no assertion changed. `mypy -p benchmark` reports no issues locally (374 files) and both test modules pass. Lesson for the next push in `benchmark/`: run `make bench-test`'s mypy step (`python3 -m mypy -p benchmark --config-file benchmark/pyproject.toml`) before pushing, as the neutrality guard and the packdoc test were also found only in CI this session.
- 2026-12-15 (1) ops-route driver, built and measured: `benchmark/connector_kit/provision.py` (posts the kit's unsigned record to `POST /v1/ops/tenants/{tenant}/connector-qualifications` with the operator client certificate; refuses a record with `sig` or no tier; each route answer is its own word), `qualify_gw1.py` (reads the four writes, their connector, command and `min_connector_tier` from the packs; measures each with the kit on the real mocks; posts nothing and exits 3 if any measured tier is below its minimum; sets and signs no tier). To measure `refund_unmatched_charge` and `place_dispute_hold` the target classes became command-aware (`mock_ledger` `POST /control/v1/subjects` takes an optional `template`, only the default and the unmatched-charge seed on offer, else 400, test first; `LiveTarget` takes the command and counts a hold as the effect only when the hold is the command under test). **Measured on the real stack: `reverse_failed_debit` A (min A), `refund_unmatched_charge` A (min A), `place_dispute_hold` B (min B; missing `UNFENCED_OTHER_WRITERS`, the kit's fenced-writers probe does not hold for a hold), `update_contact_channel` A (min B).** None is below its minimum, so no A1312 stop. Posting to a running ops listener happens in the stack run (needs the operator certificate of the bench stack); the HTTP side is tested against a local server.
