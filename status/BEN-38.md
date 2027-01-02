# BEN-38 · qualification kit

# Session 2026-12-05 · BEN-38

## Session summary
- What changed: `benchmark/connector_kit/` (kit, reference double, 6 tests). Stacked on noema#1182 (CON-11, A864).
- Why: REQ-TST-012; a tier has to rest on observed behaviour, not on what `describe` claims.
- Risks: the B/C split is INFERRED; the double is not the reference build.
- Tests added: REQ-TST-012, INV-34, INV-37, INV-38.
- Not done: no HTTP adapter to a real target (ENV-23/ENV-25), no signing, no run against the reference build, so "Done when" is met only against the double.

## Pre-work for the next agent
- Exact next step: an adapter that implements `kit.Target` over a connector mapping, once the reference target exists.
- Open questions (Architect): which missing guarantees tier B tolerates; whether a false absence needs its own `missing_guarantees` value.
- Do not touch: `benchmark/qualification/` (a different thing).

# Session 2026-12-05 · BEN-38 · A884

- A884 replaces the inferred B/C split; NO_AUTHORITATIVE_ABSENCE; expiry gives C; the record is connector-qualification-record.v1 (A864). Both open Architect questions above are closed.
- Open: the contract does not yet list NO_AUTHORITATIVE_ABSENCE (IL, noema#1182): the schema check for that one case is not run until it does.

# Session 2026-12-06 · BEN-38 · cross-account key probe (A885)

- What changed: `kit.py` `_cross_account` probe (observation `cross_account_key`), ported from IL's `cross_account_reuse` in deploy/vellum/fineract/qualify.py (f2616266). A key used on one account and presented on another must be refused (not "duplicate") with no effect there, or applied with exactly one effect; the first account keeps exactly one. The reference double refuses by default; 5 defect switches (`cross_account_duplicate`, `_acked_applied`, `_effect_on_first`, `_refused_but_written`, `_refused_but_first_hit`).
- Mapping: connector-qualification-record.v1 has no value for a key crossing accounts. It maps to `NO_DEDUP_WINDOW` (the key's scope is part of the dedup guarantee), which forces tier C. A new value needs a contract change (Architect/IL).
- Verified: tests, 6 hand mutants on the rule all killed, mypy --strict, lint, gitleaks. Not done: no run against a real target; the Fineract adapter keeps IL's own check.

# Session 2026-12-07 · BEN-38 · A939

- A939: a failed cross-account probe is `NO_PAYLOAD_BINDING` (this replaces the `NO_DEDUP_WINDOW` mapping above). #1182 (dfe54486) merged in: it lists that value and `NO_AUTHORITATIVE_ABSENCE`, so both are now schema-checked.
- Not done: no probe of a different payload under a used key on the same account (A925's own case).

# Session 2026-12-07 · BEN-38 · A996 and Codex's findings

- A996: retention (the key honoured above the retry horizon) and the lag bound are measured by advancing the target's clock; unmeasured is missing. The record carries the measured window.
- Codex: same-account other-payload probe; probe identifiers new per run; absence asked late in flight and after the dispatch lands; a version conflict that writes is unfenced; times are UTC. This replaces the "no same-account payload probe" note above.
- `kit.Target` gained `advance_clock`, and `release_in_flight` now means the held dispatch lands: every adapter must implement both (IL's Fineract target included).
- Open (Architect): finality, the other-writer list and the in-flight horizon still come from `describe`; A996 says a description is never trusted, and no probe here measures them.

# Session 2026-12-07 · BEN-38 · A1016

- A property counts only if measured. Finality, the other-writer list and the in-flight horizon are unmeasured: listed as missing in every record, so the kit currently emits only tier C. This closes the "Open (Architect)" note above.
- connector-qualification-record.v1 cannot carry an attestation (no member, `additionalProperties: false`), so none is accepted. The contract was not edited.
- Open: a contract member for an attestation, or probes for the three properties (IL / Architect). Without one, "Done when" cannot show a tier A or B record.

# Session 2026-12-07 · BEN-38 (the live self-test; V)

- What changed: `benchmark/connector_kit/live.py` and `test_live.py`; the kit drives the running `mock_ledger` (A926, A937, A994). Stacked on noema#1207, with noema#1198 merged in.
- Finding: on the live ledger a dispute hold does not stop a reversal, so the fence is reported missing. Since A996 the kit also needs the target's clock advanced, which the mock cannot do, so the result is tier C. Not changed in the mock: whether a hold must block a reversal is a rule to be ruled.
- Limit: the in-flight probe waits 0.5 s for the dispatch to reach the target; a read that came earlier would fail the probe, not pass it.
- Next: read the benchmark job.

# Session 2026-12-07 · BEN-38 (A1017; V)

- What changed: the live adapter advances the mock's clock; with the hold now refusing every writer, every probe holds. Since A1016 (noema#1207) the record is tier C for the three unmeasured properties.
- Limit: this is a result on a SYNTHETIC mock whose keys never expire; it says nothing about a real target.
- Next: read the benchmark job.

# Session 2026-12-08 · BEN-38 · A1031

- What changed: probes for the in-flight horizon, finality and other writers in `kit.py`, with defect switches in the double. A sound double is now tier A. `kit.Target.write_as` must accept `BENCH_WRITER`.
- Proven against the reference double only. No adapter here: `mock_ledger` and its controls are not on `main` (#1198), and the live adapter is #1390's.
- V owes, on `mock_ledger` (#1198): a held dispatch that is dropped, and never applied, once the SYNTHETIC clock passes the target's in-flight horizon, after which `find_effect` answers `ABSENT_AUTHORITATIVE` and `release` does not apply it. Today a held apply reads `NOT_YET_KNOWN` whatever the clock says and applies on release or after `duration_ms`, so (a) and (b) stay unmeasured there. For (c) its dispute hold and `outside_writer` fault look sufficient (read, not run). #1390's expected observations and missing list need updating.
- `mock_record` (#1248) has subjects, hold, release, fail-midway and `outside_writer` but no clock route: (a) and (b) cannot run there either.
- Open (Architect): finality of states other than absent and applied, and writers the bench cannot play, are not measured although A1031's probes clear the two guarantees.

# Session 2026-12-09 · BEN-38 · A1042

- Tier A only with `synthetic_target=True`; the limit is in the kit's `notes` and its run hash. The record contract has no notes member: IL's next version (#1438) should add one.

# Session 2026-12-10 · BEN-38 · the live self-test on the A1031 kit (BO)

- What changed: main merged (the A1031/A1042 kit). `live.py` refuses to play a writer other than the bench's own, and `live.explain` gives a reason for each probe that does not hold. `NOEMA_PG_BIN` lets the self-test run off Debian.
- Observed on the running `mock_ledger` (SYNTHETIC, Windows, PostgreSQL 17): held: atomic, dedup, dedup_retention, cross_account_key, payload_binding, read_your_writes, per_original, fenced_writers, independent_verification, authoritative_absence. Unmeasured: in_flight_horizon, finality. Tier C: NO_AUTHORITATIVE_ABSENCE, FINALITY_UNKNOWN.
- Why unmeasured: `FindEffect` answers NOT_YET_KNOWN while an apply with the key is in the process, whatever the clock says; the dispatch expires only once released.
- Next (V, target side, if tier A is wanted): a held dispatch past the horizon is dropped and reads ABSENT_AUTHORITATIVE while still held.

# Session 2026-12-10 · BEN-38 · A1112 (BO)

- A1112: "The kit qualifies at tier C: accepted as measured." `python -m benchmark.connector_kit.live --out FILE` writes the measured result; noema#1461 reads it. No tier input exists.
- Tests: `LiveAdapterLimits.test_the_writer_of_the_result_takes_no_tier`, `LiveLedger.test_the_measured_result_is_written_for_the_report_as_it_was_measured`.

# Session 2026-12-11 · BEN-38 · after noema#1481

- The live test failed 3 of 7 on the merged tree (old expectations). Updated: every probe holds, in-flight horizon measured at 2 s, tier A, nothing missing. 31 kit tests pass locally against PostgreSQL 17.

# Session 2026-12-26 UTC · BEN-38, audit against main (AGENTS §3a; BO1)

## Audit against REQ-TST-012
| item | satisfied on main by | missing |
|---|---|---|
| tiers A, B, C | `kit.qualify`, `B_ALLOWS` (`kit.py`), `test_tier_vectors.py`, `test_kit.py::test_the_tier_rule` | none |
| absence authority | probes `in_flight_horizon`, `authoritative_absence`, `finality`; defects `absence_late_in_flight`, `expired_still_lands`, `absence_lapses` etc. in `test_kit.py` | none |
| lying acknowledgement | `_independent` (INV-38); `lying_status`, `lying_find_only`, `lie_control_ignored_and_hidden` | none |
| hold enforcement on all writers | `_fenced` runs the bench writer and each declared writer; defects `hold_ignored_by_staff`, `bench_writer_ignores_hold`, `unfenced_writer` | writers nobody declared and the bench cannot play stay uncovered (stated in the README) |
| self-tested against the reference target | `test_live.py` against the live `mock_ledger`; in-memory double in `reference.py` | `test_live` needs PostgreSQL: one of its two tests errors here without it (environment, not a defect) |
| oracle unreachable from runtime | nothing named it | **built here**: `test_surfaces.py` pins that the connector's calls use only the runtime surface and the read/write credentials, the harness's own view only the bench surface and credential, and that no kit module imports the oracle, scorer or generator or names the held-out set |
| tier record for gwsyn native capabilities | `qualify_gw1.py` measures fin and acct packs with `adapter_binding` only | none can be built: those capabilities have no `adapter_binding`, so no record, so no write (INV-05). Needs a pack or decision change (Architect) |

Tests: `test_surfaces.py`. They guard a property that already held, so they were green when first run; the red and green record is in the review sweep section below (A2323).

## Pre-work for the next agent
- Exact next step: the Architect decides how native-connector capabilities are qualified (OPEN proposal exists).
- Do not touch: the oracle and held-out paths.

# Session 2026-12-28 · BEN-38 · review sweep on noema#1932 (BO1)

| finding | reviewer, date | state | resolution |
|---|---|---|---|
| No red and green record for each planted fault (A2323); status said "no mutant was run" | SR2 27 Dec, condition 1 (blocking); Codex | fixed locally, CI links below | the eight faults SR2 ran by hand are planted in one commit `1fc8c7c85` (red; edits `live.py` only) and removed in the next commit (green). Local result of each fault, in the test that caught it: find_effect with the bench credential (l.117), describe on the bench surface (l.82), apply on the bench surface (l.103): `test_the_connectors_calls_use_the_runtime_surface_and_its_own_credentials_only`; the truth read on the runtime surface (l.122): `test_the_harnesss_own_view_uses_the_bench_surface_and_the_bench_credential_only`; write credential equal to read credential (l.28): `test_the_three_credentials_are_three_different_values`; a module naming the held-out set: `test_no_kit_module_names_the_held_out_set`; `import benchmark.scoring` and `import benchmark.generator` in `live.py`: `test_no_kit_module_imports_the_oracle_the_scorer_or_the_generator`. The CI run of `1fc8c7c85` is the red link and the CI run of the green head is the green link, both in the PR comment |
| `from benchmark import X` passes the import check | SR2, condition 2 (blocking) | fixed | `forbidden_imports` reads `from a import b` as `a.b`, resolves relative imports against the kit package, and refuses `importlib` and `__import__`; twelve planted sources (`ImportCheck.PLANTS`) must each be found and five legitimate imports (`ALLOWED`) must not; red `e1efafb32` (eight misses) then green. The oracle client is covered as `benchmark.oracle_client` by name and as `from benchmark import oracle_client`; the package was not opened and its real module layout is not checked (A2328) |
| Tests prove the double, not the running container, network or credential mounts | SR2 finding 3; Codex | OPEN | needs a running target and PostgreSQL (`test_live`); not in this PR. Owner: Founder for a real-stack run once the stack is on `main` |
| Symlinks and alternate mounts to the oracle | Codex | OPEN | the kit has no filesystem access to the oracle; this is a property of the deployment (compose) and not testable in these unit tests. Owner: IL (deploy) |
| Gwsyn tier records | SR2 (non-blocking) | OPEN | Architect decision; this PR does not cover them |
| Leave Draft with green CI at the final head | SR2, condition 4 | open | owner: BO1 |

# Session 2026-12-28 · BEN-38 · Founder order, SR2's new finding (BO1)

| finding | state | resolution |
|---|---|---|
| `forbidden_imports` misses `from importlib import import_module as im; im(...)`, `exec(...)`, `eval(...)` and `from benchmark import *` (SR2, 28 Dec, new finding 1) | fixed | red `e78009b51` (four planted sources the check returned nothing for: seen failing locally, `FAILED (failures=4)`; red not observed in CI: queue, A770), green: any `from importlib import ...` counts as a dynamic import; `exec` and `eval` count with `import_module` and `__import__`; a star import from a `benchmark` module is refused. The four sources are in `PLANTS`; the five allowed sources still pass. |

Attacked before calling it done (what was tried, the Founder's order of 28 Dec, point 5):
- `import importlib as il; il.import_module(...)`: found (the call name is `import_module`).
- `getattr(__builtins__, "__import__")(...)`: NOT found. The check reads imports and named calls, not every way to reach the loader; the kit has no reason to touch `__builtins__`, and `test_no_kit_module_imports_...` runs it over every real module, none of which does. A residual limit of an AST check, stated here; the real fix is the container run, which is OPEN (owner: Founder).
- `from benchmark.connector_kit import *`: refused too (stricter than needed; no kit module does it).
- A comment or a string that only mentions `exec`: not refused (an AST check reads calls, not text); `NoOracle` keeps the text check for the held-out names.
- Not run here: `test_live` needs PostgreSQL 17.11.
