# EXE-18, the case client passes the target's own status word through (HO)

State: in review. noema#1755, stacked on noema#1742: it must not merge first, because only noema#1742 makes the core count an unknown word as open. Ruling A2036; REQ-EXE-002, REQ-EXE-007.

## Audit

| Item | Before | Now |
|---|---|---|
| A status other than `OPEN` or `ROUTED` | the whole answer was refused, a finished case included, so the epoch was unknown | passed through unchanged |
| A status that is not a word | refused | refused: empty, blank, over 64 characters, not text, or with a control, hidden or broken character |
| The target's text in an error or a log | never | never; the error holds the class, the HTTP status and a hash |

The bound of 64 characters is `pack.v3`'s own for `terminal_statuses`. The contract gives no character class; printable text is the assumption made here. A pack that declared a finished word with a hidden character would never see it matched, and its cases would stay unreadable.

## Overlaps (24 Dec 2026)

noema#1704 has another client for the same kind of system, `adapters/caseconnector/connector.go`, with its own test for the two words. It needs this change too.

## QA

- Red: `9d9c092c2`. `TestTheTargetsOwnStatusPassesThroughUnchanged` fails: the list is refused as MALFORMED.
- Hand mutants: 10, each built and killed.
- Boundaries: 64 and 65 characters, two-byte characters, 10,000 rows over 100 pages, 10,000 rows in one answer over the client's response bound, a bad word on the last page.
- Try to break: text that looks like a command, a query or a format string is data and passes unchanged; a list that mixes good and bad words is refused whole, never shortened.
- Changed test: `TestSchemaDriftIsUnknown` used `CLOSED` as its unknown status. It is a word now, so the case uses an empty one.
- Not applicable: wrong tenant and a crash at each step (no change to either path).

# Session 2026-12-24 16:00 WAT · EXE-18

## Session summary
- What changed (PR links): noema#1755.
- Why: one finished case made every later intent about the matter fail.
- Risks, and how they are contained: a new word reaches the core; noema#1742 counts it as open.
- Tests added (REQ, INV, US or EC IDs): `case_status_test.go` (REQ-EXE-002, REQ-EXE-007; INV-19, AGENT-09, AGENT-13).
- Regression cases added: `TestTheTargetsOwnStatusPassesThroughUnchanged`.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: HO takes this into release B, after release A.
- Open questions (owner): none.
- Files to read first: `adapters/synthetic_tushe/case_client.go`.
- Do not touch: the core's rule for an unknown word (noema#1742).
