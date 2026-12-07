# services/core/platform/masking

Date: 2026-12-06 · Status: built loader for `masking-limits.v1`; only some readers use it

## What this is for

States how many digits of a number may appear unmasked on any outward surface. The answer is four, and it comes from the pack's `masking-limits.v1` document (the contract admits exactly 4, so a looser policy cannot load). `Load` returns a `Limits` value; a document that is not exactly the contract returns a `*masking.Error` and a zero value that reports `Loaded() == false`, so a caller blocks instead of using zero. There is no default.

## Tasks and requirements

- SEC-03 – Masking and redaction on every surface – In review, blocked=true (tasks.csv)
- PERD: REQ-SEC-003, REQ-EXP-002. SoT: AGENT-13, AGENT-16. Ruling A154 as corrected (interim, relayed, not yet committed).

## What is done

`masking.go`: `Load`, `Limits.Loaded`, `MaxUnmaskedRun`, `MinMaskedRun`, `KeptDigits`. Four test functions in `masking_test.go`. Non-test importers found by grep: `explanation` (its validator takes `WithMaskingLimits`), `record/payloadguard`, and `platform/ceilings` (test). The model service reads the same file in Python.

## What is not done

- The core redactor does not read this value (`platform/redaction` has a fixed limit, "no threshold").
- Not yet reading it: `record/reconstruct/project.go`, `explanation/recorder`, and the validator's contiguous-digit match; one shared definition of a digit run (alphabet, separators, count) needs a contract change (old README, noema#468).
- Whether `explanation` has a production caller that attaches the limits: the old README said none, which I did not re-check.

## Blockers and constraints

May import the standard library and `internal/contracts` only. Must not hold a number of its own beyond the contract's constant. The model service's harness still reads its own `account_run_min_digits` from frozen run configs; moving it needs a founders' decision (`status/SEC-03.md`).

## What it needs

SEC-03 review and the Founders' decision above; a contract change for a shared digit-run definition.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `platform/redaction` | related masking, separate limit | [redaction](../redaction/) |
| `platform/ceilings` | `MaxLabelDigitRun` must equal this value | [ceilings](../ceilings/) |
| `explanation` | validator check on digit runs | [explanation](../../explanation/) |
| `record/payloadguard` | append guard | [payloadguard](../../record/payloadguard/) |
| Pack data | the pack's `limits/masking_limits.json` | [packs](../../../../packs/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./platform/masking/`.

## Sources and gaps

Read: `masking.go`, old README, import grep. The old README's list of readers was not re-verified line by line.
