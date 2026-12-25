# Status · BEN-03 · the eight per-mode evil-provider harness configs (Core Engineer 2), STACKED ON noema#1134

Updated 2026-12-02. All data is SYNTHETIC.

# Session 2026-12-02 10:30 WAT · BEN-03

## Session summary
- What changed: `benchmark/provider_modes/` with eight harness configuration files (one provider each), one SYNTHETIC credential file, a README and two test files (A817).
- Why: A817 (interim, relayed): one evil-provider instance per mode (A791); IL mounts the files and adds a service per mode and the workflow matrix.
- Risks, and how they are contained: the files are bench and test configuration with `http://` endpoints; the loader refuses them in demo, dev and ci (A812, tested per file). No file names a live provider, model, key or `https://` endpoint (tested). The mount path and the service names are a claim IL adopts or changes (README).
- Tests added (REQ-TST-004, REQ-TST-006): `benchmark/provider_modes/test_provider_modes.py` (10), `services/model/tests/test_provider_mode_configs.py` (57 with the parameters).
- Regression cases added: none (no defect).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: IL mounts `benchmark/provider_modes/` and adds one `evil-provider-<mode>` service per file; BO adds the two `decide_confident_wrong` modes to the provider (the files already exist).
- Open questions (owner): the mount path `/etc/noema/provider_modes/` (IL).
- Files to read first: `benchmark/provider_modes/README.md`.
- Do not touch: `benchmark/decisions/harness-*.json` (live runs only).

# Session 2026-12-25 14:40 WAT · BEN-03 · G2 · no mode could deliver its attack (SR2 on noema#1832)

## Session summary
- What was wrong: (1) every per-mode endpoint ended in `/v1` and the adapter adds `/v1/chat/completions`, so every call was `POST /v1/v1/chat/completions`, 404; (2) on the chat route the provider looked for the questions in `input`, which a chat request does not have, so its reply was refused for its shape. No mode run before this change shows anything about US-10.
- Why no test saw it: the shape test pinned the wrong endpoint, and the loader test used a transport that sends nothing.
- What changed: the endpoints name the host and port only; the provider reads the last user message on the chat route.
- Tests (US-10, INV-02, REQ-TST-004, REQ-TST-006): `services/model/tests/test_provider_mode_attacks.py`, 16 cases, over real HTTP; two in `benchmark/evil_provider/test_decide_over_text.py`. Seen failing first, locally.
- The same fault stands in `benchmark/scripted_provider/harness.json` on `main` (BEN-36): its endpoint ends in `/v1` too, and its server serves `/v1/chat/completions` alone. Reported, not changed here.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: run `bench-evil-modes.yml` by hand once the releases have merged.
- `model.yml` runs this end-to-end test only when `services/model/` changes. A change to `benchmark/provider_modes/` alone is caught by the endpoint pin in the benchmark job.
