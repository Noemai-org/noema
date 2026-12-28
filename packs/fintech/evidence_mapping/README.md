# packs/fintech/evidence_mapping

Date: 2026-12-06 · Status: one data file, in use

## What this is for
The reconciliation step compares facts from several systems (a debit, a switch message, a credit). This folder holds the mapping that turns a stored payload from a source system into rows in the vocabulary of the reconciliation rules. It uses closed lookups and one quantifier only, no expression language. A field the payload does not give is left unset: absence is never a negative fact (INV-19). Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- ENV-04 – Normalised adapter payloads (PERD 34.4) – In review, blocked true (tasks.csv); the file cites ENV-04 and ruling A208
- EXP-01 – Template-only explanations for the slice – In progress, blocked true (tasks.csv); version 3 of the mapping adds `target_versions` (A556, A706 per [`../../README.md`](../../README.md))
- PCK-02 – packcheck validate – Done (tasks.csv); the manifest pins this file
- INV-19, INV-14.

## What is done
- `mapping.v1.json`: id `fin.map.v1`, version 8 (version 6 added the `reversal` row, A1965; version 7 named the rule set `fin.recon.rules@4`; version 8 names `fin.recon.rules@5` and confirms a reversal only when its amount in minor units and its currency are the debit's, A2313), label SYNTHETIC. It has `rows` and `target_versions`.
- Pinned in [`../manifest.v3.json`](../manifest.v3.json) with kind `evidence_mapping`; the manifest names `fin.map.v1@8`, so the core hard-codes no id.
- The file's note says it covers three entities only (debit, switch, credit), the ones the stand-in's ports provide.

## What is not done
- A settlement or a reversal row: the file's note says it needs a source that does not exist yet. The rule set itself declares those entities ([`../recon_rules/`](../recon_rules/README.md)).

## Blockers and constraints
- The rows' meaning is the reconciliation's, so the Architect approves each row (per the file's note).
- Editing the file means updating its SHA-256 in the manifest in the same pull request. Protected path: `/packs/` in [`.github/CODEOWNERS`](../../../.github/CODEOWNERS).

## What it needs
- Tushe or another source for settlement and reversal facts, if those rows are wanted. Not recorded as scheduled.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Rule set | The vocabulary the rows use | [`../recon_rules/`](../recon_rules/README.md) |
| Manifest | Pins this file | [`../manifest.v3.json`](../manifest.v3.json) |
| Reconciler | Consumer in the core | [`../../../services/core/orchestrator/portadapters/trust/reconciler`](../../../services/core/orchestrator/portadapters/trust/reconciler) |
| Pack loader | Verifies the bytes | [`../../../services/core/platform/packload`](../../../services/core/platform/packload) |
| CI | `contracts` workflow | [`../../../.github/workflows/contracts.yml`](../../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` (pin and id checks via `packcheck manifest`). Go consumer tests: `cd services/core && go test ./...`. Not run in this session.

## Sources and gaps
- Read: the JSON file's keys and note, `manifest.v3.json`, `packs/README.md`, tasks.csv, `git log`.
- Not established: which package is the main consumer; the reconciler path above is the one whose tests mention the mapping.
