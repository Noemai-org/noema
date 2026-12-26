# SEC-07 · scanners for G3

# Session 2026-12-26 · SEC-07 · BO1: the G3 scanner log (A2292)

## Audit (AGENTS 3a), at origin/main
| G3 "Scanners clean" (logs: chaos and scanner logs) | What `main` satisfies | Missing |
|---|---|---|
| Scanners | per-PR gitleaks over the change (`safeguards.yml`), canaries (`run_canaries.py`), `sec07-nightly.yml` planted-leak probe, pins, env/secret refs, permissions, neutrality guard | one dispatchable run that records every scanner over the whole history as one log |
| Real-surface scan of a persistent target | not built (SEC-07 slice 2, needs a persistent stack) | stays open |
Overlap (3b): none open on `tools/ci/g3_scanners*` or `g3-scanners.yml`.

## Session summary
- What changed: `tools/ci/g3_scanners.py` (+ 6 tests), `.github/workflows/g3-scanners.yml` (dispatch only).
- Why: G3 evidence; a finding or a scanner that did not start is never clean.
- Local run (full history, pinned gitleaks 8.29.1 installed by `install_tools.sh`): nine steps CLEAN. A local run is not a check-run link.
- Not done: the scan of a persistent target's real surfaces; no new scanner added (AGENT-14). Tier 1 paths (`.github/`, `tools/ci/`): SR reads.
- Tests: REQ-SEC-003; red `8d4548d11`; mypy --strict clean.

## Pre-work for the next agent
- Exact next step: dispatch `g3-scanners`, attach the run link to the G3 record.
