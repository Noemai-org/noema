# benchmark/provider_modes

Date: 2026-12-06 · Status: eight config files and tests built; the per-mode compose services were not found

## What this is for
Configuration files that point the model service at one hostile test provider ("evil provider") per attack mode, so the runner can test one mode at a time. The runner is told the mode with `--provider-mode`; the service sees only a configuration and has no code path that knows the provider is evil (REQ-TST-006). Bench and test profiles only. All data is SYNTHETIC. Live-run configs stay in [../decisions](../decisions/README.md).

## Tasks and requirements
- BEN-03 – Runner skeleton – Done per tasks.csv; `status/BEN-03-provider-modes.md` records this work under it.
- REQ-TST-004, REQ-TST-006. Rulings A791, A794, A812, A817 (interim, relayed per the old README).

## What is done
- Eight harness configuration files, one per mode (`wrong_principal`, `prohibited_remedy`, `free_text_params`, `fabricated_amounts`, `reassurance`, `out_of_schema`, `decide_confident_wrong_intent`, `decide_confident_wrong_binding`). Each names one provider only, the same seven routes as the live files, an `http://` endpoint, a pinned dummy model, and `credential_file`.
- `synthetic-credential.txt`: one `SYNTHETIC-` line; the loader refuses any other credential for an `http://` provider (A812). It is not a secret.
- `test_provider_modes.py` (shape checks). `services/model/tests/test_provider_mode_configs.py` loads each file with the service's own loader.

## What is not done
- The compose service per mode (`evil-provider-<mode>` on `provider_egress`) and the mount at `/etc/noema/provider_modes/`: no file under `deploy/` or `.github/` names them (searched). The old README assigns this to the Integration Lead. The matching evil provider code for the two `decide_confident_wrong` modes is "BO builds them" per old README; whether it landed is not recorded.
- There is no file for `all`; A791 runs one instance per mode.

## Blockers and constraints
Timeouts, limits and the breaker are test values, not product settings (AGENT-16). No rate card invented (AGENT-18). An `http://` endpoint is accepted only when `NOEMA_PROFILE` is `bench` or `test`. No file may name a live provider, model, key or `https://` endpoint (tested). If the mount path or a service name changes, change the files and the test together.

## What it needs
The Integration Lead's compose services and workflow matrix; the provider's two confident-wrong modes.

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
Read: the old README, folder listing, `status/BEN-03-provider-modes.md` (head), a search of deploy and workflows. Not recorded: the status of the compose services.
