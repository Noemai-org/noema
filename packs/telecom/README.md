# packs/telecom

Date: 2026-12-06 · Status: placeholder folder with one data file, `conformance/recredit_cases.v1.json` (TST-07); the telecom conformance pack is `packs/conformance/conformance_telecom.json`

## What this is for
This folder was created (T1 of DEC-2026-10-20) to hold the telecom conformance pack. The pack was written as a single file under `packs/conformance/` instead, so this folder holds no pack data. It holds the re-credit conformance cases of TST-07, `conformance/recredit_cases.v1.json` (the one executable capability of SoT 15.4 v1.13, `tel.cap.recredit_bundle`, CI only). The conformance packs show that the core stays neutral about industry (INV-14). Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- PCK-01 – ... Three conformance packs in the same shapes within the SoT 15.4 cap – Done (tasks.csv)
- REQ-NFR-005 (SoT 15.4), as the old README says.

## What is done
- The pack (id `tel`) exists as [`../conformance/conformance_telecom.json`](../conformance/conformance_telecom.json) and is checked by `make contracts-validate`.

## What is not done
- The pack file is not moved here: no task in tasks.csv asks for it. This folder holds only `conformance/recredit_cases.v1.json` (TST-07).

## Blockers and constraints
- SoT 15.4 cap: at most 3 intent nodes, 1 trust profile, 1 outcome definition, no adapters, no executed capabilities. Protected path: `/packs/` in [`.github/CODEOWNERS`](../../.github/CODEOWNERS).

## What it needs
- A decision to remove this folder or fill it; none recorded.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Conformance packs | Where the pack lives | [`../conformance/`](../conformance/README.md) |
| Packs overview | Parent notes | [`../README.md`](../README.md) |
| CI | `contracts` workflow | [`../../.github/workflows/contracts.yml`](../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` (Makefile). Not run in this session.

## Sources and gaps
- Read: the old README, `packs/conformance/conformance_telecom.json` (id and counts), `Makefile`, tasks.csv.
