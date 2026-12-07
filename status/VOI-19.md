# VOI-19 (N15 · Locales as configuration)

State: in review.

# Session 2026-12-05 · VOI-19

## Session summary
- What changed: the five voice locales are no longer written in code. `providers/speech/locales.json` lists them; `providers/speech/intron_locales.json` is the provider map (locale to vendor code); `locales.py` refuses at load a configured locale the map does not support. `Locale` is now a `str` that only a configured tag can build (compare with `==`, never `is`). The capability matrix needs a cell for every configured locale and no other. The voice study configuration (required locales, Pidgin locale) is `voice/study_config.json`; fewer than five is refused. The bench manifest moved to `packs/fintech/bench/manifest.proposed.json` (content unchanged).
- Why: plan task VOI-19, REQ-UND-002, SoT INV-14 and INV-02.
- Risks, and how they are contained: the field gate's locale set is now reviewed data instead of code; a set of fewer than five, a locale not configured and a duplicate are refused, and a test pins the committed five. No floor or threshold moved or changed.
- Tests added (REQ, INV, US or EC IDs): `tests/test_voice_locales_config.py` (REQ-UND-002, INV-14; red first). The no-literal check covers every string literal in `noema_model` outside the generated `contracts/`.
- Regression cases added: none (no behaviour change).
- Debt entries: none registered.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: review of the pull request.
- Open questions (owner): `.github/workflows/model.yml` runs only on `services/model/` changes, so a change to `packs/fintech/bench/` alone does not run the test that loads the manifest (needs a `.github` change; owner of CI). Any Founder instruction that names `services/model/bench/manifest.proposed.json` now needs the new path (Founder).
- Files to read first: `providers/speech/locales.py`, `voice/study_config.py`, `tests/test_voice_locales_config.py`.
- Do not touch: any floor in `voice/field.py` or `voice/study.py`.

# Session 2026-12-07 · VOI-19 (A963)

- What changed: `study_config.json` names `pidgin_locale` apart from `other_locales` (the four). The loader refuses a Pidgin locale equal to one of them; no locale tag is a code literal. `STUDY.locales` is still the five, in the configured order.
- Tests: not run locally (A961). Red commit `c7267135` on noema#1348 (RED CHECK ONLY).
- Limit: swapping the two values in one edit loads; the test that pins `pcm` catches it.
- Next: read CI; post the red run's link on noema#1239 and close noema#1348; SR reads again (the head moved with code).
