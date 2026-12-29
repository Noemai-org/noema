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

# Session 2026-12-29 · REL-03 (BO1, build)

SYNTHETIC. What was built, by the Founder's order of 29 Dec 2026 ("build what can be built"): `benchmark/release/` (record.py, __main__.py, test_release.py).

| done_when | Now |
|---|---|
| Every decision carries the four versions | **Founder-only/needs core owner:** the Decision Record fields (services/core Record and contracts). Built instead: the release record names the four versions and refuses a build without exactly provider, model, prompt and pack, each non-empty text. |
| A promotion without a passing scorecard and replay is refused | Built at the record level: `promotion.allowed` is true only when the scorecard is complete, Tier 0 is at zero (real booleans only) and the replay verdict is IDENTICAL; `check_release` refuses otherwise, and refuses a record whose promotion block does not follow from its own scorecard and replay. **Not built:** a promotion step in a release workflow (`.github`, Tier 1, SR). |
| The attestation is signed with the key the SoT's key policy names | **Not built, by design.** Every attestation field is `UNSIGNED: requires ...`. No key is generated, loaded or named, nothing is signed, no signature is simulated, and the module checks no signature itself: a caller must hand it a verifier. |

Red `9a72af534` (import error), then green. 13 tests; `mypy --strict benchmark.release` clean; 9 hand mutants, each caught (truthy flag, `ok is not True`, no-verifier path, digest check removed, digest including the attestation, replay verdict check, allowed check, state check).

The one question for the Founder (OD-P-158): **who signs the release attestation, with which key, and what does it name?** The proposed default is a signed manifest over the scorecard and replay results by a Founder-held step with the key the SoT key policy names, and no automatic promotion. Until you answer, `check_release` accepts nothing.

Attack pass: tamper with versions, scorecard or replay (digest refuses; verifier never asked); rewrite the promotion block (refused as tampered, and as inconsistent even with a recomputed digest); a signed-looking record with no verifier (refused); a verifier that raises or returns "yes" (refused); missing blocks (refused, not crashed). Not tried: a real signature, because none exists.

Not done: the accept path is untested on purpose (it would need a simulated signature). The record shape is PROPOSED and is not a contract (a contract needs a change request).
