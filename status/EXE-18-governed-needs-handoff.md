# Session 2026-12-24 · EXE-18 (GOVERNED needs a handoff)

## Audit and overlap
| REQ-TRU-017 as A1855 amends it | Before | Built here |
|---|---|---|
| GOVERNED is refused without a declared handoff step | No | `modes.CheckHandoff`, called by `modes.Decide`; the fact is read from the loaded pack |
| ... and without a chosen destination; the console only is one | No | The fact is read through the tenant's own admin login: the capability's choice, else the tenant's default |
| The prior mode stays active | Yes, for every refusal | Tested for these two |
| A bench tenant can be given a destination | Only by an operator's token | `modeinit --handoffs-file`, through the same store and Record event |

Overlap: noema#1628 and noema#1637 change `trust/modes`, `modesource`, `cmd/ops` and `cmd/modeinit`. noema#1628 is in this stack. `deploy/compose/bench-modes.yml` is IL's to review.

## Merge order: hold
**Do not merge before the `fin` pack declares its handoff.** Until then every GOVERNED setting of that pack is refused, which is the rule working, and `make bench-up` with `NOEMA_BENCH_MODES` would stop at its first setting. That pack waits for two rulings (`status/EXE-18-fintech-handoff.md`, noema draft).

## Session summary
- What changed: two refusal codes, `HANDOFF_STEP_REQUIRED` and `HANDOFF_DESTINATION_REQUIRED` (409 on the route); two facts of the GOVERNED basis; one argument of `modeinit`.
- Risks, and how they are contained: a choice that cannot be read is a fault, and nothing is set. The facts are read before the transaction that writes the mode; a choice is never taken back (migration 0091 keeps every version), though it can be changed between the two reads to one the pack does not hand over to. The delivery then fails closed: nothing is sent, the matter stays ESCALATING with an alert.
- Not judged again: a GOVERNED setting stored before this change stays. No migration rewrites it (stored history is not rewritten). An operator who changes it meets the rule.
- Tests added (REQ-TRU-017, REQ-SEC-004, REQ-AUD-001): `trust/modes/handoff_test.go`, `modesource/handoff_test.go`, `cmd/modeinit/choices_test.go`, the route's answers.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the rulings on the `fin` pack.
- Open questions (owner): should a stored GOVERNED setting with no handoff be capped at ASSISTED at run time (Architect)?
- Files to read first: `trust/modes/decide.go`. Do not touch: migration 0091.

## Adversarial QA (24 Dec 2026)
- Hand mutants: 23, each caught by a named test: the rule (step, destination, synthetic exempt, asked of every raise), the facts (own choice, default, their order, console or connector always allowed, unreadable read as none, unknown capability, no steps), the pack's handoff dropped, the route's code, and eight of the command (failure ignored, override, no commit, twice, version, size, trailing text, null).
- Boundaries: another tenant's choice, a choice of a kind the pack does not hand over to, a later choice, a cancelled read, a renamed database function, an empty and an oversized file, a second run.
- The full core suite passed locally (`go test ./... -p 3`, PostgreSQL 16; CI runs 17). The bench overlay's own test passed; the bench stack itself was not started.
