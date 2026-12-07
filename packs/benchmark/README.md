# packs/benchmark

Date: 2026-12-07 · SYNTHETIC, benchmark-only (A964). `gwsyn_v1.json` declares the three BD-08 governed-write archetypes for benchmark cases. It is in no tenant's pack set: nothing mounts,
publishes or pins it, and `packs/tests/test_gwsyn_pack.py` fails if anything does. It has no connector binding and no adapter. Tests: `python -m unittest discover -s packs/tests`.
