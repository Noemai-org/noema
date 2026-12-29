# REL-03 · audit (BO1, 29 Dec 2026)

SYNTHETIC. Claims only; nothing here is approved. Source row: `docs/poc/execution/tasks.csv` (docs repo), owner IL and C2, REQ-BEN-001, gate G3, open decision OD-P-158.

| done_when | What `main` satisfies | Missing |
|---|---|---|
| Every decision carries the four versions (provider, model, prompt, pack) | The model service records provider and model identity in `services/model/noema_model/harness/accounting.py` and `providers/llm/*.py`. No Decision Record field holds all four, and no search of `main` finds a pack-version field on the decision. | A Decision Record change: core contract and Record code. |
| A promotion without a passing scorecard and replay is refused | Nothing on `main` (no promote step; `git log origin/main --grep REL-03` is empty; no open pull request carries REL-03). | A promotion gate in a release workflow (`.github`, Tier 1). |
| The attestation is signed with the key the SoT's key policy names | Nothing. OD-P-158 is still OPEN: who signs, with which key, and what the attestation names are not decided. | A decision and a key. |

Verdict: not built. Every piece is outside a BO1 benchmark or tooling task.

Founder-only: the signing key and who signs (OD-P-158); core Decision Record fields for the four versions (IL, C2, `services/core`); a release promotion gate under `.github` (SR read).

Not done: no code, no test, no workflow.
