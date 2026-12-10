# packs/benchmark

Date: 2026-12-07 · SYNTHETIC, benchmark-only (A964). `gwsyn_v1.json` declares the three BD-08 governed-write archetypes for benchmark cases. It is in no tenant's pack set: nothing mounts,
publishes or pins it into one, and `packs/tests/test_gwsyn_pack.py` fails if anything does.

2026-12-10 (A1096): the pack is complete. `gwsyn/manifest.v1.json` pins the pack, `gwsyn/evidence_mapping/mapping.v1.json` and `gwsyn/recon_rules/rules.v1.json`; this folder is the pack
directory of a bench-only core. Check it with `python tools/packcheck manifest packs/benchmark/gwsyn/manifest.v1.json`. An entry that is `APPLIED` reads SUCCESS_CONFIRMED, `FAILED` reads
REJECTED_CONFIRMED, `PENDING` reads EXECUTION_OUTCOME_UNKNOWN, two different answers read CONTRADICTORY_STATE, and anything else (hold and record states included) reads INSUFFICIENT_EVIDENCE. It has no connector binding and no adapter. Tests: `python -m unittest discover -s packs/tests`.
