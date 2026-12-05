# BEN-38 · qualification kit

# Session 2026-12-05 · BEN-38

## Session summary
- What changed: `benchmark/connector_kit/` (kit, reference double, 6 tests). Stacked on noema#1182 (CON-11, A864).
- Why: REQ-TST-012; a tier has to rest on observed behaviour, not on what `describe` claims.
- Risks: the B/C split is INFERRED; the double is not the reference build.
- Tests added: REQ-TST-012, INV-34, INV-37, INV-38.
- Not done: no HTTP adapter to a real target (ENV-23/ENV-25), no signing, no run against the reference build, so "Done when" is met only against the double.

## Pre-work for the next agent
- Exact next step: an adapter that implements `kit.Target` over a connector mapping, once the reference target exists.
- Open questions (Architect): which missing guarantees tier B tolerates; whether a false absence needs its own `missing_guarantees` value.
- Do not touch: `benchmark/qualification/` (a different thing).

# Session 2026-12-05 · BEN-38 · A884

- A884 replaces the inferred B/C split; NO_AUTHORITATIVE_ABSENCE; expiry gives C; the record is connector-qualification-record.v1 (A864). Both open Architect questions above are closed.
- Open: the contract does not yet list NO_AUTHORITATIVE_ABSENCE (IL, noema#1182): the schema check for that one case is not run until it does.
