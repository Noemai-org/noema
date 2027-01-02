# Session 2027-01-02 · ING-23

## Session summary
- What changed: `outcome-updated.v2` (callback events of a held or handed-off action; oneOf three shapes), fixtures (red first), inventory row, README note, regenerated models, `not_legacy` excuse for v1; the deliverer in `outcome/callbacks` (`deliver.go`, `deliver_test.go`), ports for the Record, signer, poster and sent-store.
- Stack: cut from [noema#2138](https://github.com/Noemai-org/noema/pull/2138) (record-event.v8, which carries the hold-reason branch of noema#2071 and sits on [noema#2124](https://github.com/Noemai-org/noema/pull/2124)). R16: #2138 is the canonical hold contract.
- Tests (red first, then green): Record-first, same event_id and bytes on retry after a timeout, exactly one expired notice, budget never exceeded, a receiver refusal not retried, 429 retried, template-only summary, no default for the budget or the timeout, a valid v2 body per kind. Mutants: Record check off, sent-store off, budget `<=`, 429 retry off: each caught.
- Not built: production Poster over `platform/egress`, the sent-store table (migration), the signer (key handling is an [OPEN] decision), the reader from Record events to Facts, the read route, the gate change for action-proposal.v2.

## Pre-work for the next agent
- Files to read first: `outcome/callbacks/README.md`, `contracts/schemas/outcome-updated.v2.json`.
- Do not touch: pinned contracts; outcome-updated.v1.
