# Model pinning

Date: 2026-12-22 · Status: describes what is built on `main` at `f60475688` and what is not · Task: GOV-41 (P11) · Builds on: REL-03, UND-13, REQ-INT-006, AGENT-28, D25, OD-P-158

A model version is **pinned** when the configuration names one fixed snapshot, the provider's reply reports that exact snapshot, and a recorded qualification exists for it. This file says how that works in the repository today, where it stops, and what REL-03 still has to add.

## 1. What is built

| Control | Where | What it does | Test |
|---|---|---|---|
| The pin rule | `services/model/noema_model/harness/config.py`, `check_pinned` | A configured `model_version` must be a plain identifier of at most 128 characters that contains a digit, and must not contain `latest`, `default`, `auto`, `stable`, `preview`, `current` or `newest` (case-insensitive). Otherwise the configuration is refused | `tests/test_harness_config.py` (named in the harness README) |
| The reply must match the pin | `harness/core.py`, `_call` | A reply whose reported version differs from the configured pin (or from `reported_model_version` where the provider reports under another name) is refused, and the next provider is asked. Each attempt is recorded with `model_version` and `model_version_reported` (`harness/accounting.py`) | `tests/test_harness_call.py` |
| Providers are configuration, not code | `providers/llm/registry.py` | A provider is a kind, an endpoint and a pinned version. No version, endpoint or price is hard-coded (AGENT-16) | `tests/test_provider_mode_configs.py` |
| Prompt templates carry an identity | `harness/templates.py` | A template has an id, an integer version and a content digest. A test pins the digest of the one template it names (`DECIDE_V2`), so that template's text cannot change without a version change; whether every other template is pinned is not checked here; `{template_id, template_version}` is recorded on every call (REQ-INT-002) | `tests/test_harness_fields.py`, `test_template_text_is_pinned_by_digest_so_an_edit_needs_a_version_bump` (pins one template, `DECIDE_V2`) |
| Pack files are pinned by SHA-256 | `packs/fintech/manifest.v3.json` and the pack loader | The core loads a pack only if the files match the manifest's pins (SoT §51) | `tools/packcheck` |
| The qualification lookup | `benchmark/qualification/record.py` (`check_model`) and `services/model/noema_model/qualification/gate.py` (`require_qualified`) | A provider, model ID and version may be used only if a valid QUALIFIED record matches exactly and the latest record for that identity is QUALIFIED. An invalid record for the identity refuses the lookup | `benchmark/qualification/test_qualification.py`, `services/model/tests/test_qualification_gate.py` |
| The drift canary | `services/model/noema_model/qualification/canary.py` | Sends the generated qualification subset through the service's own adapters and writes a run record: `PASS`, `DRIFT` or `PROVIDER_UNAVAILABLE`. A `PASS` is not a qualification | `tests/test_qualification_canary.py` |

## 2. What is not built or not wired

- **Nothing calls `require_qualified` or `run_canary` in the service.** `grep` finds no non-test caller on `main`. The qualification README says the same. UND-13 is "In progress, blocked" in the plan, so today **no run-time control refuses an unqualified model**; the check is a library and a command-line tool.
- **No qualification record is committed.** `benchmark/qualification/records/` holds only a README. A first qualification needs a Founder-set floor (at least 0.90, on at least 40 scenarios, A43) and five scored repeat runs per version. With no record, the lookup refuses every identity, which is the safe outcome.
- **The speech model has no version identifier.** The first Intron record needs a model and version from Intron; its responses did not carry one in the documents read (`services/model/noema_model/qualification/README.md`). The gate refuses the speech model until that exists (A182).
- **A dated snapshot may not exist for every model.** The harness README records that the OpenAI Decisions endpoint listed one name, `gpt-6-luna`, and no dated snapshot, so the "reply equals pin" check cannot see a silent change of weights behind that name. The pinned-version rule is unmet for that provider until a dated snapshot exists or the Founders accept the alias (harness README, "No dated snapshot exists (gap)"). A model with no fixed snapshot cannot be pinned, whatever the configuration says.
- **REL-03 is not built.** REL-03 asks that every decision records its provider, model, prompt and pack versions, and that a change cannot be promoted until the scorecard and replay pass, producing a signed attestation. Today:
  - the model service records provider, model version and template version per attempt (`harness/accounting.py`);
  - the core's Decision Record carries `pack_version` and policy versions, and **no contract under `contracts/schemas` carries provider, model or prompt version on a decision** (`grep` for `model_version` finds it only in `canonical-input` and the arm contracts);
  - no promotion gate and no attestation exist.
  OD-P-158 is **open**: who signs, with which key, and what the attestation names are undecided. Its proposed default is a manifest over the scorecard and replay results, signed by a Founder-held step with no automatic promotion. That default is a proposal, not a decision.

## 3. The rule for a change

A change of provider, model version, prompt template or pack is a configuration or data change that:

1. names one pinned snapshot (the pin rule above);
2. has a QUALIFIED record for the new identity before it is used (`python -m benchmark.qualification check --records benchmark/qualification/records --provider P --model-id M --version V --kind llm`; exit 0 allowed, 1 refused, 2 unreadable input);
3. changes a template digest only together with its version;
4. is never made by an agent: thresholds, floors and provider defaults are the Founders' (AGENT-16, AGENT-28, REQ-AGT-005).

## 4. Open items for the Founder

1. Name the key and the signer for the REL-03 attestation (OD-P-158), or decline it.
2. Set the first-qualification floor for each model (not below 0.90, A43) and commit its decision record.
3. Decide whether an alias such as `gpt-6-luna` is acceptable until a dated snapshot exists, or whether that provider stays unused.
4. Ask each provider how long a fixed version stays available and how much notice a retirement gets (`model-provider-data-terms.md`, question 8).

## Sources

`services/model/noema_model/harness/config.py`, `core.py`, `accounting.py`, `templates.py`, `README.md`; `services/model/noema_model/qualification/README.md`; `benchmark/qualification/README.md` and `records/README.md`; `contracts/schemas/qualification-record.v1.json`, `qualification-run.v1.json`; plan rows REL-03 and UND-13 and `docs/open-decisions.md` OD-P-158 (docs repository).
