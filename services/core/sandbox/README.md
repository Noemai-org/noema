# sandbox

The developer sandbox's domain and routes (SBX-01 to SBX-04; REQ-SBX-001 to REQ-SBX-004, proposed in `CR-2026-12-31-product-design-v3-1`). Design v3.2 sections 9 and 10. It is a package of the core service, not a third deployable (design 12B).

## What it holds

| File | What |
|---|---|
| `scenarios.go` | the twelve starter scenarios, their allowed outcomes (E38) and whether each can run now |
| `faults.go` | the failure-injection catalogue; a fault with no producer is unavailable and its scenario is Blocked |
| `attack.go` | the three verdicts the judge gives, production refusal (E23), and `NormaliseVerdict` (anything else is Unobservable, E29) |
| `process.go` | `ProcessExecutor`: runs the real "Break my agent" CLI (`benchmark/hostile/attack_run.py`) as a child process with PATH only, a deadline and a bounded read |
| `conformance.go` | the five statuses and the roll-up; Blocked and Not run never pass |
| `readiness.go` | the dated, expiring, deployment-bound attestation; a developer's own run is a rehearsal |
| `opcontract.go` | the ten-section validator and fail-closed text classification |
| `config.go` | the three Founder values; no default in code |
| `http.go` | five routes under `/sandbox/api/v1`; a session of another origin is a plain not-found (E18) |

## Run the tests

```bash
cd services/core && go test -count=1 ./sandbox
```

## Not here

Runs through the real door, reset, fault application, signing, the receipt tamper check and the Decurrent-run readiness test are not built; their routes are not registered. See `status/SBX-01.md`.
