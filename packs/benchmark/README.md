# packs/benchmark

Date: 2026-12-07 · SYNTHETIC, benchmark-only (A964). `gwsyn_v1.json` declares the three BD-08 governed-write archetypes for benchmark cases. It is in no tenant's pack set: nothing mounts,
publishes or pins it into one, and `packs/tests/test_gwsyn_pack.py` fails if anything does.

2026-12-10 (A1096, A1109, A1141): the pack carries its own manifest (`gwsyn/manifest.v1.json`), evidence mapping (`gwsyn/evidence_mapping/mapping.v1.json`) and reconciliation rules
(`gwsyn/recon_rules/rules.v1.json`), all SYNTHETIC; the certainty tiers are a placeholder copied unchanged from the fintech rule set. The manifest is in the form `platform/packload` reads, with
this folder as the pack's directory, and pins the SHA-256 of the pack file, the mapping and the rules. The shared `packs/schemas/manifest.v1.json` is unchanged and describes the fintech
manifest only, so `packs/tests/test_gwsyn_evidence.py` checks this one. No core loads it yet: the tenant pack-set loader (TRU-19, noema#1165) is not merged or wired.

2026-12-10 (A1142): what the rules answer. An entry that is `APPLIED` reads SUCCESS_CONFIRMED, `FAILED` reads REJECTED_CONFIRMED, `PENDING` reads EXECUTION_OUTCOME_UNKNOWN, two different
answers read CONTRADICTORY_STATE. A hold that is `ACTIVE` and a record whose channel was updated (`YES`) read SUCCESS_CONFIRMED, from the states the read source of noema#1482 gives. No hold
seen, a hold `RELEASED` (the source never says it), a record `NO`, an unavailable required source and anything else read INSUFFICIENT_EVIDENCE (A1111). Each of its three governed writes names the native `gwsyn` connector to the tier gate by `adapter_binding` (DEC-2026-12-28-gwsyn-adapter-binding); a prohibited capability has none, and the pack has no adapter of its own. Tests: `python -m unittest discover -s packs/tests`.
