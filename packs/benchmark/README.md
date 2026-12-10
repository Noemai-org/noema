# packs/benchmark

Date: 2026-12-07 · SYNTHETIC, benchmark-only (A964). `gwsyn_v1.json` declares the three BD-08 governed-write archetypes for benchmark cases. It is in no tenant's pack set: nothing mounts,
publishes or pins it into one, and `packs/tests/test_gwsyn_pack.py` fails if anything does.

2026-12-10 (A1096, A1109): the pack declares its evidence mapping (`gwsyn/evidence_mapping/mapping.v1.json`) and reconciliation rules (`gwsyn/recon_rules/rules.v1.json`), both SYNTHETIC; the
certainty tiers are a placeholder copied unchanged from the fintech rule set. It is bound as #1170 binds `acct`: the pack file, with no manifest, so `manifest.v1` is unchanged. The core's
loader reads a mapping and rules only through a manifest, so no core loads these two files yet. An entry that is `APPLIED` reads SUCCESS_CONFIRMED, `FAILED` reads REJECTED_CONFIRMED, `PENDING`
reads EXECUTION_OUTCOME_UNKNOWN, two different answers read CONTRADICTORY_STATE, and anything else (hold and record states included) reads INSUFFICIENT_EVIDENCE (A1111). It has no connector
binding and no adapter. Tests: `python -m unittest discover -s packs/tests`.
