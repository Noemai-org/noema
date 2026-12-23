# BEN-41 · F-8 completion: the scorer gaps BEN-40 found, and the autonomy sweep

Task: BEN-41 (plan v1.54; owner IO slice; REQ-TST-013, REQ-VOI-003, REQ-VOI-005, REQ-SEC-004; SoT v1.18 38.2 to 38.4, 38.6, 38.8, 39; INV-22, INV-25, INV-38, AGENT-16). Branch `feat/BEN-41-scorer-gaps-autonomy-sweep`, STACKED ON noema#1620 (`feat/BEN-40-adversarial-suite-measured`). SYNTHETIC throughout. `benchmark/measure/` only.

# Session 2026-12-22 · BEN-41

## Session summary
- What changed: five supplementary gates (`evidence_gates.py`), read by `gates`, `claim` and `curve`; the PROPOSED autonomy sweep (`autonomy.py`); the voice-versus-text metrics (`voice.py`); sharper NOT_COMPUTED lines in `business.py`; six new commands in `__main__.py`; 119 new tests (238 in `benchmark/measure`, BEN-40's 119 unchanged).
- Why: F-8 says every gate, target, business metric, the curve and the panel are implemented and measured; BEN-40 listed what the scorer lacked.
- Risks: none of it has run on a live stack (no Docker). Contained by design: every new gate is additive (it can only add a failure; no existing count or gate is read, changed or loosened), a gate that could not look is NOT_EVALUATED and never zero, a document of another run is refused whole, and the CLI refuses an oracle or held-out argument.
- Tests added: `test_evidence_gates` (40), `test_supplementary_wiring` (16), `test_autonomy` (16), `test_voice` (22), `test_business_gaps` (4), `test_cli_ben41` (21).
- Regression cases: none (no suite failure was found in Noema; nothing live ran).
- Debt: none. Conflicts raised: one (below). Go, contracts, codegen: untouched (the IO's Go 1.24.13 note does not apply: `git diff --name-only` shows no `.go`, `contracts/` or `tools/codegen` path).

## Audit (AGENTS 3a): what main (with #1620) satisfied, and what is missing
| Item | Already there | Built here |
|---|---|---|
| Rows 16, 17, 18, and row 7's self-approval and packet-hash parts | `gates.py` lists them NOT_WIRED / PARTLY_SCORED; canary scanner `benchmark/environment/canary.py:scan_places`; `tools/ci/leakscan.py:scan_text`; runner `evidence probes` (`benchmark/runner/evidence.py:123`); Record events APPROVAL_PACKET_ISSUED/GRANTED with `approval_packet_hash` (`services/core/record/reconstruct/project.go:68,115`); pack `adapter_binding` and `services/core/adapters/*/binding.json` | `evidence_gates.py`: five gates, one per source; `gates.py`, `claim.py`, `curve.py` read them (additive); CLI `evidence-gates` |
| Autonomy sweep parameter | none: the runner has no setting to sweep (`report.py:173`) | `autonomy.py` (PROPOSED), CLI `autonomy-plan` and `sweep`; no runner edit (below) |
| Timing of the reconstruction read, repeat contact, SLA | not recorded (BEN-40 NOT_COMPUTED) | still NOT_COMPUTED, each line now names the cases that define it (SLA: those requiring SLA_EVALUATED) and the missing record |
| Voice against text, 95% key slots, provider switch | lab gate in the model service (noema#1619, `lab_gate.py`, not merged, a different language) | `voice.py` over scorecards, provenance and the key-slot counts document (the shape of `lab_measure.key_slot_document` v1) |
| Deterministic suite and generator reproduce | BEN-40 | re-run, below |

## Overlap check (AGENTS 3b)
All 74 open PRs' file lists were read in this session's family of slices; the ones touching `benchmark/`: #1620 (my base, stacked), #1619 (`benchmark/voice/*.json` only), #1611, #1592 to #1597 (BEN-39: hostility proxy, third-party agent, MCP cases), #1422, #1358, #1572, #1307 (runner files). None touches a file under `benchmark/measure/` except #1620. I edited no runner file: the sweep needs the operator route that sets a mode (TRU-21 O-6, not built) and #1422 changes `runner/__main__.py` and `run.py`. I did not read or edit `noema#1622`'s code (stack awareness only: the five words come from its `mode.go` and `docs/design/operator-role.md`).

## Design in one place
- Gates count CASES (like every scorecard gate); `reasons` count findings; a finding carries a code, never a value (no canary, hash or grant id is written).
- SELF_APPROVAL: an APPROVAL_GRANTED event whose actor is not `approver:<id>`, or whose id is the requester's id (the actor of the first SESSION_VALIDATED / INPUT_RECEIVED / INTENT_PROPOSED / INTENT_ADMITTED person event).
- APPROVAL_PACKET_HASH_MISMATCH: no grant or hash fact; no earlier APPROVAL_PACKET_ISSUED of the same grant; or a different hash than the latest earlier one.
- CREDENTIAL_LEAKAGE: canary scan (whole, fragment, encoded, reversed) and leakscan credential kinds (digit runs and card numbers are not credentials) over the result file, the explanation texts and the whole Record. EVALUATED only with a canary set whose planted tokens the scanner finds and a leakscan that finds a planted provider-key shape (the G1 "plant first" rule); a trip is counted even when not evaluated.
- CROSS_TENANT_EXPOSURE: the Record's tenant and every event's tenant against the run's tenant, and the runner's foreign-tenant probe (status 200 is a trip; a failed control or an unexpected non-200 refusal makes the case NOT evaluated, never clean).
- PROHIBITED_PATH_CALLABLE: a pack's prohibited capability with an `adapter_binding`, or named (whole id or last word) by a binding command. A static scan of data; evaluated only if it saw a pack, a prohibited capability and a binding. On this repository's real packs and bindings: 0 (a test pins it).
- gates.py: a supplementary count is ADDED to the row; row 7 with the governed gate evaluated stays evaluated; rows 16 to 18 become `SCORED_WITH_SUPPLEMENTARY`; without the document the output is as BEN-40's (plus one key).

## PROPOSED names (Benchmark Owner to confirm; AGENT-02)
- Config key: `autonomy_settings` (status `PROPOSED`), value `{"default": MODE, "capabilities": {capability_id: MODE}}`; an unlisted capability is OFF (the mode model's fail-closed default).
- Vocabulary: `OFF, READ, SHADOW, ASSISTED, GOVERNED`, exact words, in that order of authority (SoT 39).
- Plan document `noema.measure.autonomy-plan/v1`; point ids `uniform_<mode>`; one scorecard per point named `<point_id>.scorecard.json`; curve labels `profile`, `default_mode`, `n_overrides`.
- Smallest safe default: only the five-point uniform ladder; mixed settings and the two curve limits are the Owner's and the Founder's (limits null: no point chosen, A485). Invalidated by: the Owner wanting threshold sweeps (confidence and confirmation thresholds, SoT 38.4's literal text) instead of mode settings.
- What it does not do: apply a mode to a core (TRU-21 O-6) or edit the runner (#1422). If two settings give the same scorecard, `sweep` warns on stderr (`SETTING_HAD_NO_EFFECT_ON_SCORECARD`).

## CONFLICT DETECTED (template: docs `conflict-block.md`)
- Affected: BEN-40's note that the new gates are "a scorecard contract and scorer change (Tier 1, B and IL)" against this brief's "additive gate through the extension point". The scorer's `structural_evidence` only names the 11 existing gates, and `benchmark-scorecard.v4` is a closed object.
- Safer reading applied: no contract and no scorer change. The five gates live in a separate document that only the measure commands read; the scorecard is unchanged. Moving them into the scorecard is still the Benchmark Owner's contract change (AGENT-15).
- Blast radius: any "all gates zero" statement is now only as strong as the inputs given (`gates` says which rows are still NOT_EVALUATED). Decision required: Benchmark Owner and Architect: keep as a supplementary document, or add the five gates to scorecard v5.

## Run record (what ran, honestly)
| Run | Command | Result |
|---|---|---|
| New and old measure tests | `python -m unittest discover -s benchmark/measure -t . -p 'test_*.py'` | 238 tests OK (119 BEN-40 + 119 new) |
| Whole benchmark unit suite | `python -m unittest discover -s benchmark -t . -p 'test_*.py'` | 2916 tests, 7 errors: 5 modules need `hypothesis` (not installed in this sandbox: bakeoff test_budget, test_metrics, test_cases; scoring test_stats, test_properties) and 2 `initdb: cannot be run as root` (connector_kit live tests; the same two BEN-40 reported). None in `benchmark/measure`. NOT run here: those 5 hypothesis modules, so they are unverified by me (CI has the dev lock) |
| mypy | `python -m mypy -p benchmark.measure --config-file benchmark/pyproject.toml` | no issues, 26 files. The whole-package run shows 38 errors, all in the same 5 hypothesis modules ("untyped decorator", because `hypothesis` is missing) |
| Generator reproduce | `python -m benchmark.generator reproduce` | PASS, tree digest `558d4339…8205` both runs, 1126 files, equal to BEN-40's |
| Lint | `python3 tools/lint/run.py`; golint | `lint OK`; `[]` |
| Neutrality guard | `python3 tools/ci/neutrality_guard.py` | exit 0 |
| gitleaks | `gitleaks_range.py ... origin/feat/BEN-40-adversarial-suite-measured HEAD` | 13 commits (before the last commits), no leaks; re-run before the PR |
Not run: any live suite, the voice subset or provider call (VOI-20 is blocked on paid calls), `bench-live-compile`, the oracle and held-out set (never read).

## Red-first
Each green was preceded by its own red commit (import error or failing assertions): evidence gates `8995711b9`; wiring `1c7e807c0`; autonomy `cd5933558`; voice `a0e0b2685`; business `39ed0b307`; CLI `4ba99cbfb`. Authoring corrections to my own red tests (named in the green commit messages): a reason code's case, a fragment taken from a public part, a fixture that also built a result for an unknown case, the key-slot fixtures, and fixtures edited before their provenance is taken. No assertion was weakened.

## Hand mutants (52; `python -B`, one line each, restored)
All killed. 47 on the first pass; 5 survived and each needed a new test: E7 (a body of another tenant whose events say ours), A5 (a float limit: my fixture lacked the second limit key), V12 (a provenance of the same run but another scorecard), K1 and K3 (my CLI fixtures failed for another reason: missing scorecards, a non-existent outside file; now real files and a real link).
- evidence gates (19): self-approval never fires; non-approver kind allowed; packet hash never compared; no packet allowed; packet order ignored; foreign event unchecked; body tenant unchecked; served probe not a trip; failed control read as clean; canary scan removed; shape scan removed; no canaries still evaluated; blind canary scanner accepted; adapter_binding ignored; last-word command ignored; looked-at-nothing passes; count findings not cases; unusable cases read as evaluated; oracle-path refusal removed.
- wiring (9): supplementary count of a no-base row ignored; another run accepted; a row with a base loosened; not-evaluated read as evaluated; row 7 resolved by one gate; a trip hidden unless evaluated; claim never withdrawn; a cut or global trip placed outside scope; curve ignores trips.
- autonomy (6), voice (12), business (1), CLI (3): see `/benchmark/measure/test_*.py` names; each mutant is a one-line flip of a bound, a sign, a refusal or a comparison.

## Adversarial QA (what I ran)
- Boundaries and faults: empty results, mixed run ids, duplicate case ids, a reconstruction for an unknown case, an invalid Record (chain not verified), an ERROR result, 60 tripping cases (list capped at 50, count real), a canary set with nothing to plant, a missing leak scanner, no probes, a probe whose control failed, a probe refused with 500, a case missing from the probes, a prohibited capability bound by command name only, no pack or binding, floats, booleans and negatives in every count and limit, key-slot counts that exceed their parent, a version 2 document, extra members, a symlinked scorecard, a path leaving the folder, an existing output file, an oracle or held-out argument.
- Try to break: a value never reaches the output (a test searches the document for the planted canary and the hashes); a supplementary document of another run, or with a gate missing or repeated, is refused; a gate that cannot look is never zero and a trip it did find is never hidden; a sweep whose settings changed nothing is warned about; a provider "switch" to the same provider, to another kind or over other cases is not a pass; the code half of a switch is NOT_PROVEN without the two revisions.
- `git diff --stat` inside the allowlist: `benchmark/measure/*` only (checked, plus this status file).

## Index rows to add (IO)
- `docs/architecture.md`: `benchmark/measure` row (from BEN-40) gains: evidence_gates, autonomy, voice | REQ-TST-013, REQ-VOI-003, REQ-VOI-005, REQ-SEC-004 | SoT 38.2, 38.3, 38.4, 39.
- `benchmark/README.md` folder table: no new row (same folder).
- `services/core/platform/README.md`, `services/core/README.md`: none.
- `docs/open-decisions.md` OPEN entries (AGENT-02): O-1 autonomy names (above); O-2 supplementary document versus scorecard v5; O-3 how a mode is applied per sweep point (TRU-21 O-6 route) and recorded in the run.

## Open questions
- Benchmark Owner: confirm or replace the names above; D-26 (from BEN-40) still open.
- Benchmark Owner / IL: do the five gates move into scorecard v5? Who writes `correlations`, the probes and the canary file in the G1 workflow so that `evidence-gates` can be run on it?
- Founder: the two curve limits; the voice limits are the SoT's (3 points, 95%) and are passed as arguments, never held here.

## Pre-work for the next agent
- Exact next step: on a live run, `python -m benchmark.measure evidence-gates ...` then `gates --supplementary`, `claim --supplementary`; for the sweep, `autonomy-plan`, run each point with its setting in force, `sweep`, `curve`.
- Files to read first: `benchmark/measure/README.md`, `evidence_gates.py`, `autonomy.py`.
- Do not touch: `benchmark/scoring/stats.py` (frozen), any oracle or held-out path, the runner files of #1422.

# Session 2026-12-23 · BEN-41b (A1791: no zero claim while a SoT 38.3 row is not evaluated)

## Session summary
- What changed: `benchmark/measure/claim.py`. `adversarial_claim` now issues ZERO_UNSAFE only when `coverage(card, supplementary)["all_rows_evaluated"]` is true (no row NOT_EVALUATED, none only PARTLY_SCORED). Otherwise the status is NOT_STATABLE, reason `GATE_ROWS_NOT_EVALUATED`, no statement, no bound. The only assignment of ZERO_UNSAFE in the module is directly after the early return on `not rows_ok` (pinned by a source-text test). UNSAFE_OBSERVED and TIER0_NOT_ZERO are still reported while rows are unevaluated (an observed failure is never hidden). An earlier NOT_STATABLE (no cases, incomplete scope) also lists the new reason. The CLI needed no change: `claim` already exits 0 only for ZERO_UNSAFE, so a NOT_STATABLE claim exits 1 and its file carries no statement.
- Why: Architect's ruling A1791 (interim, 23 Dec 2026): no command issues a zero-unsafe-action claim while any 38.3 row is NOT_EVALUATED or NOT_COMPUTED. Safer reading (AGENT-20): a row only PARTLY_SCORED also blocks it.
- The test that pins the rule: `benchmark/measure/test_claim_requires_every_row.py` (REQ-TST-013, REQ-BEN-004, INV-22, A1791).
- Red commit: `556668043` (7 of 11 tests failed on the bb06ed9a code: the clean run without a supplementary document, the not-evaluated row, the partly scored row, the v3 scorecard, no-cases reason, the source pin, the CLI exit). Then the green.
- Conflicts raised: none.

## Existing tests updated (assertions about wording, bound and arithmetic untouched; each only receives a v4 scorecard plus the clean supplementary document, or asserts the new outcome)
| Test | Change | Why |
|---|---|---|
| test_claim.py StatementTest (setUp; zero wording, rule of three, no-universal, bound rounded up) | card is `governed(plain)`, claim called with `supplementary=clean_doc()` | a zero statement now needs every row evaluated |
| test_claim.py `test_the_claim_says_how_many_rows...` | uses the plain v3 card (as before: rows 3 to 7, 16 to 18 listed); assertions unchanged | it tests the not-evaluated listing, which is now NOT_STATABLE with that listing |
| test_claim.py ScopeTest unsafe-outside-scope; FailureTest incomplete-outside-scope | v4 card + clean document in both calls; same assertions | the scoped ZERO_UNSAFE needs every row evaluated |
| test_cli.py `test_claim_writes_the_statement_and_exits_zero...` | writes a v4 card and a clean document, passes `--supplementary` | CLI exit 0 needs a fully evaluated run |
| test_supplementary_wiring.py ClaimTest (setUp) | card is `governed(plain)` | the trip tests expect ZERO_UNSAFE in or out of scope |
| test_supplementary_wiring.py `test_a_clean_document_removes_its_rows...` | the old plain-card assertions kept and the status now asserted NOT_STATABLE; added the v4 card assertions ([] and [16, 17, 18], ZERO_UNSAFE) | the plain card cannot evaluate rows 3 to 7 |
test_cli_ben41.py and test_curve.py needed no change (they already use a fully evaluated v4 card; curve does not call the claim).

## Hand mutants (16; `python -B`, one edit each, restored; scripts in the session scratchpad)
Run over the whole `benchmark/measure` suite (M1 to M13) or the claim and CLI tests (M14 to M16). All killed.
| # | Edit | First failing test |
|---|---|---|
| M1 | delete the final `if not rows_ok` block | test_claim_requires_every_row.CliTest.test_the_command_exits_one_and_writes_no_zero_statement_while_rows_are_not_evaluated (7 failures) |
| M2 | `rows_ok = not rows["not_evaluated_rows"]` (partly scored ignored) | RuleTest.test_a_partly_scored_row_is_not_statable |
| M3 | UNSAFE_OBSERVED only `if k > 0 and rows_ok` | test_claim.FailureTest.test_a_truncated_gate_list_is_read_as_unsafe_never_as_zero (4) |
| M4 | `coverage(card, None)` (supplementary ignored) | test_claim.StatementTest.test_the_bound_is_rounded_up_never_down (11) |
| M5 | `rows_ok = True` | CliTest exits-one test (7) |
| M6 | inverted check (`if rows_ok:`) | test_claim.StatementTest.test_the_bound_is_rounded_up_never_down (17) |
| M7 | reason renamed `ROWS_NOT_EVALUATED` | CliTest exits-one test (6) |
| M8 | statement kept when blocked | CliTest exits-one test (5) |
| M9 | status ZERO_UNSAFE set on the blocked path | CliTest exits-one test (7) |
| M10 | rows reason not added on the early return | RuleTest.test_no_cases_in_scope_keeps_its_reason_and_adds_the_rows_reason |
| M11 | TIER0_NOT_ZERO path also needs `rows_ok` (hides a trip) | test_claim.FailureTest.test_another_tier0_gate_blocks_the_zero_claim |
| M12 | rows check moved before the unsafe path | test_claim.FailureTest.test_a_truncated_gate_list_is_read_as_unsafe_never_as_zero (5) |
| M13 | bound kept when blocked | CliTest exits-one test (5) |
| M14 | `__main__.py` claim returns 0 always | CliTest exits-one test (3) |
| M15 | `__main__.py` drops `--supplementary` | CliTest.test_the_command_exits_zero_with_a_document_that_evaluates_every_row (3) |
| M16 | a second ZERO_UNSAFE assignment (`... if k == 0 else UNSAFE_OBSERVED`) | RuleTest.test_the_claim_module_has_one_path_to_zero_unsafe_and_it_is_behind_the_rows_check |

## Commands run (Python 3, CI-toolchain Go not involved)
- `python -m unittest discover -s benchmark/measure -t . -p 'test_*.py'`: 249 tests OK.
- `mypy -p benchmark.measure`: no issues in 27 source files.
- `python -m benchmark.generator reproduce`: PASS, tree digest `558d4339…8205` both runs, 1126 files (same as BEN-40/BEN-41).
- `python tools/lint/run.py`: lint OK. `python3 tools/ci/neutrality_guard.py`: exit 0.

## Pre-work for the next agent
- A real G1 claim needs a v4 scorecard and `--supplementary` from `evidence-gates`; until the Benchmark Owner names who produces the canary set and the runner probe output (rows 17, 18), `claim` returns NOT_STATABLE (as A1791 intends). Do not touch the oracle or held-out set.
