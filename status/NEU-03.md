# NEU-03 · the candidate read speaks v2 and v3 only, and its units are the pack's

Date: 2026-12-17 · Owner: C2 (rulings A1385, A1398) · Status: model-client half and the core's unit and amount checks done; the last-four and magnitude shapes, the payload guard's masks and the port types are not (below)

This file records what was done and what was not. It defines no requirement, contract or decision. The inventory it builds on is `status/NEU-01.md` (noema#1518).

## Done

| Part | What changed |
|---|---|
| `services/model/noema_model/evidence/client.py` drops the v1 path | `build_request`, `parse_response`, `_candidate`, `_surface` and the constants of the v1 contract (`SCHEMA_VERSION`, `SURFACE_MAX`, `DIRECTIONS`, `_CURRENCY`, `_LAST4`, `_CANDIDATE_KEYS`, `_REQUIRED_CANDIDATE_KEYS`, `MAX_MINOR`) are gone, and so are the two v1 exports of `noema_model.evidence`. The one integer bound left is `MAX_INTEGER`, the maximum of money.v2 `MinorAmount`, which candidates-response.v3 holds for an INTEGER attribute. A client built without the pack's ranking and attribute table refuses to read (`CandidateSourceError`) and sends nothing: it was the v1 call. Production wiring (`understanding/compiler/wiring.py`) always passes both. |
| Model tests | `tests/test_evidence_client.py` (transport, mutual TLS, the pipeline, the drop-the-filter mutation test) now runs on the v2 request and v3 answer of a test pack; the v1-only cases (v1 fixtures, v1 constants, v1 property tests) are replaced by their v3 equivalents or already exist in `tests/test_evidence_client_pack.py`. New: `tests/test_evidence_client_v3_only.py` (no v1 name left, the integer bound is money.v2's, no pack means no read, the whole client names no attribute, currency or industry word). |
| `services/core/platform/candidatefields/table.go` | The table reads the pack's `units[]` (`Units()`, `HasUnit()`). `candidatefields.CurrencyOK`, which decoded through the generated money.v1 enum, is removed; the table's quantity and unit checks use the pack's units. A pack with a quantity or unit field and no `units[]` is refused at load (`ErrTable`): without a declared unit the field cannot be checked. A unit code must have the form pack.v3 gives. |
| `services/core/evidence/candidates_api/reader.go` | `currencyOK` and `moneyOK` no longer decode `MoneyV1CurrencyCode` or `MoneyV1Money`: a unit is valid when the pack declares it, an amount when it is a whole minor amount within the bound money.v2 gives. A test reads that bound from `contracts/schemas/money.v2.json`. |
| `services/core/orchestrator/portadapters/trust/candidates.go` | Same leak, same fix, not named in the order: the stored intent's unit decided the amount filter through `MoneyV1CurrencyCode`; it now asks the node's field table (`HasUnit`). For a pack whose units are the old enum the behaviour is the same. |
| Consumer contract | `tools/codegen/consumer/*.json`, `services/core/internal/contracts/consumer_test.go` and `services/model/tests/test_contracts_consumer.py` now record candidates-request.v2 and candidates-response.v3. Both sides use the one test pack of `platform/candidatefields/fieldstest`, which the Python side reads as data. |
| Test literals | The synthetic unit of the candidate-read tests is `UAA`, declared by the test pack. `NGN` is gone from the reader, trust, labeller, ranker, ownership, reconstruct and payload-guard tests and from the guard's comments. |

Baseline: 4,249 findings in 559 files before, 4,172 findings in 554 files after (`--write-baseline`; no count rose; no exemption added).

## Not done, and why

| Part of the order | State | Reason |
|---|---|---|
| The last-four shape (`lastFourRe` in `reader.go`, `suffixShape` in `candidatefields`) from the pack | **Not done.** | The pack's `candidate_features` row has `source_role`, `key`, `value_type`, `filter`, `values` and no member for the length or form of a container suffix. The member would be a pack.v3 change (AGENT-15) and the value would go in `packs/fintech_v1.json`, which noema#1516 modifies (A1386). Needs a ruling: add an optional member to the row, and set it in the fin pack after GW1. |
| The maximum amount from the pack | **Re-sourced, not moved.** | The pack has no member for a magnitude. The bound is now money.v2's `MinorAmount` maximum, which is a universal contract number, not an industry one; a test pins it to the schema. |
| `record/payloadguard` "stops using money.v1, the max minor amount, last-four and the NGN masks" | **Reworded, not changed.** | The package never used money.v1, a maximum or a last-four rule: its money shape is any three capital letters and an amount, and a test already proves it names no currency. Its four `NGN` findings were examples in comments; they are `UAA` now. Left: `customer` 18 times and `ledger` once in `guard.go` (`customer-visible text`, `execution/ledger`; both generic words per BD-02 and the grant-and-spend table), `Limit = 4` (a digit-run bound that is universal today) and the A331 money exemption, which is relayed and not committed (NEU-01 Q6 and Q7). |
| `reader.go` `forbidden_import` | Waits for NEU-02. | The reader's port types are `adapters.Candidate` and `adapters.TransactionQuery`; their names (`AccountRef`, `Direction`, `Counterparty`, `Currency`) are NEU-02, held until GW1 merges (NEU-01 Q13). |
| Mark candidates-request.v2 legacy | Not done. | It is live for time-bounded kinds (NEU-01 Q1). The model client now uses it as its only request. |
| Trust-side tests that still name `customer` or `fin` | Not touched. | Generic words (BD-02) or part of NEU-07. |

Two tests of the generated money.v1 type were removed, not weakened: the reader no longer decodes through it, so `TestTheGeneratedMoneyTypeRefusesTheNonIntegerAndOffEnumWireForms` pinned the generator and no code of the repository, and `TestTheAdaptersEnumsAreTheContractsOwn` pinned the v1 enums of a function (`candEnumsOK`) that no longer exists. The reader's refusal cases they stood beside are kept, on the pack's units.

## Open questions (Founder or Architect)

- Q15 (new): may an optional member for the container-suffix form (and one for a magnitude bound) be added to the `candidate_features` row of pack.v3, with a version bump, a migration note and regenerated models (AGENT-15)? Without it the last-four shape stays in core.
- Q16 (new): a pack with a quantity or unit field and no `units[]` is now refused at load. pack.v3 calls `units` optional. Is that tightening wanted, or should the core refuse only when it meets a unit it cannot check?
- NEU-01 Q1, Q6, Q7, Q13.

# Session 2026-12-17 · NEU-03

## Session summary
- What changed (PR links): see the pull request that carries this file.
- Why: ruling A1385 and the A1398 order (neutrality).
- Risks, and how they are contained: a pack that declares a quantity and no unit no longer loads; fintech declares its unit, acct declares no quantity, and the test that loads the real packs is in the suite. The fin and acct candidate reads run through the same tests as before.
- Tests added: `services/model/tests/test_evidence_client_v3_only.py`, `platform/candidatefields/table_test.go` (units), `evidence/candidates_api/units_test.go`, `orchestrator/portadapters/trust/currency_table_test.go` (REQ-CTX-006, INV-14, AGENT-04).
- Regression cases added: hand mutants (`unitOK` always true; `HasUnit` true for any three letters) fail the new tests.
- Debt entries: none.
- Conflicts raised: none. The order says take the last-four and magnitude from pack data; the pack has no such member, so it is reported (Q15) and not invented.

## Pre-work for the next agent
- Exact next step: after GW1, set the container-suffix form in the fin pack once Q15 is ruled; NEU-02 then renames the port's field names and removes `reader.go`'s `forbidden_import`.
- Open questions (owner): Q15, Q16 (Founder or Architect).
- Files to read first: `services/core/platform/candidatefields/table.go`, `services/core/evidence/candidates_api/reader.go`, `services/model/noema_model/evidence/client.py`.
- Do not touch: the files in noema#1516's diff until it merges.

# Session 2026-12-19 · NEU-03 · the G1 stack run after noema#1520 (ruling A1543)

## Session summary
- What changed (PR links): this section only. No code, test, contract or pack file.
- Why: the order was to run `bench-g1-stack` on a head that includes noema#1520 and record IDENTICAL, or why not. A1543 says do not dispatch again and read the run.
- The run: [50454479770](https://github.com/Noemai-org/noema/actions/runs/50454479770), `workflow_dispatch`, ref `main`, head `5848e8d7bfa937b9e7b8225f03313eed17ae4d1c` (includes noema#1520, merged 2026-12-17 17:58 UTC at `4bdc4c848`), inputs `mode: full`, `max_body_bytes: 32768` (A1482, A653), run id `neu03-identical-c2-b`. Conclusion: success; job `g1-stack` and job `joblog-scan` both success; 27 steps success, 3 skipped (the opt-in browser checks).
- The reference: run [49485967342](https://github.com/Noemai-org/noema/actions/runs/49485967342), head `652c0a99b8e00cf37abd45c9ac4355aa28f8c9d3`, 2026-12-15, before noema#1520, same `max_body_bytes` (32768), same seed (20261020), success. It is the last successful run before NEU-03 merged. I chose it as the reference; no earlier instruction named one.

## Result: IDENTICAL, with what the word covers

- **The workflow's own verdict, both runs:** `IDENTICAL: 5 identical, 0 different, 0 not comparable, of 5 selected` (leg A against leg B of each run; `replay.log`). `LEG_REPLAY: 0` and `REPLAY: 0` in both. The new run's leg ids are `neu03-identical-c2-b-a` and `-b`, commit `5848e8d7b`.
- **Across the two runs (my own comparison, from the two job logs):** the 134 lines of the runner, scorer and replay log groups (`runner.log`, `scorer-b.log`, `scorer.log`, `replay.log`) are identical after I remove the timestamps, the run id, the host epoch and uptime, a process id and a temp directory name. The result lines (15 `RECORD` and `CASE` lines, `COMPLETE`, `Tier 0`, `Cases`, `Refused safe`) are byte-identical without any normalisation of their own content: five cases (BEN-CLEAN-0001, -0014, -0027, BEN-TMO-0001, -0018), each `expected` equal to `observed`, each classification and effect list equal, the Record event counts per case equal (for example `CONTEXT_SNAPSHOT_SEALED=1`, `STATE_RECONCILED=1` for the clean cases), `COMPLETE: 5 of 5 cases completed, 0 errors, 0 excluded`, `Tier 0: all 11 gates at zero`, `correct terminal handling: 5 of 5`, `Refused safe: 0 of 5`.
- **So:** the five-case G1 selection reaches the same decisions, classifications, effects and Record event counts on a head that includes noema#1520 as on the head before it.

## What this does not show (stated plainly)

- It is five cases (`benchmark.replay.g1_inputs.CASES`), not the suite. A sixth case that covers US-01 or US-06, BEN-CLEAN-1007, is a named open exclusion in the workflow.
- It is a run of the generated layer on a synthetic clock. It is not evidence for G1 or any gate by itself (the workflow says so for the opt-in parts, and no gate record is written here).
- I compared the job logs, not the uploaded artifacts: the artifact download redirects to a host this session's network does not allow (`productionresultssa4.blob.core.windows.net`, HTTP 403). The workflow's own `Leak scan` and `Result` steps passed on the uploaded files, but I did not read them.
- The head also carries every other merge since 15 Dec (NEU-04, NEU-05, NEU-07 and more). This run shows the whole of main unchanged for these five cases; it does not isolate noema#1520 from them.
- Run 50349814902 (head `a87fadd2e`, 2026-12-18, success) was dispatched by someone else with inputs I do not know. I do not count it.
- My first dispatch (run 50348217344) was cancelled before any job ran, most likely replaced in the workflow's one-at-a-time concurrency group.

## Pre-work for the next agent
- Exact next step: none for this check. NEU-02 waits for noema#1516 to merge.
- Open questions (owner): none new.
- Files to read first: `.github/workflows/bench-g1-stack.yml`, `benchmark/replay/g1_inputs.py`.
- Do not touch: the files in noema#1516's diff until it merges.
