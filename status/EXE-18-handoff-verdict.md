# Session 2026-12-24 · EXE-18 (Outcome proves that a handoff arrived)

## Audit and overlap
| Item | On `main` | Built here |
|---|---|---|
| Outcome reads an operator's opening back and issues the verdict (A1879, A1891) | No | `outcome/handoff`, one `VERDICT` event about the handoff, `handoff_verified` |
| A handoff sent to a channel is verified by the verdict of its own delivery (A1869) | No link from the verdict to the handoff | The same row, resting on the ACHIEVED verdict of a receipt of a delivery step |
| Readers of `VERDICT` do not take a handoff's for a write's | They would: slot settling stopped, a retry lost its authority, a write without a verdict read as complete, a reconstruction failed | Each leaves it out (`chain.Row.AboutHandoff`) |
| Investigation moves to ESCALATED only then (A1882) | No | Next pull request |

Overlap: no open pull request edits `outcome/`, `execution/slotsettle` or `execution/recovery/order.go`. Open pull requests hold migrations 0072 to 0074 and 0080 to 0084; this is 0092 of this task's block (A34: the later to merge renumbers).

## Session summary
- What changed: contract `handoff-verdict-payload.v1` (new file), migration 0092, package `outcome/handoff`, four readers.
- Why: a handoff is delivered only when Noema proves it (INV-04).
- Risks, and how they are contained: a false row. The database checks each row against the Record, Outcome's own tables and the setting version the decision was bound to, for every writer.
- Tests added (REQ-TRU-010, REQ-SEC-004, REQ-AUD-001, REQ-AUD-002, REQ-RCV-001; INV-04, INV-12; EC-E16): `outcome/handoff/handoff_test.go` and one in each of `execution/slotsettle`, `execution/recovery`, `record/completeness`, `record/reconstruct`.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- 14 hand mutants, each caught. Five survived a first round and the tests were made sharper: an already verified delivery filling the page, a true opening of a handoff to a channel, a verdict that rests on another event, a SHADOW delivery, a stored verdict and its event that disagree.
- Boundary and fault cases: no opening, an opening of a channel handoff, a delivery of a console handoff, no setting, SHADOW, a later setting, a log step's verdict, UNKNOWN / NOT_ACHIEVED / PENDING, six sweeps at once, a refused append, another tenant's login, a page of one.
- What this does not prove: nothing calls the sweep yet, and no investigation moves on it.
- Known follow-ups: the reconstruction withholds the payload of this `VERDICT` (it matches no served shape), and shows the opening from `HANDOFF_OPENED`. `benchmark/governed/extract.py` refuses a `VERDICT` whose payload is withheld; no benchmark case has such an event today, and scoring is not this task's to change (owner: the benchmark).
- Local database runs used PostgreSQL 16.16 with the repository's vendored pgsodium; the 17.11 result is CI's.

## Pre-work for the next agent
- Exact next step: compose the sweep, and let an investigation reach ESCALATED only with a `handoff_verified` row.
- Files to read first: `services/core/outcome/handoff/handoff.go`, `migrations/0092_handoff_verified.sql`. Do not touch: the stored history.
