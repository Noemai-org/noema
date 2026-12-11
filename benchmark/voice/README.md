# Voice benchmark parameters

Read by `noema_model.voice` (A1070, moved out of the package with no value change).

- `parameters.json`: the field gate (Founder decision F5 of 8 Nov 2026, the decision on noema#349 of 10 Nov 2026, PERD section 45.4), the study floors (VOI-06) and the synthetic noise settings (VOI-17).
- `study_config.json`: the locales the study and the field gate require, and which one is Pidgin (A963).

Every value is pinned by `services/model/tests/test_voice_config_location.py`. A value changes only with a Founder decision and a benchmark run (AGENT-16).
