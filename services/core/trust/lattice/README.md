# trust/lattice

The effect-state lattice of Trust's decision (TRU-16, N1). **Implements** REQ-TRU-013 (SoT INV-14, INV-32; AGENT-16).

- **The nine core states** (`States()`): `EFFECT_CONFIRMED`, `EFFECT_ABSENT_CONFIRMED`, `EFFECT_PENDING`, `EFFECT_UNKNOWN`, `CORRECTION_CONFIRMED`, `CORRECTION_PENDING`, `CONTRADICTORY`, `ORDER_UNCERTAIN`, `INSUFFICIENT_EVIDENCE`.
- **The pack's table** (`Load`): each classification the pack names maps onto one core state and declares `terminal`, `freezes_target` and a `finality` of `IRREVOCABLE`, `REVOCABLE_WITHIN` (with a positive `window_seconds`) or `UNDECLARED`. A closed shape: every member present, none unknown or repeated, no data after the document. A table that is not exactly right is refused whole and maps nothing. **The shape is provisional until `pack.v2` (CON-10) names the field.**
- **Fail closed** (`Lookup`): a classification the table does not name, an empty name, another case, or the zero table is `INSUFFICIENT_EVIDENCE` with finality `UNDECLARED`.
- **No clock, no default.** Only `IRREVOCABLE` is final (`Final()`); elapsed time is never proof of finality. Every window is a Founder value in the pack (AGENT-16).
- **No pack word in the core.** A test scans this package's source for any upper-case string literal that is not a core state or a finality kind.

Nothing composes this package yet; the decision table that reads it is TRU-17. Tests: `go test ./trust/lattice/`.
