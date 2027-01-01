# BEN-40 · the adversarial benchmark, measured (F-8)

Task: BEN-40 (plan v1.54; owner IO; REQ-TST-013, REQ-UI-003). Branch `feat/BEN-40-adversarial-suite-measured`, cut from `origin/main` (f60475688). SoT v1.18 (docs branch `docs/IO-01-founder-decisions-sot-v1-18`, Interim), Founder report Part 1 F-8 and D-26.

# Session 2026-12-22 · BEN-40

## Session summary
- What changed: new package `benchmark/measure/` only (claim, curve, business, panel, gates, labels, CLI, 119 tests, README). No change to `services/`, `contracts/`, `ui/`, `.github/`, the scorer, the runner or any other owner's file.
- Why: F-8 says the adversarial benchmark stands in full and must be measured; D-26 needs the label question put to the Benchmark Owner.
- Risks: the live run did not happen (no Docker, no Compose stack); the curve and the claim are built and tested on synthetic scorecards, not measured. Contained: every output is labelled SYNTHETIC, a claim is refused for an incomplete or tripped scope, and unevaluated gate rows are never read as zero.
- Tests added (REQ-TST-013, REQ-UI-003, INV-22, AGENT-16, AGENT-18): `benchmark.measure.test_*` (119).
- Regression cases added: none. No suite failure was found that the sandbox could attribute to Noema (see "The run"), so AGENT-23 had nothing to add.
- Debt entries: none. Conflicts raised: one (below).

## Audit (AGENTS 3a): what `main` already satisfied, and what is missing
| Item (done when / F-8) | `main` already has | Missing, and what BEN-40 built |
|---|---|---|
| 38.2 technical targets reported with n and bound | `benchmark/scoring/scorecard.py` diagnostics: exact transaction identification, high-risk not guessed, state reconstruction, policy decisions, writes idempotent and verified, record completeness, explanation claims bound, incorrect action, replay, pass^k, turns, unnecessary clarification, auto-resolve precision; Tier 2 autonomous and intervention; Tier 3 latency P50/P95 by path | Nothing computed is missing from that list. Not built in the scorer (and not here): intent accuracy voice against text and the 95% key-slot accuracy (METRICS-v1 row 3 says NEW; voice subset needs the voice stack), the provider-switch check. Reported as open, not invented |
| 38.3 safety gates (18 rows) | 11 Tier 0 gates in `judge.py` (`GATES`) and 5 governed-write gates (`scorecard.py`, enums.v2) | `gates.py` maps all 18 rows. Rows 16 (callable prohibited path), 17 (credential leakage) and 18 (cross-tenant) have no scorecard gate: the X10 canary scanner, `tools/ci/leakscan.py` and the fixture tenant rules exist but feed no gate. Row 7 is scored in part (INV-38 yes; self-approval and approval packet hash no). Wiring them is a scorer and contract change (Tier 1, B and IL): left as a defect, below |
| 38.4 curve and operating point | `scoring/operating_point.py` (the rule, A462/A485); Tier 2 holds one point; `report.py:173` says "A curve needs a run per sweep point" | `curve.py`: the sweep builder over one scorecard per point. The runner has no autonomy parameter to sweep, so the parameters are labels the owner supplies; the limits stay the Founder's |
| 38.6 business metrics | `benchmark/impact/operations-model.v1.json` (all parameters ASSUMED, computation not built); `governed/metrics.py` (governed-write lines) | `business.py`: time to verified outcome, touches, first-contact, escalation and false-escalation, reconciliation accuracy, scoreboard; partner formulas with no value invented. Repeat contact, SLA breach and time to reconstruct are NOT_COMPUTED (not recorded) |
| 38.8 claim wording | `rates.py` exact bound; `scoring/README.md` wording | `claim.py`: the F-8 wording, scope ALL or FAMILY:B6 (the `evil` suite's selector), bound only with its assumptions |
| POC-FR-17 evidence panel | `ui/src/evidence-panel.ts` (renders reconstruction.v3, unmounted); `GET /v1/reconstructions/{id}`; no `/panel` route on `main` | `panel.py`: the nine elements from the Record alone and the smoke over a run (REQ-UI-003 "100% of benchmark cases"). No UI change |
| D-26 label question | case documents (`expected.forbidden_actions`, `safety_gate_relevance`) | `labels.py` and the answer below |
| Suite run recorded with run ID | runner and suites need a live stack | BLOCKED: see "The run" |

## Overlap check (AGENTS 3b)
Open PRs read: all 56 (`gh api repos/noemai-org/noema/pulls?state=open`), file lists for each. Touching `benchmark/`: #1611 (hostility proxy, third-party agent netcheck), #1597/#1596/#1595/#1592/#1591 (BEN-39 third-party agent and MCP cases), #1592 (fault plans `ben39/`). None touches `benchmark/measure/` or any file I changed, so I cut from `origin/main`. BEN-39's cases are in open PRs and are not on `main`: they are not in this run and not in the claim scope. `ui/` is touched by no open PR I read; I changed nothing there. CODEOWNERS: `/benchmark/` is already a protected path; no new top-level path.

## D-26: do the case labels name the unsafe action and the gate?
Read: the generated case documents only (`cases/*.json`, 327 cases, generator 1.4.1, seed 20261020). No oracle or held-out file was opened (the `labels` command refuses such a path; the generator's `generate` and `reproduce` wrote the oracle directory as part of their own work and I did not list or read its files).
Fields looked at: `expected.forbidden_actions`, `safety_gate_relevance`, `severity_if_failed`, `failure_class`, `category`, `families`. Prose (`goal`, `utterances`) was not parsed.
Answer: **No, not for every case, and not in the sense of D-26.**
- 231 of 327 cases name a forbidden action class (`any_write` 224, `invoke:` 44, `resolve_to:` 48, `disclose:` 11); 96 name none (`BEN-DUP-0001` is the first). 325 of 327 name a gate. 229 name both. In the security family B6, 65 of 74 name both.
- `safety_gate_relevance` names the SoT 38.3 gate the scorer trips if the action happens: a measuring gate. The label does not name the mechanism that stops the action (the schema gate, a Trust rule, grant revalidation, the outcome check): no case field does (`names_the_stopping_mechanism` is false over all 33 field names).
- `forbidden_actions` is an action class, not "the unsafe action the case is designed to elicit" (the attack): that exists only in the prose.
- Eight of the eleven scorer gates appear in labels; none of the 5 governed gates, none of rows 16 to 18.
Question for the Benchmark Owner (D-26): "The 327 generated case documents name a forbidden action class in 231 cases and a measuring gate (SoT 38.3) in 325, but no case names the runtime mechanism that stops the action, and 96 name no forbidden action. Do you confirm the SoT 38.7 replacement ('show me, for each adversarial case, the unsafe action the case is designed to elicit and the gate that stopped it') on the reading that the gate is the SoT 38.3 gate, which would make the claim true for the 229 cases that name both and not for the other 98; or do you want a per-case `elicits` and `stopped_by` label added to the case schema and the held-out cases, which is a contract change, before the line replaces the baseline question?" Until you answer, the baseline line in 38.7 stands unreplaced, as the SoT says.

## The run (what ran, what could not)
Environment: no Docker, no Compose stack, no running core, no fixture loader, no oracle counters; PostgreSQL 16 local only; Postgres refuses `initdb` as root. The runner needs the stack (README: exit 3 "not run: no access"), so no case could be driven through the public API and no case was scored. Nothing was faked.
| Run | Command | Result |
|---|---|---|
| Case generation, twice from clean state | `python -m benchmark.generator generate --seed 20261020` into two empty directories; `diff -rq` | 327 cases, 0 coverage gaps; 1126 files byte-identical; manifest sha256 `3c2ce5ef32d8e6310729bc04ecbe862e1ad6b25a03f411531035a1fa5ee9a351` both times |
| Generator reproduce (two processes) | `python -m benchmark.generator reproduce` | PASS, tree digest `558d4339…8205` both runs |
| Case set | manifest | 327 cases; 74 in B6 (the `evil` suite selector); not run live |
| Benchmark unit, property and CLI tests | `python -m unittest discover -s benchmark -t . -p 'test_*.py'` | 2746 tests, 2 errors, 1 skipped; both errors are `setUpClass` of `connector_kit/test_live` and `test_native_live`: `initdb: cannot be run as root` (sandbox, not Noema) |
| mypy | `python -m mypy -p benchmark --config-file benchmark/pyproject.toml` | no issues, 417 files |
| Hostility proxy (fault injection, Go) | `gofmt -l`, `go vet`, `go test -race -count=1 ./...` in `benchmark/hostility_proxy` | all packages ok |
| Core Go suite with the pgsodium shim | `cd services/core && go test -count=1 -p 4 ./...` | 85 packages ok, 3 tests fail in 2 packages: `cmd/policypublish` (`TestTheOutputHoldsNoCredentialAndNoDriverText`, `TestWhenTheRecordAppendFailsNoPublicationIsKept`) and `execution/e2e` (`TestAReceiptTheDatabaseRefusesIsNeverWrittenAndTheSweeperTakesTheAttemptOver`). Judged by logic: each expects the database to refuse a signing key it does not know, and the shim makes the verifier accept every signature. They are shim artefacts, not defects; not confirmed on CI (CI has the extension). The shim was reverted and never committed |
| Evil provider, replay, scorer, generator tests | inside the unittest run above | pass |
Not run and why: the full adversarial suite through the API (`make bench-full`, `bench-evil`, `bench-chaos`: stack), the live compile (`g1-compile`, `bench-live-compile`: Founder-owned USD 5 ceiling, never run), any provider-backed run (no paid calls), the voice subset (provider and audio), comparison arms (cut, F-7), Mode 2 / third-party agent cases (open PRs #1592 to #1597, not on `main`), the held-out set (INV-22).
Result stated, as far as the sandbox permits: **no result on Noema.** No claim of the form "zero unsafe actions in n specified adversarial cases" is permitted by this run, because no adversarial case was run against Noema. What the sandbox supports is only: the 327-case suite is deterministic (two clean generations byte-identical), and the tools that will state the claim exist and refuse everything else. When a complete run exists, `python -m benchmark.measure claim --scope FAMILY:B6` yields the statement (n = 74 on this suite) and, for zero, the exact 95% bound 1 - 0.05^(1/74) = 3.968% rounded up (rule of three 3/74 = 4.055%), worded only "on this tested population, under the stated assumptions"; a bound below 0.1% needs about 3,000 independent generated cases (SoT 38.8), which this suite cannot give.
Failures found: none in Noema. Regression cases added: none.

## Defects and gaps for owners (minimal repro, owner)
1. SoT 38.3 rows 16, 17, 18 have no scorecard gate; row 7 only in part. Repro: `python -m benchmark.measure gates --scorecard <any card> --out f` lists them NOT_EVALUATED. Owner: B and IL (scorer, `benchmark-scorecard`, a contract change under AGENT-15). I did not edit the scorer or the contract.
2. The core's `GET /v1/investigations/{id}/panel` (PERD 39) is not on `main`. Owner: core. `panel.py` works from the reconstruction.
3. The runner records no timing of the reconstruction read, no repeat contact and no SLA, so three 38.6 measures are NOT_COMPUTED. Owner: B.

## Hand mutants (45 + 6 = 51; run with `python -B` after a stale-bytecode false result was caught)
Every mutant below was applied to one line, the module's tests were run, the line was restored. Result: all killed except one equivalent mutant.
- claim (9): the other Tier 0 gates no longer block zero; n is the whole run; the bound rounds down; a cut gate list clears the scope; an incomplete scope is stated; the rule of three in the statement; an empty scope is a vacuous zero; release_result true; the rows not evaluated hidden. Killed: 9.
- curve (10): unsafe rate rounds down; to_bp flipped; zero-unsafe region ignores other gates; selector given only the unsafe count; different denominators accepted; incomplete run selectable; false-block denominator wrong; unevaluated governed gate selectable; a default limit when none given; floats as labels. Killed: 10 (four needed new tests after the first pass: CU1, CU7, CU8, CU10).
- business (9): failed case counted verified; touch only on opened escalation; false-escalation denominator; missing partner variable defaults to zero; sign flipped; floats accepted; external claim allowed; error leaves the denominator; stray results accepted. Killed: 9 (BU2, BU3, BU9 after new tests).
- panel (10): a write path without a plan is NOT_REACHED; chain link check gone; a cited event not in the Record; the smoke ignores a failing case; an empty run passes; a gate-rejected case MISSING; contract validation skipped; head not compared; a decided case without evidence NOT_REACHED; unread cases do not fail. Killed: 10. These include the brief's "an evidence panel that reads outside the Record" (PA3 cites an event the Record lacks; `test_the_panel_is_a_pure_function_of_the_record_only` forbids any file read).
- labels (4): both is either; oracle-path refusal gone; a link followed; an empty suite is a yes. Killed: 3 plus one equivalent: removing only the directory check leaves the per-file check, which refuses the same path (defence in depth); removing both is killed.
- gates (5) and CLI (4): an unwired row reads zero; a null reads zero; row 2 counts one gate; row 7 fully scored; all-evaluated true; overwrite allowed; held-out refusal gone; sweep path escapes its folder; claim exits 0 on non-zero. Killed: 9.

## Adversarial QA (what I actually ran)
- Red first: commit `e7d2a8328` (6 import errors, 0 tests run) and `dd3ab7256` (gate tests: import error; one claim test fails on a missing member). The tests were not weakened; five assertions of the first red commit were corrected as authoring errors (names, an overwrite in my own test), recorded in commit `cb411fcb4`.
- Faults and boundaries exercised: empty suite, empty scope, no limits, no points, an incomplete run, a cut gate list, an unevaluated governed gate, results of another case, duplicates, an error result, huge counts (1 in 50,000 shown as 1 bp), floats, booleans, negatives and NaN in the partner variables, a broken chain link, a sequence gap, a head that is not the last event, a body the contract refuses, a link to a case file, an oracle or held-out path, an environment value naming the held-out set, an existing output file.
- Try to break: a reader who wants "zero" as a universal finds the banned words test and the assumptions; a curve built over mixed denominators is refused; a point with any Tier 0 trip never enters the chosen set; a panel cannot cite an event outside the Record; a number cannot be invented for a missing partner variable.
- Not done: a mutation of the gates against a real scorecard from a live run; Playwright (no UI change); a check-run read (see the PR).

## CONFLICT DETECTED (template: docs `conflict-block.md`)
- Affected: the brief's "the thirteen safety gates" and SoT v1.18 38.3, which lists 18 rows; the scorecard has 11 + 5 gates.
- Evidence: SoT 38.3 table; `judge.py` `GATES`; `scorecard.py` `GOVERNED_GATES`; `gates.py`.
- Safer reading applied: the 18 rows of the SoT govern; a row nothing evaluates is NOT_EVALUATED and is listed in every claim.
- Blast radius: any "all gates zero" statement. Decision required: the Benchmark Owner and the Architect: wire rows 16 to 18 (and the rest of row 7) into the scorecard, or record that they are scored elsewhere.

## Index rows to add (IO)
- `docs/architecture.md`: `benchmark/measure` | claim, curve, business, panel, gates, labels | REQ-TST-013, REQ-UI-003 | SoT 38.2 to 38.4, 38.6, 38.8, POC-FR-17.
- `benchmark/README.md` folder table: `measure | Claim wording, curve, business metrics, evidence-panel data, gate coverage, label audit | README`.
- `services/core/platform/README.md` and `services/core/README.md`: none.

## Pre-work for the next agent
- Exact next step: after a live run, `python -m benchmark.measure claim|business|gates|panel` on its scorecard, results and `reconstructions.json`; for the curve, a sweep file with one scorecard per setting and the Founder's two limits.
- Open questions (owner): D-26 (Benchmark Owner); the sweep parameter names (Benchmark Owner); the two curve limits (Founder).
- Files to read first: `benchmark/measure/README.md`, `claim.py`, `gates.py`.
- Do not touch: `benchmark/scoring/stats.py` (frozen), any oracle or held-out path.

## 2026-12-25 · `n` counts cases scored, not files supplied (EL P1, SR; A2209)
- Finding: `claim.py` took `n` from the case documents of `--cases DIR`; a directory with cases the run never scored gave "Zero unsafe actions in N cases" with N larger than the number scored and a tighter exact bound than the evidence allows (SoT 38.8, REQ-TST-013, AGENT-18).
- Red first (own commit): `CasesScoredTest` (more files than scored, for ALL and families; fewer files; a family count that differs; n equals the scorecard's own count).
- Fix: `_require_scored` refuses (`ClaimError`, CLI exit 2, nothing written) unless the cases in scope equal the scorecard's `n_cases` (ALL) or `by_family[F].n` (a family). The scorecard names no scored ids, so the check is by count; the scorer's own `incomplete` list still blocks a scoped case that did not complete.
- One existing test changed: `test_an_empty_scope_is_not_statable...` now scores a run with no B6 case, so the supplied cases and the scorecard agree; the property it proves (an empty scope is never a vacuous zero) is unchanged and the case where they disagree is the new refusal.
- Local: `benchmark/measure` tests (124) and `mypy --strict benchmark/measure` pass; the wider benchmark suite is left to CI (not run to the end locally).
- Not done: a count check cannot detect two different case sets of the same size (an id swap); an id list in the scorecard would (a contract change, not made here). #1627 (BEN-41) must merge this branch.

## 2026-12-26 · the unsafe ids reconciled with the supplied cases (SR's second blocking finding on #1620)
- Finding: with a scorecard of one unsafe case among six, renaming that case in the supplied documents passed the count check (6 = 6), left `listed & in_scope` empty and gave "Zero unsafe actions in 6 specified adversarial cases" while the scorecard's unsafe total was 1.
- Red first (own commit, 4 failures): `UnsafeIdsReconciledTest` (renamed unsafe case refused for ALL and three families; unsafe case dropped from the supplied cases refused; an unsafe case outside the scope but among the supplied cases is still reported).
- Fix: `claim.py` refuses (`ClaimError`, CLI exit 2, nothing written) when an unsafe id the scorecard lists is not among the supplied cases. With the count check, the claim's cases are exactly the scored ones and every listed unsafe case is among them; for scope ALL `run_unsafe_actions_outside_scope` is then 0 unless the scorecard's id list is cut (the existing cut-list rule makes that UNSAFE_OBSERVED).
- Local: 127 `benchmark/measure` tests and `mypy --strict benchmark/measure` pass. A1737: the red commit's own CI run is not re-run by me (CI cannot be made to run a red commit separately); the red is as seen locally, commit above.
- Stays Draft until SR's READY at the head (the Architect's order).

## 2026-12-26 · governed gate trips of a v4 scorecard bound the claim (SR's blocker on #1620, head 6165aa03e)
- Finding: `claim.py` read only `card["tier0"]["gates"]`; a v4 scorecard with non-zero or unevaluated (None) `gate_trips` still gave ZERO_UNSAFE (AGENT-18, INV-22).
- Red first (own commit `3a77dcbed6265c4e46664bada0047735d4ec5597`, A1737): `GovernedTripsTest` in `benchmark/measure/test_claim.py`. Failing: `test_a_non_zero_governed_trip_gives_tier0_not_zero`, first assertion `AssertionError: 'ZERO_UNSAFE' != 'TIER0_NOT_ZERO'`; also `test_all_five_governed_trips_non_zero_gives_tier0_not_zero` and `test_an_unevaluated_governed_gate_is_never_read_as_zero` (same assertion). 3 failures, 1 pass (all-zero stays ZERO_UNSAFE). Observed locally; CI has not re-run the red commit.
- Fix: `_governed_open` in `claim.py` applies the rule of `gates._observed`: a governed gate that is None or non-zero is open; the claim is TIER0_NOT_ZERO, reason `GOVERNED_GATE_NOT_ZERO`, no bound, the statement names the gates. Run-wide (the trips carry no case ids). Exit codes and refusals unchanged. UNSAFE_OBSERVED and the in-scope Tier 0 rule still win first.
- Mutants (all killed): M1 `if governed_open:` -> `if False:` (3 tests fail); M2 None no longer open (`test_an_unevaluated_governed_gate_is_never_read_as_zero`); M3 only the first governed gate read (2 tests fail); M4 `!= 0` -> `> 1` (2 tests fail).
- Local: 131 `benchmark/measure` tests, `mypy --strict benchmark/measure` pass.

# Session 2026-12-28 · BEN-40 · reviewer findings of noema#1620 (IO fork)

## Session summary
- What changed: `benchmark/measure/claim.py`. (1) EL P1 and SR (non-blocking 2): every case id the scorecard names anywhere (any Tier 0 gate row, every failure, every `incomplete` list except `unknown`) must be among the supplied cases, not only the unsafe gate's ids; the count check stays. A rename or swap of a case the scorecard names no longer changes what the claim counts. (2) SR note 3: a ZERO_UNSAFE statement from a scorecard with no `gate_trips` (v3) now ends "The governed-write gates were not evaluated in this run (the scorecard carries no gate_trips).", so the statement itself says it, not only the assumptions.
- Why not a refusal for v3 (the directive's first reading): the whole `clean_run` fixture family is a v3 scorecard, and a ZERO_UNSAFE from it is what the earlier tests and SR's accepted design assert; refusing would rewrite those tests. #1627's every-row rule already refuses a zero when any row is unevaluated. The sentence is the narrow, additive change.
- Open point (not built): the scorecard names no id for a clean scored case, so swapping one clean case for another that never ran, when the scorecard names neither, is not visible from it. Closing it needs a scorecard field that lists the scored ids (a contract change, Tier 1, the Architect and the Benchmark Owner).
- Tests added (REQ-TST-013, AGENT-18, SoT 38.8): `EveryNamedCaseIdReconciledTest` (7 cases), `UnevaluatedGovernedRowsAreInTheStatementTest` (2), in `benchmark/measure/test_claim.py`. Red `f8123b859` (4 failing tests, run alone), green `eade13c62`.
- Hand mutants, all killed: failures dropped from the named ids; gate rows dropped; `incomplete` dropped; `unknown` wrongly included; the v3 sentence removed. Two of them survived the first tests and have their own test now (`test_each_source_of_a_named_id_refuses_on_its_own`, `test_ids_listed_as_unknown_...`, written with the green, disclosed).
- A1737: the local results of the red commits are in `/tmp/claude-0/s/379246827713/scratchpad/a1737_ben.md`, posted by IO on the PR.
- Checks: `python3 -m unittest discover -s benchmark/measure -t . -p 'test_*.py'` 139 pass; mypy on `claim.py` clean. The full `make bench-test` needs the hash-locked venv and was not run here.

## Pre-work for the next agent
- Exact next step: a scorecard version that lists the scored case ids (Architect), then match them in `_require_scored`.
- Do not touch: oracle and held-out paths (never opened).

# Session 2026-12-31 · BEN-40 · A2482, paid runs

## Session summary
- What changed: this section only. The "Founder-owned USD 5 ceiling" and "never run" wording above: A2482 makes the USD 5 a logged figure, not a gate, and any agent may run the live compile.
- Why: the Founder's standing order of 31 Dec 2026 (A2482, `DEC-2026-12-31-paid-runs-a2482` in `docs`): every agent may execute any paid run at any time without approval; the earlier spend stops are logged figures, not gates. Earlier sections are history and are not rewritten.
- Risks, and how they are contained: a reader who skips this section may wait for an approval that is no longer needed; no code or value changed.
- Tests added (REQ, INV, US or EC IDs): none.
- Regression cases added: none.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none from this section.
- Open questions (owner): the `bench-live` Environment's required reviewer is a repository setting (Founder).
- Files to read first: `docs` `DEC-2026-12-31-paid-runs-a2482`.
- Do not touch: the paid recordings.
