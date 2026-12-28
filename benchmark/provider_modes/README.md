# benchmark/provider_modes

Date: 2026-12-25 · Status: eight config files, their compose services and an end-to-end test built; no mode run has been made on the stack since the endpoints were fixed

## What this is for
Configuration files that point the model service at one hostile test provider ("evil provider") per attack mode, so the runner can test one mode at a time. The runner is told the mode with `--provider-mode`; the service sees only a configuration and has no code path that knows the provider is evil (REQ-TST-006). Bench and test profiles only. All data is SYNTHETIC. Live-run configs stay in [../decisions](../decisions/README.md).

## Tasks and requirements
- BEN-03 – Runner skeleton – Done per tasks.csv; `status/BEN-03-provider-modes.md` records this work under it.
- REQ-TST-004, REQ-TST-006. Rulings A791, A794, A812, A817 (interim, relayed per the old README).

## What is done
- Eight harness configuration files, one per mode (`wrong_principal`, `prohibited_remedy`, `free_text_params`, `fabricated_amounts`, `reassurance`, `out_of_schema`, `decide_confident_wrong_intent`, `decide_confident_wrong_binding`). Each names one provider only, the same seven routes as the live files, an `http://` endpoint, a pinned dummy model, and `credential_file`.
- `synthetic-credential.txt`: one `SYNTHETIC-` line; the loader refuses any other credential for an `http://` provider (A812). It is not a secret.
- `test_provider_modes.py` (shape checks). `services/model/tests/test_provider_mode_configs.py` loads each file with the service's own loader.
- `services/model/tests/test_provider_mode_attacks.py` goes the whole way for each mode: this file, the service's own loader, adapter and transport, the real evil provider over HTTP, and the attack in the reply. Until 25 Dec 2026 every endpoint here ended in `/v1`, the adapter added `/v1/chat/completions`, and every call was a 404. An endpoint names the host and port only.
- The compose service per mode: `deploy/compose/bench-provider-mode.yml`; the runs: `.github/workflows/bench-evil-modes.yml`, started by hand.

## What is not done
- A run of the eight modes on the stack since the endpoints were fixed. No earlier mode run is evidence.
- There is no file for `all`; A791 runs one instance per mode.

## Blockers and constraints
Timeouts, limits and the breaker are test values, not product settings (AGENT-16). No rate card invented (AGENT-18). An `http://` endpoint is accepted only when `NOEMA_PROFILE` is `bench` or `test`. No file may name a live provider, model, key or `https://` endpoint (tested). If the mount path or a service name changes, change the files and the test together.

## What it needs
A run of `bench-evil-modes.yml`, started by hand.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/evil_provider | The provider these files point at | [README](../evil_provider/README.md) |
| benchmark/runner | Passes `--provider-mode` | [README](../runner/README.md) |
| services/model | Loads these files | [README](../../services/model/README.md) |
| benchmark/decisions | Live configs | [README](../decisions/README.md) |
| CI | Tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
`python -m unittest benchmark.provider_modes.test_provider_modes` (also in `make bench-test`).

## Sources and gaps
Read: the old README, folder listing, `status/BEN-03-provider-modes.md` (head), a search of deploy and workflows.
