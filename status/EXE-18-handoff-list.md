# Session 2026-12-24 · EXE-18 (the list of handoffs the operator console reads)

## Audit and overlap
| Item | On `main` or the base | Built here |
|---|---|---|
| Trust records what an ESCALATE is about, with the target masked | The binding held the ids and not what the console shows | `trust/recorder/handoff_binding.go`: `handoff {unresolved, target_masked, evidence_ref}` on DECISION_MADE |
| A tenant-scoped read of the handoffs | None | migration `0096_handoff_list.sql`, `orchestrator/handoff/delivery/list.go` |
| One status for each handoff | The courier's rule, with no reader | The same rule, read for the list |
| The route, the page and the console's role | IO's design, noema#1685 | Not built: they are IO's |

Overlap: noema#1685 (IO) holds the response contract `console-handoff-list.v1`. No path is shared.

## Session summary
- What changed: `delivery.List` returns one tenant's handoffs, newest first, by page, with an unopened filter.
- Why: the brief's item 3.
- Risks, and how they are contained:
  - The function is SECURITY DEFINER and reads for the login's own tenant alone. A login of any other power has no right to run it, and it refuses a login with no tenant by itself.
  - Two investigations can share a correlation. The list then names neither: it cannot tell whose handoff it is.
- Tests added (REQ-TRU-010, REQ-UI-003, REQ-SEC-004, REQ-AUD-001; INV-04, INV-12, AGENT-13): `orchestrator/handoff/delivery/list_test.go`, and cases in `trust/recorder`, `trust/intake` and `orchestrator/portadapters/trust`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## For IO (noema#1685)
- The reader gives codes and masked values. The pack's words, `as_of`, `list_version`, the kill-switch view and the cursor's wrapping are the console's.
- A handoff with no channel setting has no destination and no label, and the contract requires both.
- A SHADOW handoff is never opened, so it stays in the unopened filter.
- A decision made before this change has no `handoff` member: its target and its unresolved item are empty. Its mode may be empty too.
- The console's own database role needs a migration of its own: the tenant line of the function, the three read policies and EXECUTE.

## Pre-work for the next agent
- Exact next step: IO's route calls `delivery.List`.
- Open questions (owner): what the console shows for NOT_CONFIGURED, and whether SHADOW rows belong in the unopened filter (IO, Architect).
- Files to read first: `services/core/orchestrator/handoff/delivery/list.go`, the header of migration 0096.
- Do not touch: `next.go` without reading `list.go`; both follow one rule.

## Adversarial QA
- Red seen in CI on `113d7a3c7`, job `tests (2)`: https://github.com/Noemai-org/noema/actions/runs/51557098705/job/159343015978. First failing line: `list_test.go:73: {Rows:[] Next:0}`.
- Hand mutants: 40. 37 were killed, one of them by making the test hang until its limit. Eight survived the first run; five have a test now, `HAVING count(*) = 1` among them. Three still survive, because a second layer refuses the same thing: the tenant of a page (the row policy of `record_event`), an early check of the recorder (`members()` checks again), and the function's own refusal of a login with no tenant (EXECUTE is granted to the control-plane login alone, so the others stop there).
- The full core suite passed on this branch (`go test ./...`, PostgreSQL 16.16 locally; the 17.11 result is CI's).
- Boundaries: an empty list, a page boundary, a replaced handoff, an opening, the kill switch before and after a send, a lost process after the send.
- Try to break: another tenant's login, the logins of the other powers, and a listing that would write (it writes nothing).
- Migration 0096 needs one independent read (A685).
