# services/core/evidence/readhostility

Date: 2026-12-06 · Status: tests only, no production code

## What this is for

These tests show what the Evidence read path does with each fault the hostility proxy can produce: refusals, corrupted or drifted answers, clock skew, near timeouts, silence and stale reads. They exist so a reader can see that a bad answer becomes UNAVAILABLE or UNKNOWN and never a fact. `testdata/read_hostility_recordings.json` holds the recorded exchanges (data only).

## Tasks and requirements

- EVD-05 – Read hostility (the hostility-proxy part, A717; the Tushe-contract part stays with ENV-03) – Backlog (tasks.csv), though the tests exist
- ENV-03 – Go adapter interfaces and the Tushe part – In progress, blocked=true
- PERD REQs: REQ-CTX-008, REQ-CTX-002, REQ-TST-004, REQ-ENV-005. SoT: INV-07, INV-19, INV-23, INV-01, INV-02. EC-S19, EC-T09, US-21.

## What is done

- 22 fault families times 3 reads (ledger, switch, destination) = 66 recorded exchanges, produced by the real hostility proxy (`TestReadHostilityExchanges` in `benchmark/hostility_proxy/internal/proxy/record_read_hostility_test.go`; it fails if the committed file differs, AGENT-12).
- Results asserted: refusals give UNAVAILABLE with one request and no retry; drift and corruption give UNKNOWN (MALFORMED), the unknown enum never a state; clock skew is recorded as sent; near-timeout beyond the deadline gives UNAVAILABLE (TIMEOUT); silence gives UNAVAILABLE; a stale read of a non-final state gives UNKNOWN. The other two reads of the transaction still succeed.
- `TestNoModelIsInTheReadPath` fails if the driven packages reach a model, explanation, provider or voice package. Replay and drift tests: `replay_test.go`, `hostility_test.go`.

## What is not done

- No read retries or backoff exist (OD-P-112 stays open; read retry budget 0 beyond EVD-02's one refresh, A728). Pagination faults (EC-E13), event-feed faults and a stale answer of an already final state are not shown here (recorded known limitation, caught at dispatch revalidation, REQ-EXE-003).
- Added fields read as UNKNOWN, a conflict recorded as SOT-C-35 (safer reading applied).
- The attempt count named in `EVIDENCE_READ` is not recorded anywhere yet.

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. Faults must come from the proxy, never mocked in-test (AGENT-12). Agents do not set retry budgets (AGENT-16).

## What it needs

Re-recording when the proxy changes: `NOEMA_RECORD_READ_HOSTILITY=1 go test ./internal/proxy -run TestReadHostilityExchanges` from `benchmark/hostility_proxy`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/portread`, `layer` | the code under test | [../portread](../portread/README.md) |
| Hostility proxy | produces the recordings | [../../../../benchmark/hostility_proxy](../../../../benchmark/hostility_proxy/README.md) |
| CI | proxy and core workflows | [hostility-proxy.yml](../../../../.github/workflows/hostility-proxy.yml), [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./evidence/readhostility/` (no database). `go test -race ./...` in `benchmark/hostility_proxy/` regenerates and compares.

## Sources and gaps

Read: old README, test file names, tasks.csv. Not recorded: whether EVD-05 is complete beyond this part.
