# services/core/platform/telemetry/corrcheck

Date: 2026-12-22 · Status: built (OBS-04); not scheduled anywhere

## What this is for

A read-only checker of the correlation chain (SoT 43.11, REQ-AUD-004, AGENT-13) in three places. `CheckCorrelation` and `CheckChain` take Record rows: every row has a correlation ID of the contract's shape that is the case's own, equal in the signed body, and in the payload where one names it; every row has its event ID; a grant, decision or verdict event's object is one; a receipt names its grant, a read names its receipt and verdict, a verdict names its receipt; each link points to an event of the same case; a case reported as completed holds a verdict. `CheckLogLine` takes one JSON log line of the request path and requires a `correlation_id` of the contract's shape. `CheckSamples` takes the exposed metric series and refuses a label named for an identifier or a person, and a label value that is an identifier, a digit run or free text. A finding carries a kind, the event and fixed text, never a payload, log or label value.

## Tasks and requirements

- OBS-04 (P10). PERD: REQ-AUD-004, REQ-OBS-002; SoT 43.11, 49; PERD 44.1 and 44.2.

## What is done

`corrcheck.go` and its tests, including the negative cases (a missing or foreign correlation ID, a body that disagrees, a broken or dangling link, a log line with no chain, a series with an identifier). The real-flow test is `adapters/obs04_e2e/obs04_test.go`: the chain of a completed US-06 case passes, and the same rows with a link broken are flagged.

## What is not done

- The rules cover the identifiers the emitters write today (verified on a real run). Events of other types carry only the row-level checks.
- Nothing runs it on a schedule or in CI against a live chain; the log path is not a replacement for the log linter of REC-02 (the full PERD 44.2 field set).
- Metrics have no exemplars in this code, so there is no exemplar path.
- The correlation shape is a copy of `record/chain`'s (corr_ and 2 to 32 letters or digits), as `platform/telemetry` also holds one.

## Blockers and constraints

Standard library, `record/chain` (the row type) and `platform/metrics` (the sample type). Reads, repairs nothing.

## What it needs

A caller: the Record verification job or the nightly report (REC-05, OBS-02).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `record/chain` | the row type | [chain](../../../record/chain/) |
| `platform/telemetry` | writes the chain it checks | [telemetry](../) |
| `platform/redaction` | the log handler the log check expects in front of the output | [redaction](../../redaction/) |

## How to run its tests

`cd services/core && go test -race ./platform/telemetry/...`.

## Sources and gaps

Read: `record/chain`, `record/completeness`, a real run's rows (printed from the US-06 stack).
