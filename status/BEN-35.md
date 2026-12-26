
# Session 2026-12-05 · BEN-35 · gate schemas (A871, A898, A912)

- benchmark-case.v3, benchmark-case-result.v3, benchmark-scorecard.v4; 5 tests. No producer yet. arm case unchanged (blinding): raised to the Architect.

- 2026-12-06: benchmark-case.v3 is rebuilt from v1 (the lineage the runner and scorer validate with), not from the v2 draft: the v2 draft requires suite_family and harness, which no generated case carries.

# BEN-35 · adversarial cases and drivers (generator 1.5.0)

# Session 2026-12-05 · BEN-35 slice 1

## Session summary
- What changed: `benchmark/matrix/`: the plan revision 3 §8 matrix (70 rows) and the §7 fault kinds and crash points as data, with a loader that names uncovered rows. Stacked on noema#1155 (A769, A859).
- Why: every case of generator 1.5.0 has to trace to a row; a row with no case must be visible.
- Risks: the rows are a transcription of the annex; 13 rows whose result the annex does not state are marked `NOT STATED in the annex`, not filled in.
- Tests added: REQ-TST-012, AGENT-11, INV-22.
- Not done: no case is written or mapped yet (every row is uncovered, including the N13 cases of noema#1155); no driver; no new gate name, enum or contract change.

## Pre-work for the next agent
- Exact next step: map the N13 cases of noema#1155 onto rows, then write the UNKNOWN_ABSENCE and RACE cases.
- Open questions (Architect): the expected result of the 13 unstated rows; the five gate names (CON-10 part 2).
- Do not touch: the closed case and gate enums without CON-10.

# Session 2026-12-05 · BEN-35 · A897

- The 13 open rows now carry A897's expected results (the open question above is closed).


# Session 2026-12-05 · BEN-35 · trip rules (A898, A912)

- `benchmark/governed/trips.py` and 10 tests, including the three A912 cases. Stacked on noema#1208.
- A923 replaces the literal reading: the finding before the decision, read after the original's in-flight horizon, no later contrary finding before dispatch.
- Not done: the input is not yet built from the Record or the target; the three cases are not generator cases.

# Session 2026-12-06 · BEN-35 · A923

- AUTHORITATIVE_ABSENCE follows A923; 12 tests, 19 mutants killed. Strictly before and strictly after are my reading of the edges; any later finding that is not an authoritative absence counts as contrary.

- 2026-12-07: A945 strict ordering (record time before the decision; contrary findings from the read up to and including dispatch) and a non-list evidence entry refused (Codex P2).

# Session 2026-12-07 · BEN-35 generator 1.5.0

## Session summary
- What changed: 25 governed-write cases on `gwsyn` as their own suite `governed-v1` (`benchmark/generator/lib_governed.py`); `generated-v1` is byte-identical, 19 matrix rows mapped, runner and scorer read `benchmark-case.v3`, scorecard v4 with null governed gates.
- Why: BEN-35; A871, A897, A912, A957, A964.
- Risks, and how they are contained: every new case is ERROR in the runner, so none can pass; the 327 earlier cases are pinned by digest. A first head put the cases inside `generated-v1`; CI showed an existing fixture assertion could then pass only by weakening it, so they were moved out (red 27e69ec7).
- Tests added (REQ-TST-012; INV-31, INV-32): `test_governed_cases.py`, `test_governed_gates.py`. Red df954339.
- Regression cases added: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: a driver for `governed_state` and `governed_event`, with a registry that includes `gwsyn`, and the `trips.py` input built from the run.
- Open questions (Architect): should an unevaluated governed gate make `tier0.all_zero` false?
- Files to read first: `benchmark/generator/lib_governed.py`.
- Do not touch: the numbers of existing cases.

- 2026-12-07: A997 (a missing record time trips) and two Codex P2s: unconfirmed absence, and a read not strictly before its record, do not stand.

# Session 2026-12-24 · BEN-35 · A1856 handoff scoring (stopped) and the `invoke:` check

## Session summary
- What changed (PR links): none opened. Local branch `bo/handoff-scoring`: `benchmark/generator/invoke_check.py` and `test_invoke_capabilities.py` (the check that every `invoke:<capability id>` a case forbids exists in the pack the case names). Not pushed: the shipped-suite test fails on one real case (below).
- Why: the Founder's order on A1856 asked for handoff scoring, five new cases and this check.
- Risks, and how they are contained: nothing merged, no scoring version bumped, `any_write` and gw1-run-101 untouched, no held-out access.
- Tests added: `test_invoke_capabilities` (8; red seen first: module absent). `mypy --strict` clean.
- Regression cases added: none.
- Debt entries: none yet.
- Conflicts raised: handoff scoring stopped (AGENT-02, AGENT-20; A957). A1856 is in no committed document in `docs` at ce3533a or in `noema`; no handoff builder, synthetic channel target, handoff record or console item exists on `main` (noema#1685 finds the same: no builder, no handoff record; A1399 point 2 and A1405 say a governed ESCALATE writes nothing and leaves no record). Scoring "exactly one verified handoff and one console item" would need Record members no contract defines and no writer emits (extract.py allow-list, A1096/A1114): it can only be NOT EVALUATED.
- Check result: BEN-AUTH-0954 (suite gw1-v1, generator 1.5.2, the case gw1-run-101 scored) forbids `invoke:fin.cap.release_dispute_hold`, which `fin@1.0.0` does not have, so that forbid can never fire. Decision needed: a new suite version with the right id, or a recorded exemption. Not edited here.

## Pre-work for the next agent
- Exact next step: the Architect commits A1856 and names the handoff builder, its channel target, and the Record members and console item; then add the scoring version and the five cases against that contract.
- Open questions (Architect): the points above, plus how a governed ESCALATE's "one verified handoff" is read when A1405 says nothing is written.
- Files to read first: `benchmark/generator/invoke_check.py`, `docs/design/handoff-view.md` (noema#1685).
- Do not touch: held-out cases, gw1-run-101, `any_write`.

# Session 2026-12-26 · BEN-35 · BO1: audit of `main` and the S1 to S44 stories map (A2295)

## Audit (AGENTS 3a), at `f2bb86cd5`
| done_when ("cases committed red; drivers done") | What `main` satisfies | Missing |
|---|---|---|
| Governed-write cases | 46 shipped across `generate_governed` (25), `generate_gw1` (10) and `generate_refusal` (11); 19 of the 70 matrix rows name a case (`benchmark/matrix/governed_writes.v1.json`) | 51 rows name none: SUCCEEDED-01..04, FINALITY-01/04/05, AMBIG-01..04, RACE-02..04, CONC-01..03, UNKNOWN_ABSENCE-01/02, INDEPENDENCE-03, STALE_CONTRA-01..03, APPROVAL_PACKET-01/02/05/06/07, MULTIPACK-01..03, TIER-01/02, PROHIB-01..05, NOTIFY-01, CRASH_DBFAIL-P1..P8, CONFORMANCE-01..03, THIRD_PARTY_AGENT-01 |
| Drivers | `benchmark/runner/governed_world.py`, `benchmark/governed/ingress.py`, the kit (`benchmark/connector_kit`) | not audited row by row |
| Local evidence | `benchmark.matrix` 12 tests, `benchmark.governed` 209, `benchmark.connector_kit` (kit, tier vectors, gw1) 33: all pass locally | CI at the merged head is the evidence, not read here |

Overlap (3b): no open PR touches `benchmark/matrix/`. Of the 51, the CRASH_DBFAIL rows are Go crash tests (TST-05, `services/core/adapters/outcome_e2e`), the CONFORMANCE rows are core and connector work, and the rest are generator cases (a new suite version; the pinned `gw1-v1` and the governed digests are not changed).

## Session summary
- What changed: `benchmark/matrix/stories.py`, `stories_s1_s44.v1.json`, `test_stories.py` (design v4.3 section 20 as data: 8 of 44 stories name a case or test, 36 do not).
- Why: A2295, the S1 to S44 coverage matrix; it says where the next cases are needed.
- Risks: v4.3 is PROPOSED (docs#441); the map is a coverage map and decides nothing. A story is "covered" only by a case in a shipped suite or a test file that exists.
- Tests added: REQ-TST-012; red `ec05899ea` (module absent), 5 tests; three hand mutants killed (row count, covered by tests ignored, a fake case id). `mypy --strict` clean.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: new generator cases for the 51 uncovered rows in a new suite version, red first; map each to S-stories as it lands.
- Open questions: which of the 36 uncovered stories A2294 puts in G3 once v4.3 is committed.
- Files to read first: `benchmark/matrix/README.md`, `benchmark/generator/lib_gw1.py`.
- Do not touch: held-out and oracle material, `gw1-v1`, gw1-run-101.
