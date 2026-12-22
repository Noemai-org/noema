# services/model/noema_model/voice/simulation

Date: 2026-12-22 · Status: built library of seeded voice simulations; `lab.py` is the lab's English-variant conditions (VOI-20)

## What this is for

Before real field sessions the team needs a way to test voice handling under hostile conditions without using real recordings. This package generates synthetic street, market and generator noise at a requested signal-to-noise ratio, a low-quality microphone and a lossy, jittery 3G link, and produces the per-locale report that must precede every field session. Everything comes from a seed; no recording is used.

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- VOI-17 – Voice simulation library (field noise, accents, five locales with code-switching,... – tasks.csv says In progress, blocked: true
- VOI-08 – Field-session protocol ready (OQ-08) – tasks.csv says In progress, blocked: true

- PERD REQs: REQ-VOI-007, REQ-VOI-004, REQ-VOI-003, REQ-AMB-007.
- SoT IDs cited by the code: INV-21, AGENT-13, AGENT-16; SoT §37.5.

## What is done

`lab.py` (VOI-17 as redefined, VOI-20; F-4): the lab voice gate's simulation. Conditions are data, `benchmark/voice/lab_conditions.json` (status PROPOSED: each level is an argument, none a gate threshold): a clean control, three noise conditions (STREET, MARKET, GENERATOR at a signal-to-noise ratio) and accent-like rate-and-pitch variants (a resample; it models no real accent). English only (a locale whose provider code is not English is refused), SYNTHETIC origin only (a team recording is refused), seeded per clip from the base seed, the label and the condition name (adding a condition moves no other clip), no audio kept: `manifest` holds digests and counts. The 3G network model of `channel.py` is not used by the lab. Tests: `tests/test_voice_lab_simulation.py`.

`noise.py`, `channel.py`, `report.py`, `__init__.py`. Tests: `tests/test_voice_simulation.py`, `tests/test_voice_simulation_headroom.py`. The report records counts only (no audio, transcript or personal identifier) and is "ready" only with an approving native-speaker review for the locale and zero actions on a low-confidence key slot.

## What is not done

tasks.csv says VOI-17 is In progress, blocked. The noise profiles are stand-ins, not measurements; the field protocol's dB-meter readings (VOI-08, In progress, blocked) are the measurements. Native-speaker review is not recorded.

## Blockers and constraints

Levels, cutoffs and rates are arguments, never presets (AGENT-16). A simulation never replaces the field gate (REQ-VOI-005). No clock: arrival times are computed from the send schedule (INV-21).

## What it needs

Native-speaker review per locale; measured field noise from VOI-08.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Voice | parent package | [services/model/noema_model/voice/README.md](../README.md) |
| Voice drafts | recording plan, field protocol and Intron notes (drafts) | [docs/voice/recording-plan-DRAFT.md](../../../../../docs/voice/recording-plan-DRAFT.md) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_voice_simulation.py tests/test_voice_simulation_headroom.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: four module docstrings, tasks.csv. No README existed before.
