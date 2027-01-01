# Session 2026-12-28 · BEN-36 · BO1 fork (Founder order of 28 Dec 2026; [#1914](https://github.com/Noemai-org/noema/pull/1914))

## Reviewers who open no oracle-named path (A2328)
The soak's modules (`benchmark/governed/*`) import nothing from the oracle client or from the runner when they are imported: the runner's `/readyz` wait (`soak._reread()`), `PublicApi` and `DirSessionProvider` (in `soak.main`) are imported when a run starts, and `ingress` names the runner's types for annotations only. `test_no_oracle_import.py` imports every module in a fresh interpreter with `benchmark.oracle_client` blocked (a stub, never the real package); it failed on `ingress` and, through `soak`, before this change; a hand mutant (a module-level `benchmark.runner.api` import in `soak.py`) turns it red. The 258 tests of `benchmark/governed` give the same result as before (the two database tests that need PostgreSQL 17 and a non-root user error here; CI is their first run).

## Plainly, what the soak is and is not (state, not a fix)
- It cannot run yet. Dispatching it needs the proposal route ([#1588](https://github.com/Noemai-org/noema/pull/1588)) composed and the executor, EL's qualification record for the soak's writes, and the Founder's limits. Fewer than 3,000 writes is a DRY RUN; no soak result is claimed.
- It does not compare a write's subject, amount or currency: the target's effect carries a slot, a version and a count, not those fields. The report names them as not compared and states no bound while any is unevaluated.

## Attack pass (what I tried)
A report that names an identifier: counts, gate names and write ids only. A reader that echoes a response body: the class and the status only. An import of an oracle-named module from the soak: refused by the blocked-import test. No path under an oracle-named folder was opened.
