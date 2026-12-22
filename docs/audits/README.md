# docs/audits

Date: 2026-12-06 · Status: one audit note (TST-04), as written 2026-11-07

## What this is for
This folder holds audit notes: dated, as-built reports on how the code and process match the rules. An audit describes what was found. It defines no requirement and is not acceptance (plan 4.1). Reviewers read it to see which exceptions were found and who decided each. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- TST-04 – Audit of the test suite: no mocks in integration or benchmark packages; no benchmark-only branches; tests before code – Done (tasks.csv)
- REQ-TST-001, REQ-TST-004, REQ-TST-006; AGENT-11, AGENT-12.

## What is done
- [`TST-04-test-suite-audit.md`](TST-04-test-suite-audit.md), audited at `main` 347263f: no mock library found in integration or benchmark packages; test doubles that are not mock libraries are listed; the one benchmark-triggered branch (`BENCH_OUT`) moved out by ruling A55; a PR-history pass found no Trust, Execution, Outcome or Record PR with source strictly before its tests.

## What is not done
- The note's own section 4: CI run history for same-commit P0 PRs was not examined; other Python test packages were searched by import only.
- Its follow-ups (a CI check on test-before-code; a system-resolver test owed by SEC-05 slice 2) are suggestions, none started per the note.

## Blockers and constraints
- An audit is dated: findings describe 347263f, not today. Do not cite it as current without re-checking.

## What it needs
- The Steward to place the follow-ups; owners are named in the note.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Lint rules | Enforce the no-mock rule | [`../../tools/lint`](../../tools/lint) |
| Status note | Task state | [`../../status/TST-04.md`](../../status/TST-04.md) |
| Docs overview | Parent | [`../README.md`](../README.md) |

## How to run its tests
No test command found for this folder. The lint rules the note cites are in `tools/lint`; the Makefile `lint` target runs them (not run here).

## Sources and gaps
- Read: the audit note (sections 1 to 5), `status/TST-04.md` (first lines), tasks.csv.
- Not re-verified: any count or commit in the note.
