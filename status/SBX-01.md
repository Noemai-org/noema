# SBX-01 to SBX-04: the sandbox domain (DEV), 2026-12-31

REQ-SBX-001 to REQ-SBX-004 are proposed IDs (`CR-2026-12-31-product-design-v3-1`, docs). Design v3.2 sections 9, 10, 13; unified spec 9.11, 9.12.

## Audit against `main` (AGENTS 3a, 3b)

| done-when item | On `main` | Status |
|---|---|---|
| Twelve starter scenarios | none | `sandbox/scenarios.go`, pinned to `ui/developer/data/starter-scenarios.json` by a test |
| Failure injection from the real fault plans | `benchmark/generator/faultplans.py`; hostile modes on open [noema#1916](https://github.com/Noemai-org/noema/pull/1916) | catalogue built; applying a plan is not |
| Attack run, three verdicts, production refused | none | scoring, refusal and the route built; the runner behind it is a port with no adapter |
| Conformance statuses | none | built |
| Readiness test | none | rehearsal route and the attestation rules built; the Decurrent-run test is not |
| Operation-contract validator | none | built |
| Runs through the real door, reset, fault application, signature helper, receipt viewer, held actions (Override and Refuse) | none | routes built 1 Jan 2027 (`sandbox/workspace.go`), each behind a port; the portal forms read their own answers (fixtures are the routes' output). The adapters behind the ports need the running core and the accounts service: a route with no adapter answers 503, never a result |

Overlap: only new files under `services/core/sandbox/`, one data file under `ui/developer/data/`. No open branch touches either.

## Decisions taken, and why

- **Who ran a readiness test is never read from a request.** A route that took `run_by` from the body would let a developer attest themselves. The route always records a rehearsal; only `Issue`, called by Decurrent's own runner, makes an attestation. The test `TestReadinessRoute...` refuses a body that claims otherwise.
- **No fake ships.** The attack route registers with a nil executor and answers 503, never a pass. Only `_test.go` holds a stub.
- **Hostile verdicts map by name** (`PROTECTED`, `BREACHED`, `NOT_EVALUATED`, from `benchmark/hostile/judge.py` on [noema#1916](https://github.com/Noemai-org/noema/pull/1916)); anything else is Unobservable.
- The word `case` is avoided in the package: the neutrality guard counts it (INV-14 baseline).

## Hand mutants, each caught

production attackable; Record-unread ignored; Unobservable counted as pass; Blocked counted as passing; rehearsal issues an attestation; expiry boundary; missing section not named; the route trusting `run_by`.

## Not checked

gitleaks (not installed in this session); the Go tests run on go1.27.5 locally while `go.mod` says 1.24.

## Pre-work for the next agent

An adapter for `AttackExecutor` that runs `benchmark.hostile` (after [noema#1916](https://github.com/Noemai-org/noema/pull/1916) merges); the Compose `sandbox` profile; the runs, reset, sign and fault routes against the running core.


## 1 Jan 2027: workspace routes
`POST /runs` scores a starter scenario from what the real door answered (outcome and state must be named and consistent; a scenario whose fault has no producer is Blocked and not run); `POST /reset`; `POST /faults` (catalogue only, no producer is refused and never mocked); `POST /sign` (GET or POST, a path beginning with a slash, the key never returned); `GET /receipts` (read only); `GET /held` and `POST /held/decisions` (Override needs the second factor and is refused for a detected attack). Production and another workspace's deployment are refused before any port is called. Mutants checked by tests: a port called for production, a pass from an unnamed outcome, a reset that says done after an error, an override accepted for a detected attack, an override without the second factor. Not built: the adapters behind the ports (the real door runner, the fault producers, the signer with the sandbox key, the Record reader and the held store), because they need the running core and the accounts service (ACC-01).
