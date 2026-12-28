# benchmark/evil_provider/recorded

Date: 2026-12-06 · Status: empty on purpose; waits for a real recorded exchange

## What this is for
This folder is for recorded request and response pairs of the real OpenAI Decisions API, as `<name>.request.json` and `<name>.response.json`. They pin the evil provider's decisions route and the model service's adapter to the same recorded shape instead of to a guess.

## Tasks and requirements
- SEC-06 – Evil provider – In progress, blocked = true per tasks.csv. REQ-TST-004. See the [parent README](../README.md).

## What is done
Only this README. `decisions_format.PROVISIONAL` is `True` while the folder holds no pair, and `test_recorded.py` is written to fail when a pair appears without the format being updated.

## What is not done
No pair has been recorded (checked with `ls`). The old README gives the reasons: no vendor key and no vendor documentation in the repository.

## Blockers and constraints
Synthetic inputs only. Never record a secret, key or real customer string (AGENTS section 10). A real recording needs a vendor key and approved data terms (PERD R-18).

## What it needs
A vendor key (never stored in the repo) and a person to approve the recording.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/evil_provider | Reads this folder through `test_recorded.py` | [README](../README.md) |
| services/model | The adapter is tested against the same fixtures (per old README) | [README](../../../services/model/README.md) |

## How to run its tests
`make bench-test` runs `test_recorded.py`.

## Sources and gaps
Read: the old README and `decisions_format.py`. Not recorded: whether the model-service adapter test already uses these fixtures.
