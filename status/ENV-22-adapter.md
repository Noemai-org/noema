# Session 2026-12-05 WAT · ENV-22 · IL · Fineract adapter (stacked on noema#1182)
- `services/core/adapters/fineract/`: four writes, no release path, two credentials. See its README for what the target cannot give.
- Conflict raised: `find_effect` and `apply` carry no subject (CON-11). Decision: Architect.
- Next: the least-privilege role in the Vellum seed, a live run, BEN-38 against it.

# Session 2026-12-05 WAT (second) · ENV-22 · IL · live run
- The stack run found two requests Fineract refuses (hold without `reasonForBlock`, deposit without `paymentTypeId`); fixed test-first. `qualshim_test.go` (tag `qualshim`) lets the BEN-38 kit drive the adapter.
- Run 47544949839: deposit and hold qualify at tier C (details on noema#1197). `undo` and `client_update` are not qualified.
- Open: the CON-11 subject conflict (Architect).

# Session 2026-12-05 WAT (third) · ENV-22 · IL · A886, A887, A885
- find_effect reads the named subject; SUBJECT_MISMATCH; undo only of a posting (an undo of a hold had been sent as APPLIED); APPLIED only from the record; base address checked.
