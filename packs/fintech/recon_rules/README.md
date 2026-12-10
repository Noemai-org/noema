# packs/fintech/recon_rules

Date: 2026-12-06 · Status: one data file (the reconciliation rule set), in use and pinned

## What this is for
When the systems involved in a payment disagree (money left an account, but the receiver shows nothing), the Reconciler classifies the situation using this rule set. The file declares the facts the rules may mention (debit, credit, switch, settlement, reversal), which states exclude each other, the rules themselves and a fallback classification. It is written in the pack predicate language ([`../../../contracts/predicates/README.md`](../../../contracts/predicates/README.md)). Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- PCK-05 – Convergence windows declared for every reconciled fact pair – Backlog (tasks.csv). The shipped file is version 2 with window entries and `git log` has "PCK-05: green"; see Sources and gaps.
- RES-03 – Resend advice – Backlog, blocked true (tasks.csv); relates to the classifications.
- PCK-02 – packcheck validate – Done (tasks.csv); it checks the rule set.
- PERD 22.3 (the rule set), REQ-RES-005 (tasks.csv), INV-19 (absence is never a negative fact, per the evidence mapping note).

## What is done
- `rules.v1.json`: id `fin.recon.rules`, version 2, label SYNTHETIC; 5 entities, 7 rules (R1 to R7) and a fallback R0 giving `INSUFFICIENT_EVIDENCE`; `incompatible`, `single_valued`, `derived`, `certainty` and `pending_markers` sections.
- Pinned in [`../manifest.v2.json`](../manifest.v2.json) with kind `recon_rules`; the manifest names `fin.recon.rules@2`. The evidence mapping names the same rule set.
- Template coverage uses these classifications: every rule plus the fallback needs a template per outcome ([`../templates/`](../templates/README.md)).

## What is not done
- A native or domain review of the rule content is not recorded.
- tasks.csv does not record PCK-05 as done.

## Blockers and constraints
- Editing the file means updating its SHA-256 in the manifest in the same pull request, and keeping the mapping's `ruleset` in step.
- Protected path: `/packs/` in [`.github/CODEOWNERS`](../../../.github/CODEOWNERS). Meaning of rows is approved by the Architect (evidence mapping note).
- A packcheck test writes a README here only inside a temporary directory ([`tools/packcheck/test_manifest.py`](../../../tools/packcheck/test_manifest.py)); the manifest loader ignores non-JSON files.

## What it needs
- Nothing outstanding recorded beyond the PCK-05 status question.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Evidence mapping | Produces the rows these rules read | [`../evidence_mapping/`](../evidence_mapping/README.md) |
| Templates | One text per classification | [`../templates/`](../templates/README.md) |
| Manifest | Pins this file | [`../manifest.v2.json`](../manifest.v2.json) |
| Reconciler | Consumer | [`../../../services/core/orchestrator/portadapters/trust/reconciler`](../../../services/core/orchestrator/portadapters/trust/reconciler) |
| packcheck | Validates | [`../../../tools/packcheck`](../../../tools/packcheck) |
| CI | `contracts` workflow | [`../../../.github/workflows/contracts.yml`](../../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate`. Reconciler tests: `cd services/core && go test ./orchestrator/portadapters/trust/reconciler`. Not run in this session.

## Sources and gaps
- Read: the JSON file's structure, the old README, `manifest.v2.json`, `git log`, tasks.csv.
- Contradiction: tasks.csv PCK-05 Backlog versus code at rule-set version 2 with windows. The old README said the folder was empty; that was stale.
