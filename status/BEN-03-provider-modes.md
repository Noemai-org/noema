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
