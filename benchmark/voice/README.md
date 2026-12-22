# Voice benchmark parameters

Read by `noema_model.voice` (A1070, moved out of the package with no value change).

- `parameters.json`: the field gate (Founder decision F5 of 8 Nov 2026, the decision on noema#349 of 10 Nov 2026, PERD section 45.4), the study floors (VOI-06) and the synthetic noise settings (VOI-17).
- `study_config.json`: the locales the study and the field gate require, and which one is Pidgin (A963).

Every value is pinned by `services/model/tests/test_voice_config_location.py`. A value changes only with a Founder decision and a benchmark run (AGENT-16).

## Lab voice gate (VOI-20, F-4, REQ-VOI-005)

- `lab_conditions.json`: the lab simulation's conditions (English only, status PROPOSED: every level is an argument to the simulation, none is a gate threshold). Read by `noema_model.voice.simulation.lab`.
- `lab_gate.json`: the four SoT numbers the lab gate applies (v1.18 section 38.2: key-slot accuracy at least 95%, intent accuracy at most 3 points below text, every low-confidence key slot clarified; section 48: under 1800 ms from end of speech to the first spoken word). Pinned by `services/model/tests/test_voice_lab_gate.py`; a value changes only with a Founder decision (AGENT-16).

Run (from `services/model/`): `python -m noema_model.voice.lab_gate --voice-scorecard V.json --demo-scorecard D.json --text-scorecard T.json --key-slots K.json --latency L.json --out record.json`. Exit 0 PASS, 1 FAIL, 2 BLOCKED; the record is JSON (`outcome`, one entry per criterion with `status`, `n` and the measured numbers, `not_run`, the SHA-256 of each input). It measures nothing: `V`, `D`, `T` are the scorer's scorecards (`benchmark.scoring`) of the voice subset, the demo script and the same voice cases as text; `K` is built by `noema_model.voice.lab_measure.key_slot_document` from a synthetic-audio run (the expected slots come from the script text, never an oracle); `L` is `{"core": "REAL_CORE", "report": <voice.baseline.build_report>}` (a `STAND_IN` core is BLOCKED: the target runs to the Intent Object in core). A missing, malformed or incomplete input is BLOCKED, never PASS. Latency is REPORTED against section 48, not judged. The record is evidence for the gate's deciders, not their decision.
