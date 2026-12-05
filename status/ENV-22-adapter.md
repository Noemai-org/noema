# Session 2026-12-05 WAT · ENV-22 · IL · Fineract adapter (stacked on noema#1182)
- `services/core/adapters/fineract/`: four writes, no release path, two credentials. See its README for what the target cannot give.
- Conflict raised: `find_effect` and `apply` carry no subject (CON-11). Decision: Architect.
- Next: the least-privilege role in the Vellum seed, a live run, BEN-38 against it.
