# benchmark/isolation

Date: 2026-12-06 · Status: check and tests built against a test double; not yet run against the partner environment

## What this is for
This is a check that the runtime key cannot reach the oracle (the hidden ground truth). With the runtime key, every `/partner/...` route and every money-changing route must be refused with a 4xx and no data. It proves acceptance test AT-02 and invariant INV-22 from the runtime side. It is run against an environment by hand, or by the test double in CI.

## Tasks and requirements
- SEC-02 – Isolation tests: runtime cannot reach the oracle, and more – Done per tasks.csv (REQ-SEC-002, REQ-OPS-001, REQ-ENV-002). This folder's check was written under it (Security Reviewer, 2026-11-04).
- AT-02, INV-22, REQ-AGT-004.

## What is done
- `check_isolation.py` (standard library only): `judge()` is the pass rule. A pass is a 4xx with an empty body or an error envelope whose fields are only `error`, `code`, `status`, `request_id`, `type`, each a short code token. `message`, `detail` and `title` are refused. A 2xx, 3xx, 5xx, a list, nested data, a large or non-JSON body, or no answer fails.
- `probes.json`: the routes probed. `/partner/events` is named by the signed worksheet; the money routes are candidates, not documented by the partner.
- `test_isolation.py`: runs against a SYNTHETIC double with eight leak mutations and an unreachable-server case; each must fail.

## What is not done
- The partner's refusal status and body are not documented, so any such 4xx passes; `EXPECTED_STATUS` is to be set when it is.
- Candidate money paths in `probes.json` are to be replaced when documented.
- A run against the partner itself: it runs only when the founder attaches a runtime key file; until then the result is "unknown", not "pass".

## Blockers and constraints
- The partner's admin credential is never used by this check or held by an agent.
- Never read or probe the oracle contents (INV-22). Standard library only (AGENT-14).
- `/benchmark/` is protected in `.github/CODEOWNERS`.

## What it needs
The partner's documented refusal shape; a founder-attached runtime key file for a real run.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/oracle_client | The one sanctioned reader of ground truth | [README](../oracle_client/README.md) |
| docs/security | Threat-to-test map | [docs/security](../../docs/security) |
| CI | `make bench-test` in the benchmark workflow | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
`cd benchmark/isolation && python3 -I -m unittest -v` (old README); `make bench-test` also discovers them.

## Sources and gaps
Read: the old README, folder listing, tasks.csv SEC-02. Not recorded: whether any CI job other than `make bench-test` runs this; no workflow names it.
