# packs/conformance

Date: 2026-12-06 · Status: three small data files (telecom, insurance, healthcare administration), in use by checks

## What this is for
These three packs prove that the core is neutral about industry: the same pack shapes, loader and checks work for other kinds of enterprise without any change to the core (INV-14, SoT 15.4). Each pack is deliberately tiny and has no adapter and no executed capability, so it can run in CI only. They are not products. All content is SYNTHETIC. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- PCK-01 – Fintech pack v1 rewritten ... Three conformance packs (telecom, insurance, healthcare administration) in the same shapes within the SoT 15.4 cap – Done (tasks.csv)
- PCK-03 – Core contract tests run on all four packs; core lint clean – Done (tasks.csv)
- TST-07 – tel conformance and core-frozen-diff; the conformance pack runs in CI only (15.4 exception) – Unassessed (tasks.csv)
- PCK-07 – Neutrality guards and the pack checker – Unassessed (tasks.csv)
- REQ-NFR-005, REQ-TST-011 (tasks.csv); SoT 15.4 cap: at most 3 intent nodes, 1 trust profile, 1 outcome definition, no adapters, no executed capabilities.

## What is done
- `conformance_telecom.json` (pack id `tel`, 1 intent node, 1 capability), `conformance_insurance.json` (`ins`, 1 node, 2 capabilities), `conformance_healthcare.json` (`hc`, 1 node, 2 capabilities), each version 1.0.0.
- `make contracts-validate` runs `packcheck validate --conformance` on every file here, and `packs/tests/test_pack_shapes.py` and `tools/packcheck/test_packcheck.py` read them.

## What is not done
- The three placeholder folders [`../telecom/`](../telecom/README.md), [`../insurance/`](../insurance/README.md) and [`../healthcare_admin/`](../healthcare_admin/README.md) were meant to hold these packs and are empty; the files stay here.
- No Go test referring to these files by name was found; whether the core loads them in CI beyond packcheck is not recorded (PCK-03 says core tests run on all four packs).

## Blockers and constraints
- SoT 15.4 cap, above. The core must not change to fit a pack (INV-14). Protected path: `/packs/` in [`.github/CODEOWNERS`](../../.github/CODEOWNERS).

## What it needs
- TST-07 and PCK-07 (Unassessed) to define the frozen-diff check and the neutrality guards.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Packs overview | Parent notes | [`../README.md`](../README.md) |
| Fintech pack | The pack these shadow in shape | [`../fintech_v1.json`](../fintech_v1.json) |
| Bad pack fixtures | Crafted failing packs (data only) | [`../fixtures/`](../fixtures) |
| Pack tests | Shape tests | [`../tests/`](../tests/README.md) |
| packcheck | `--conformance` mode | [`../../tools/packcheck`](../../tools/packcheck) |
| CI | `contracts` workflow | [`../../.github/workflows/contracts.yml`](../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` (Makefile), or `python3 tools/packcheck validate --conformance packs/conformance/<file>.json`. Not run in this session.

## Sources and gaps
- Read: the three JSON files (ids and counts), `Makefile`, `packs/README.md`, tasks.csv.
- Not established: how PCK-03 was evidenced for Go.
