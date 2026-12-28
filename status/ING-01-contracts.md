# Session 2026-12-28 · ING-01 (contracts) · IO: SR's open conditions on noema#1860

## Session summary
- What changed (PR noema#1860): `tools/contracts/test_ing01_sr_conditions.py` gains `test_each_character_outside_the_alphabet_is_refused_on_its_own` (REQ-TRU-019; A2248, INV-12): one bad nonce per character (`+`, `/`, `=`, `.`, `~`, a space, a newline, `é`, U+2028, `!`, `@`, `%`). SR's mutant (a class that adds only `+`) was caught by the exact-pattern test alone, because the mixed bad value in `test_the_bounds_and_the_alphabet` also holds `/`. Hand mutant run here: `agent-request-signature.v1.json` nonce pattern changed to `^[A-Za-z0-9_+-]{22,128}$` makes the new test and the exact-pattern test fail; the schema was restored. The test passes on the committed schema, so it is a pin with no red commit.
- Conditions 7 and 8 of SR's first read (carried as "name the task, BO2 owner"):
  - 7. `follow` takes a bare `proposal_id`, so a wrong-principal test is owed when the verb is built: **ING-05** (owner BO2 in `tasks.csv`; its "Done when" already requires wrong-tenant and wrong-person requests refused without revealing whether the resource exists). The test belongs where `follow` is implemented (ING-08, API and MCP) and is checked by ING-05's done-when; a contract schema cannot enforce it.
  - 8. Nothing in the contract PRs enforces the A2051 digit-run rule on fixtures. The Record-side guard is **REC-10** (owner C1). A scan of the agent-access fixtures has no task: **needs a ruling or an owner** (the Steward or Architect names it); IO names none, and nothing in `contracts/fixtures` was found with a digit run longer than four by SR's read of 25 Dec.
- Tests run: `python3 -m unittest tools.contracts.test_ing01_sr_conditions` (9 tests OK); the committed `generate.py --check` is unaffected (no schema change).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when `follow` is built (ING-08), add the wrong-principal test named above.
- Do not touch: the generated registry by hand.
