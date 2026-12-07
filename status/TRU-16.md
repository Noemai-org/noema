# Session 2026-12-05 05:50 WAT · TRU-16

## Session summary
- What changed (PR noema#1176): new package `services/core/trust/lattice`: the nine core states, a strict loader for the pack's classification table (closed shape, no repeated member, window 1 to 2^53-1), a fail-closed `Lookup`, `Final()` true only for `IRREVOCABLE`, a README.
- Why: N1 (REQ-TRU-013). The decision table (TRU-17) needs the lattice and finality declared as pack data, never named in the core.
- Risks, and how they are contained: the table's JSON shape is my provisional reading, because `pack.v2` (CON-10, C2) does not name the field yet; only the loader changes if it differs. Nothing imports the package, so no behaviour moves.
- Tests added (REQ-TRU-013; INV-14, INV-32): `lattice_test.go` (six tests, 25 malformed tables). Hand mutants: 8 run, 8 killed.
- Regression cases added: the 25 malformed tables. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: TRU-17 reads `Lookup(...)`; C2's `pack.v2` names the field and the fintech pack's classifications and windows come from the Founders (PCK-08).
- Files to read first: `services/core/trust/lattice/README.md`. Do not touch: the nine states without a decision record.

# Session 2026-12-05 21:00 WAT · TRU-16 (SR finding: a member repeated in another letter case)

## Session summary
- What changed (PR noema#1176): red `600e2aa8` (three cases in `TestATableThatIsNotExactlyRightIsRefusedWhole`: `state` then `State`, `Terminal` alone, a nested `Kind`: all loaded); the green makes `Load` refuse any key that is not exactly a defined member name, before the repeat check.
- Why: `encoding/json` matches struct fields without regard to case, so the later spelling won on the member that decides whether a correction is eligible.
- Risks, and how they are contained: the defined names are a closed set beside the struct tags; the red cases fail if a name is added to one and not the other.
- Tests added: REQ-TRU-013. Debt: none. Conflicts raised: none.
