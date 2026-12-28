# packs/fixtures/workitems

Date: 2026-12-26 · Status: SYNTHETIC test fixture, never served, never published

## What this is for
A pack of an enterprise that has its own case system: work items (`archetype_bindings`), a clock that starts from that system's record, list entities, a priority routing member, two write graphs of more than one step or root, and texts for a confirmed write. The contracts still allow each of these members, so the checks that refuse a bad one still need a pack that has them.

The shipped fintech pack had them until 26 December 2026. Ruling A2309 took the case system out of the POC. This folder is that pack as it was at the last commit before the removal, so every check kept its tests and none was dropped with the data.

## Rules
- Only tests read it: `tools/packcheck/test_*.py` and `services/core/**/*_test.go`. No manifest, tenant pack set, Compose file or benchmark names it.
- It is frozen. A new rule of the shipped pack is tested on the shipped pack, not here.
- The shipped pack's own state is proved in `packs/tests/test_a2309_no_case_system.py` and `tools/packcheck/test_packcheck.py` (`RealPacks`).
- Each file is pinned by `fintech/manifest.v3.json` here, as a real pack's files are.
