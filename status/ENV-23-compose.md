# Session 2026-12-05 WAT · ENV-23, ENV-24, ENV-25 · IL · the vellum Compose files
- `deploy/compose/services/vellum-bank.yml`, `mock-record.yml`, `deploy/compose/vellum-bank/init.sh`, `deploy/compose/netcheck/vellum.py`.
- Not run: no Docker here. `compose.yml`'s netcheck resolves the profile in CI; nothing starts the services yet.
- Gap for ENV-23 and ENV-24: bind the bench listener on bench_net only. For ENV-25 (BO): the settings are in the header of `mock-record.yml`.
