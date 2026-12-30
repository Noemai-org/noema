# Session 2026-12-26 · BEN-29 · BO1: the held-out command (A2300)

## Audit (AGENTS 3a), at `8cdc71000`
| Need | What `main` had | Missing |
|---|---|---|
| A runner input for the custodian's folder | `--suite DIR` only: `load_suite` refuses any layer but GENERATED and any path containing "heldout" (`benchmark/runner/suite.py`) | `--cases-dir` |
| Scoring a held-out layer | `python -m benchmark.scoring --cases --oracles` takes any folder not named `benchmark-heldout`; `scorecard.py` counts the HELD_OUT layer | nothing |
| One command for the Founder | none committed | `benchmark/runner/HELDOUT-COMMAND.md` |

No held-out or oracle material was read. The suites in the tests are synthetic copies of a generated case, rewritten as layer HELD_OUT in a temp folder.

## Session summary
- What changed: `benchmark/runner/custodian.py` (new), `--cases-dir` in `__main__.py`, a `layer`/`guard` parameter in `suite.load_suite`, `HELDOUT-COMMAND.md`, `test_cases_dir.py`.
- Why: A2300. The custodian needs one input to point at their own folder; this repository never holds it.
- Risks: the path guard is lifted for `--cases-dir` only, replaced by: outside the checkout, never `benchmark-heldout`, every case HELD_OUT. `--suite` is unchanged. The command's own output is ids and counts; the run's working files under `--out` can carry case content and stay with the custodian (said on the page).
- Tests: REQ-BEN-002, INV-22, REQ-AGT-004; 11 in `test_cases_dir.py`, red `be0dfe0b3` (no flag). Four hand mutants killed (guard kept, layer check removed, error text printed, inside-checkout allowed). The 604 runner tests pass locally.
- Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: the custodian's first run; a folder shape check tool if the custodian wants one.
- Open: the shape of the custodian's manifest is theirs; `benchmark-suite-manifest` is the contract.
- Do not touch: held-out and oracle material; `--suite`'s guard.

# Session 2026-12-27 · BEN-29 (custodian path safety)

## Session summary
- Merged main (82bfc3337). Added `benchmark/runner/test_custodian_paths.py` (15 synthetic-folder tests: links to files and folders, a link to a lookalike of the repository's held-out path, `..`, a named pipe, a folder in place of a file, an unreadable folder, and failure messages that must carry no word from a file).
- Red commit 600811fc8 alone: 6 tests failed against the unfixed loader. Holes found: links were followed (3 tests), a named pipe blocked the load forever, and two error messages echoed a key or a value from the folder.
- Fix in `custodian.py`: refuse any entry that is not a plain file or folder (looked at by mode, never opened), and replace quoted values in every refusal with `<value>`.
- Not done: Windows junctions (not applicable on Linux CI; a junction is a reparse point, not a symlink, and is untested here). A race between the check and the read is not closed: the custodian's folder is assumed not to change during a run.
- This is a tool-only implementation; it is not held-out evidence until the custodian runs it independently.

# Session 2026-12-28 · BEN-29 · review sweep on noema#1930 (BO1)

Merged main. Red commit `88ab888e0` (alone; 3 failures and 1 error in the new file), then the fix.

| finding | reviewer, date | state | resolution |
|---|---|---|---|
| `--cases-dir` with an injected runner (BEN-39's entry) | SR2 17:45 cond. 1 (blocking) | fixed | `main` refuses it (exit 2) before anything is built; `test_an_injected_runner_is_refused_with_cases_dir_and_never_called` is SR2's probe (a fake runner, the synthetic folder) |
| An exception's text reaches the console; no `except Exception` | SR2 cond. 2 (blocking) | fixed for the run | for `--cases-dir` an exception from the run prints its class name only and exits 2; `test_an_exception_whose_text_holds_a_case_is_never_printed` raises a marker through `run_suite` and fails without the handler. A `SuiteError` from the loader is still printed: `custodian.load` replaces quoted values with `<value>`, and an unquoted word in a loader error is not caught. My attempt to print only the class name for those broke the existing tests that read the refusal text (`test_cases_dir_takes_held_out_layer_cases_only`, `test_echoing_a_value_is_caught`), so I left the loader's behaviour as it was. OPEN, owner BO1 |
| The case id is not printed with the class name | SR2 cond. 2 | OPEN | the run stops without knowing which case; the handler prints the class only |
| `--out` inside the checkout | SR2 cond. 3 (blocking) | fixed | refused with `--cases-dir` (exit 2), nothing created; SR2's probe is `test_an_output_folder_inside_this_checkout_is_refused_with_cases_dir`; an `--out` outside the checkout still runs |
| `load_suite(guard=False)` is public | SR2 (non-blocking) | open | follow-up: BO1 |
| Someone allowed to read `HELDOUT-COMMAND.md` confirms it; leave Draft; green final head | SR2 cond. 5; Codex | OPEN | owner: Founder. I did not open that document |
| Symlinks, traversal, replace-on-read races, junctions | Codex | partly | links, pipes, special files and traversal are tested (`test_custodian_paths.py`); Windows junctions and a folder that changes during a run are not covered. The custodian has not run this; it is a tool, not held-out evidence |

## Pre-work for the next agent
- Exact next step: decide whether a loader `SuiteError` is printed whole for `--cases-dir`; the existing tests expect its text.
- Do not touch: held-out and oracle material; `--suite`'s guard.

## 2026-12-28 · loader error redaction for `--cases-dir` (coordinator order; INV-22, A2328)
Red `642507b46` alone (2 failures: a loader error holding `synthetic-secret-value-123` was printed whole), then green. For `--cases-dir` the console prints `unusable suite: SuiteError (refused|invalid)` and exits 2; the message is never printed. `--suite` still prints its errors in full (test added).
Assertions changed, none dropped silently:
- `test_cases_dir.py::test_cases_dir_takes_held_out_layer_cases_only`: was `assertIn("HELD_OUT", out)`, now `assertIn("SuiteError (", out)` (the layer name is no longer printed; exit 2 is still asserted).
- `test_cases_dir.py::test_a_folder_inside_this_repository_is_refused`: was `assertIn("outside", out)`, now `assertIn("SuiteError (refused)", out)`.
- `test_cases_dir.py::test_the_repositorys_own_heldout_path_is_still_refused` is unchanged (that refusal comes from an earlier hand-written guard, not the loader; it echoes the path the person typed).
- `test_custodian_paths.py`: two tests (`test_a_repeated_key_does_not_print_the_key`, `test_a_manifest_value_that_fails_its_schema_is_not_printed`) gained an assertion on the loader's own message (`loader_message`), added because the command no longer shows it, so the plant `echoes_values` still turns them red. Nothing removed.

# Session 2026-12-28 · BEN-29 · BO1 fork (Founder order of 28 Dec 2026; [#1930](https://github.com/Noemai-org/noema/pull/1930))

## Reviewers who open no oracle-named path (A2328)
`custodian.py` and `suite.py` import nothing from `benchmark.oracle_client`. `test_custodian_no_oracle.py` imports them in a fresh interpreter in which that package is a blocked name (a stub, never the real package), runs the loader over a synthetic empty folder (refused as a loader error) and formats a synthetic summary (the scenario's own words never reach the console). A hand mutant (`custodian` importing `benchmark.runner.api`, which imports the oracle client) turns it red.
What this does NOT do: `benchmark.runner.__main__` imports the oracle client at module level on `main` for every run, and the tests that go through `main` (`test_cases_dir`, `test_custodian_console`, `test_custodian_paths`) need the package present. That import is main's, not this PR's; making it lazy would change every run's start-up and is a refactor of its own. Open for EXE-16 or IL, with this recommendation: move `JsonClient`, `HttpError`, `TransportError` and `read_secret` (the HTTP helpers) out of the package named for the oracle, so that no runner module imports an oracle-named package for plain HTTP.

## Attack pass (what I tried)
Reading a held-out value from the console or an error: the loader error prints its class and kind only (earlier in this task), a quoted value is replaced by `<value>`, and a run exception prints its class only. A folder named `benchmark-heldout`, a folder inside the checkout, a link, a pipe: refused (the path tests, unchanged). A synthetic marker value in a loader error never reaches stdout or stderr (`test_cases_dir`). No result of mine opens or lists an oracle-named path.

## SR2's two non-blocking conditions (Founder order of 28 Dec 2026)
- A traceback or message from before the run's own `try` (environment set-up, readers, clients): `main` now wraps `_run`; with `--cases-dir` an exception prints its class only and exits 2; a generated suite still raises (test). Red `abf475485`.
- `guard=False` public: `load_suite` has no `guard` parameter; the guard is on always. `custodian.load` reads the folder through `suite._load_unguarded`, an underscore name that refuses nothing itself because `custodian.load` has already refused a path naming the held-out set, a path inside this checkout, and any link, pipe or special file. No command-line flag exists (test). Tests: `benchmark.runner.test_custodian_prestart`.
