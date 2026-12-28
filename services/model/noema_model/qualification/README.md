# services/model/noema_model/qualification

Date: 2026-12-06 · Status: built check and canary; not yet wired into service start-up

## What this is for

A model or speech version must not be used unless a recorded qualification exists for it, with a repeat-run bar (pass^k) and a drift check. This package holds the model service's half: `gate.py` refuses a model with no QUALIFIED record or an unpinned version, and `canary.py` sends the qualification subset through the service's own adapters and writes a run record (PASS, DRIFT or PROVIDER_UNAVAILABLE). It never decides that a drift is acceptable.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UND-13 – Model-drift canary – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-INT-006.
- SoT IDs cited by the code: D25, AGENT-28, INV-21, INV-22.

## What is done

- `gate.py` (`require_qualified`), `canary.py` (`run_canary`), `__init__.py`; the asker lives in `harness/canary_asker.py`.
- Tests: `tests/test_qualification_gate.py`, `tests/test_qualification_gate_malformed.py`, `tests/test_qualification_canary.py`, against golden files in `tests/fixtures/qualification/` that the benchmark's qualification module produced.

### Detail kept from the earlier README

**What it does.** Two things for REQ-INT-006 (model-drift canary; D25, AGENT-28): `gate.py` is the check that refuses a model ID with no QUALIFIED record or an unpinned version (`require_qualified` is the start-up check; **nothing in the service calls `require_qualified` or `run_canary` yet**, so no model selection is gated by this slice alone: wiring it is the next UND-13 slice, and UND-13's done-when is not met until then); `canary.py` sends the qualification subset through the service's own provider adapters and emits the run record (`qualification-run.v1`) with PASS, DRIFT (with the differing slots and the version that answered) or PROVIDER_UNAVAILABLE.

**Ported to the final record of noema#199 (the merge of that PR).** `gate.py` follows `benchmark/qualification/record.py`: the five `runs` and their conjunction, the `bar.floor` and `floor_source` pair, the baseline record named by digest and re-read (valid, QUALIFIED, same kind, provider and model, the version the drift run compared against, the same pass^k, at least as many cases, the same scoring context, and its own lineage), the first-qualification floor and the 40-case minimum (A43), `pass_k_cases_sha256` equal to `drift.cases_sha256`, and the rate rules (counts, six-place rounding). The record contract is checked by hand (no JSON Schema validator in this service): a closed object at every level, and an integer is a real integer (stricter than the schema, which also accepts `6.0`; it only refuses more). `canary.py` refuses a subset the benchmark's `subset_problems` refuses (schema, layer, subset id, case ids, `n_cases` as an integer, sort order, digest) and a baseline with a member missing, before any provider call. **Not ported:** that every case of a subset is understanding-dependent: the benchmark module's family list decides it and this service does not hold that list; the subset is selected there.

**Formats and rules** belong to the benchmark's `benchmark/qualification/` module (its README). The tests here run SYNTHETIC records and run records that module produced (`tests/fixtures/qualification/*_golden.json`) and require identical results. If the benchmark module changes a format, regenerate the fixtures; the tests fail until the two agree.

**Limits.** No held-out or partner case reaches this package (INV-22): a subset outside the GENERATED layer is refused before any call. The canary never decides that a drift is acceptable or that a version is qualified (that is the qualification record's decision record). No timeout is chosen here (AGENT-16): `run_canary` takes `timeout_s` from configuration. The prompt and schema for a case belong to the pipeline: `noema_model/harness/canary_asker.py` (`ProviderAsker`, in the harness because only the harness imports providers) takes a `build` function.

**Wiring (not in this slice).** Calling `require_qualified` at service start with the configured providers, and running the canary on a version or provider change, are the service's start-up and operations wiring; they need the harness configuration to name a records directory and a subset, which is a configuration decision (OD below in the PR).

**A record's date is not a security control (the Voice Engineer's read of noema#215, note 3).** The gate reads no clock (INV-21), so "the latest by `qualified_on` decides" takes a record dated in the future as the latest until that date passes: it would shadow a later, real revocation. Records are reviewed commits (CODEOWNERS on `benchmark/qualification/records/`), and what makes a record true is that review, not its date. If the start-up wiring wants the rule enforced in code, it passes `today` and refuses a record dated after it; that is the wiring's decision (it holds the clock), not this module's.

**Speech models need a version identifier from the provider (note 4).** The gate refuses an unpinned version using the harness's pin rule. For `kind: speech` the first record needs a model and version identifier from Intron, whose responses do not carry one in the documents read so far; until it is given the gate refuses the speech model, which is the right outcome (A182). Whoever writes the first speech record asks Intron for that identifier.

**A commit SHA is exactly 40 lower-case hex characters (note 1 and 2).** In the run and in the baseline, whole string (`fullmatch`; `$` would accept a trailing newline), refused before any provider call.

**Tests.** `pytest tests/test_qualification_gate.py tests/test_qualification_canary.py` from `services/model/`.

**Fail closed on a malformed record (EL's review of noema#215).** A rate, a floor or a baseline that is NaN, infinite, a bool, a string or outside 0..1 invalidates the record, so the identity is refused (every comparison with NaN is false and would otherwise pass); a digest or date with a trailing newline is not a digest or a date (`fullmatch`); a reason that is not a string invalidates the record instead of raising. `run_canary` refuses a `timeout_s` that is not a positive finite number. A refused, truncated or unparseable reply is still recorded as UNAVAILABLE for that case, so a drifted answer shape reads as an outage in the run record (recording the reason per case is a later change). `gate.py` imports `harness.config` for the pin rule (`check_pinned`); that is the only import beyond the standard library and `platform`.

## What is not done

- Nothing in the service calls `require_qualified` or `run_canary`: a grep of non-test code on 2026-12-06 finds no caller. So no model selection is gated by this package yet; tasks.csv says UND-13 is In progress, blocked, which agrees.
- The first speech record needs a model and version identifier from the vendor.

## Blockers and constraints

- Formats and rules belong to `benchmark/qualification/`; if that module changes a format the golden files must be regenerated and the tests fail until the two agree.
- INV-22: no held-out or partner case reaches this package; a subset outside the GENERATED layer is refused before any call.
- `benchmark/qualification/records/` is a protected path (CODEOWNERS): records are reviewed commits.
- No timeout is chosen here (AGENT-16).

## What it needs

Start-up wiring and the harness configuration naming a records directory and a subset (a configuration decision); the Founder-set pass^k floor (A17 as recorded in status/UND-13.md); a vendor model identifier for speech.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/qualification | defines the records and run formats | [benchmark/qualification](../../../../benchmark/qualification) |
| Records | reviewed qualification records (protected) | [benchmark/qualification/records](../../../../benchmark/qualification/records) |
| Contracts | qualification-record and qualification-run schemas | [contracts/README.md](../../../../contracts/README.md) |
| Harness | the only road to a model | [services/model/noema_model/harness/README.md](../harness/README.md) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_qualification_gate.py tests/test_qualification_gate_malformed.py tests/test_qualification_canary.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: the old README (kept), `status/UND-13.md`, a grep for callers, tasks.csv.
