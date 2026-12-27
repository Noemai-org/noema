# benchmark/hidden: the G3 hidden layer (A2329, A2331, A2332)

What it does: a public wrapper over the repository's own generator that runs on a seed only the Founder holds, a published spec (`SPEC.md`), the fingerprint check against `status/G3.md`, the reducer to totals, and the canary verdict. REQs: REQ-TST-013, REQ-BEN-004; SoT 40.3; INV-22.

Run its tests: `python3 -m unittest benchmark.hidden.test_hidden tools.ci.test_g3_hidden_workflow` and `python3 -m mypy -p benchmark.hidden --config-file benchmark/pyproject.toml`. The tests use a throwaway seed made up in the test file, never a Founder seed.

Commands (the seed comes only from the environment variable `NOEMA_HIDDEN_SEED`; every line printed is a fixed word): `fingerprint --kind practice|final`, `generate --out DIR`, `totals --kind K [--scorecard F] [--canary-scorecard F] --out F`, `verdict --totals F`, `canary-run`.

Workflow: `.github/workflows/g3-hidden.yml`, Environment `g3-hidden`, secret `G3_HIDDEN_SEED`. Not wired yet: scoring the real run and the canary (the canary build does not exist; see `status/G3-hidden.md`).
