# Status · BEN-36

State: suite and driver built; the soak has not run (no driver for governed writes).

# Session 2026-12-07 · BEN-36

## Session summary
- What changed: `benchmark/governed/soak.py` and its test: 3,000 seeded writes, the soak loop, the report.
- Why: BEN-36 (plan rev 3 §9; done when: soak report with n, method and bound). Not met: no run.
- Risks, and how they are contained: a write that is not driven or read is never a pass; no bound unless all completed with no failure.
- Tests added (REQ-TST-012; INV-31, INV-32): `test_soak.py`; 17 hand mutants killed. Red 0d1fd61.
- Regression cases added: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: a driver (a model-free way to submit a governed write, a connector, and the trips input read from the Record and the target), then the dry run, then the release run on frozen code (A860).
- Open questions (owner): which model-free entry point submits a governed write (Architect)? How does the core evaluate `gwsyn` when A964 keeps it out of every tenant's pack set (Architect)? The full list of missing pieces is in noema#1367.
- Files to read first: `benchmark/governed/soak.py`, `trips.py`.
- Do not touch: the distribution of `writes` once a release seed is chosen.

# Session 2026-12-07 · BEN-36 (A1014, A1015)

## Session summary
- What changed (PR links): noema#1367: `benchmark/scripted_provider/` and `benchmark/governed/bench_tenant.*`.
- Why: A1014 (the soak uses the normal ingress with a scripted provider), A1015 (one synthetic tenant for `gwsyn`).
- Risks: neither has run in a stack. The database does not itself refuse `gwsyn` for another tenant.
- Tests added: REQ-TST-006, INV-21, A964, A1015.
- No soak has run. 9 Dec: `benchmark/governed/ingress.py` sends each write through the normal ingress (bench customer, UUID request id from seed and write, confirmation accepted once, Record read with an audit session); the command refuses (exit 3) without an observer of the target's own state, which needs the pieces named in `ingress.PIECES`.

## Pre-work for the next agent
- Exact next step: IL's compose service and provisioning; the missing pieces in `ingress.PIECES`; then an Observer (BEN-36).
- Open questions (owner): who writes the `gwsyn` pack manifest that `tenant_pack_set` hashes (Architect).
- Do not touch: `benchmark/provider_modes/` (closed at eight files).

# Session 2026-12-26 · BEN-36 · BO1: the target-state observer (A2295)

## Audit (AGENTS 3a), at `origin/main` f2bb86cd5
| done_when: "soak report with n, method and bound" | What `main` satisfies | Missing |
|---|---|---|
| The seeded batch, the soak loop, the report with n, method and bound | `benchmark/governed/soak.py` (`writes`, `soak`, `render`; noema#1367), `test_soak.py` | none |
| The driver through the normal ingress (A1014) | `benchmark/governed/ingress.py`, `test_ingress.py` | none |
| The observer of the target's own state (A932) | none: `soak.main` exits 3 without one | built here: `observer.py`, `test_observer.py` |
| A run | none | needs the stack (the pieces in `ingress.PIECES`); not claimed |

Overlap (3b): no open PR touches `benchmark/governed/observer.py`, `soak.py` or `ingress.py` at the time of writing.

## Session summary
- What changed: `benchmark/governed/observer.py` (new), `test_observer.py` (new, 10 tests), `soak.py` (`--truth-url`, `--truth-credential-file`, an observer baseline read after /readyz 200), `ingress.py` (the observer is no longer a missing piece), README.
- Why: A2295: BO1 builds the observer the soak is missing.
- Risks: the soak is sequential, so what the target gained between two reads is one write's; a concurrent writer on the bench target would be misattributed (the bench tenant is the only writer). The baseline is lost on an unreadable state and the next write is refused, never judged.
- Tests added (REQ-TST-012; A932, A957): red `f5c6a5fd0` (module absent); five hand mutants killed (Record count kept, baseline kept after a failed read, no-baseline check removed, chain check weakened, count flattened). `mypy --strict` clean; `benchmark.governed` 219 tests pass locally.
- Regression cases added: none. Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the pieces in `ingress.PIECES` (dispatcher, revalidator, plan source, verifier, gwsyn target and loader, qualification record), then the dry run, then the release run on frozen code (A860).
- Open questions: none new.
- Files to read first: `benchmark/governed/observer.py`, `soak.py`.
- Do not touch: held-out and oracle material; the distribution of `writes`.

# Session 2026-12-26 · BEN-36 · BO1: SR2's findings on noema#1914 (A2323)

## Audit table (each SR2 finding, what the head satisfies now)
| SR2 finding | Fixed in | Proof it can fail |
|---|---|---|
| 1 served payload hash cannot match | `observer.events_from` drops `payload_hash` (as `reconstruction.parse`) | `test_observer_hardening.ARealRecord.test_events_keep_no_hash_the_served_payload_cannot_match`; mutant "hash kept" killed |
| 2 no effect lattice | `soak.observer_for` loads the pack lattice (`--lattice-file`) | `test_a_correction_is_judged_with_the_packs_lattice`, `test_the_command_builds_its_observer_with_the_packs_lattice`; mutants "lattice not given/not loaded" killed |
| 3 `{}`, error body, `effects: null` read as zero | `observer.effects_of` refuses anything but an `effects` list; stale (lost effect) and unsettled reads refused | `NeverZeroEffects` (11 bad bodies); live: target down, stale snapshot (`test_observer_live.py`) |
| 4a wrong command passes | `ALLOWED_COMMANDS` per archetype (held equal to the connector binding by a test); `wrong_command_effects` fails the write | `test_an_effect_of_another_command...`, `test_every_archetype_has_exactly_the_commands_the_connector_binds` |
| 4b wrong amount/currency/subject passes | NOT FIXED: the target's effect names no amount or currency, and the soak sends none; reported as `not_evaluated` (never a pass) | `test_the_fields_the_target_does_not_state_are_named_not_evaluated`. Needs injection (6) before a soak result counts |
| 4c Record APPLIED with an empty target passes | `soak._judge` fails when the Record's applied count differs from the target's | `test_a_record_that_says_applied...`, live `test_an_empty_log_from_a_live_target...`; mutant killed |
| 5 late duplicate charged to N+1, no end total | settle loop; per-effect slot attribution (`foreign_effects`); `finish()` + `soak(finish=)` report `late_effects`, exit non-zero, no bound | `test_a_late_duplicate...`, `EndOfTheRun`, live `test_the_end_of_the_run_reads...` |
| 6 faults drawn, never injected; `--n 0` exits 0 | `--n < 1` refused (exit 3); `missing_pieces` reports "injection" unconditionally until an injection is supplied | `TheCommand` tests; mutants "no writes is a run", "no injection needed" killed. Injection itself is NOT built (A2324 option (b) rework) |
| 7 surviving mutants | 16 mutants in `test_observer_mutants.py`, each must turn a test red; the unmutated run must pass | `test_every_planted_fault_turns_a_test_red` |

## Evidence
- Red commit `c24f9aaee` (19 of 31 observer tests fail on the unfixed observer); A770: "red not observed in CI: queue" until its run is read.
- Live target: `test_observer_live.py` runs the observer against the real throwaway `mock_ledger`; run locally as the postgres user, 6 tests OK. Against the unfixed observer the module cannot be imported (no `ObserverError`, no `finish`), so it is red by construction.
- The CI run links are in the PR body.

## Pre-work for the next agent
- Exact next step: option (b) of A2324 (structured requests through the proposal route) and the injection of each write's fault, finality, envelope and absence; until then `soak` exits 3.
- Do not touch: held-out and oracle material.

# Session 2026-12-28 · BEN-36 (review sweep)

## Session summary
- Why: main's EXE-16 removed the module the soak's reader imported (`benchmark.oracle_client.truth`); CI `benchmark` job failed with ImportError (run 52261196350). The reader is now the runner's own HTTP client on `GET /truth/v1/state` (`soak.LedgerStateReader`).
- SR2 new finding 1 (09:51 read): the report now carries `not_evaluated` (subject, amount_minor, currency), names it in the text, and states no bound while anything is unevaluated. Still NOT fixed: comparing subject/amount/currency, and injection of each write's faults (A2324 proposal route; owner BO1 with EL/V, blocking before any soak result counts).
- SR2 non-blocking 3 and 4: script guard moved to the end of `test_observer_hardening.py`; default lattice path is absolute.
- Tests: `benchmark/governed/test_observer_sweep.py` (red `9562b0947`, then green).
- Oracle-named paths not opened (A2328).

## Pre-work for the next agent
- Exact next step: after BO2 takes main into #1588, merge #1588 into #1920 then this branch; supply injection via the proposal route.

# Session 2026-12-29 · BEN-36 · BO1: the observer compares what a write was approved for (Founder order of 29 Dec 2026)

## Session summary
- What changed: `Write` may state `expected_subject`, `expected_amount_minor`, `expected_currency` (all `None` by default: the generator draws none, because nothing in the bench tenant defines a subject or amount yet). The observer compares each stated field with every effect the write gained in the target's own state; a difference names the effect (`mismatched_effects`, an EXTRA member, never a gate input) and `soak._judge` fails the write. Equal means equal in value and kind (a boolean, a float or a text is not an integer amount).
- NOT built, and why: the target's effect carries `subject` but no amount or currency today, so a stated amount or currency against an effect that lacks the member stays NOT EVALUATED and is named: the soak states no bound. The Record stores no subject, amount or currency either (record-event.v6 slot payloads: "no money, no free text"), so the expected values can only come from the driver's own approved proposal, and the driver and the bench tenant do not supply them yet. OPEN (BO1 with BO2): which synthetic subjects, amounts and currency the bench tenant holds, and how the scripted provider's directive carries them.
- Tests added (REQ-TST-012; A932, A957): `test_observer_expected.py`, 10 tests; red `daba729d7` pushed alone; five hand mutants killed (kind not checked, never mismatch, judge ignores mismatch, absent member compared, first effect only: it survived once and got its own test).
- Soak stays a DRY RUN: no signed qualification record exists and no stack answers. `mypy --strict` clean on `observer.py` and `soak.py`; `benchmark.governed` 267 tests, 2 errors, both `initdb` refusing to run as root here.

## Pre-work for the next agent
- Exact next step: the bench tenant states the subject, amount and currency of each write (data, not code), `utterance` carries them, and the driver fills `Write.expected_*`.
- Do not touch: held-out and oracle material.
