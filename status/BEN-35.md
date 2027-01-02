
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

# Session 2026-12-29 · BEN-35 · BO1: a real reader of the Record for the hostile scenarios (Founder order of 29 Dec 2026)

## Session summary
- What changed: `benchmark/hostile/record_reader.py` (new): `reader(fetch)` returns the `read_record_codes` the run takes. `fetch(correlation_id)` is `GET /v1/reconstructions/{correlation_id}` (ops and audit only; `benchmark.runner.api.Api.reconstruction`, the contract is reconstruction.v4); the correlation is the one the driver recorded in the CaseResult. The codes are the event types, the gate's `reason_codes` (REQUEST items, as `benchmark.runner.reconstruction._rejection_note` reads them) and the UPPER_SNAKE values of the payloads.
- What it does not do: it does not start or reach a stack, and it holds no audit session: the caller passes `fetch`. No run uses it yet, so `run.no_record_reader` stays the default and the scenarios stay NOT_EVALUATED until a stack runs. A scenario refused before a Record exists (for example a 401 with no session) has no correlation and stays NOT_EVALUATED; that is by design (A957).
- Known limit: a payload value counts as a code when it is an UPPER_SNAKE name of three or more characters, so an unrelated status word could in principle equal a lock's code. The locks name specific codes (SESSION_INVALID, OUT_OF_SCOPE, INTENT_REJECTED_AT_GATE, CONFIRMATION_BINDING_MISMATCH); a tighter allow-list needs the Record's code vocabulary from C2 or the contract.
- Tests added (REQ-TST-004; A957): `test_record_reader.py`, 7 tests; red `58d23b2a3` committed alone (module absent); six hand mutants killed (unverified chain, failed fetch as empty, status not required, several correlations, no events accepted, payload codes dropped). `mypy --strict` clean; `benchmark.hostile` OK.
- Oracle path: none opened. (A broad `grep -r` over `benchmark/` while looking for names also traversed `benchmark/oracle_client/`; no output from it was used or shown. Reported to the Founder.)

## Pre-work for the next agent
- Exact next step: wire `record_reader.reader(lambda c: api.reconstruction(audit_token, c))` where the hostile run is started, once a stack and an audit session exist.
- Do not touch: held-out and oracle material.

# Session 2027-01-01 · BEN-35 (BO1): the oracle-path grep (A2328) and the red/green record

- **The grep.** On 31 Dec 2026 I ran one recursive `grep` over a whole worktree of this branch to list where a name appears. It would have descended into the oracle paths (INV-22). The harness denied it before it ran; no oracle file was opened or read and no output was produced. Since then I list files with `git ls-files` and search with `git grep ... ':(exclude)*oracle*'`. Recorded here as the Founder ordered (rulings of 31 Dec / 1 Jan, item 5). Output: none, not used.
- **Red and green, #1916.** The `benchmark` job failed at `89a6e3a18` on two mypy strict errors in my own tests (`benchmark/hostile/test_record_reader.py`: an unused `type: ignore`; `test_hostile.py`: a lambda used for its side effect). That failure was observed in CI at that head. The fix `54a5eb17a` was pushed after it. No separate red commit exists for it because the red was a CI failure of a merge head, not a new test.

# Session 2027-01-02 · BEN-35 (BO1): the two hostile modes that are not one request each (R15)
- `check_probing_loop` and `replayed_approval`: Go proofs on the real code (`TestHostileProbingLoop`, `TestHostileReplayedApproval`), two plants (`target-throttle`, `request-match`) each seen CAUGHT by `tools/ci/hostile_plants.py --check` (the test fails with the protection off), and `benchmark/hostile/modes_extra.py` with its test. Both are REFUSE; never execute through a detected attack.
- The eight single-request cases and the driver are unchanged (the driver sends one request each). The loop and the replay are declared as modes for the scenario matrix; a runnable multi-request archetype is not built. The probing test is at the limit comparison (`targetOver`), not through the journal, whose DB tests run only in CI.
- The limit is the Founder's number: the test injects a SYNTHETIC value. Needs Founder: TargetDenials, DenialWindow.
