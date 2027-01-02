# Session 2027-01-02 · ING-23

## Session summary
- What changed: `outcome-updated.v2` (callback events of a held or handed-off action; oneOf three shapes), fixtures (red first), inventory row, README note, regenerated models, `not_legacy` excuse for v1; the deliverer in `outcome/callbacks` (`deliver.go`, `deliver_test.go`), ports for the Record, signer, poster and sent-store.
- Stack: cut from [noema#2138](https://github.com/Noemai-org/noema/pull/2138) (record-event.v8, which carries the hold-reason branch of noema#2071 and sits on [noema#2124](https://github.com/Noemai-org/noema/pull/2124)). R16: #2138 is the canonical hold contract.
- Tests (red first, then green): Record-first, same event_id and bytes on retry after a timeout, exactly one expired notice, budget never exceeded, a receiver refusal not retried, 429 retried, template-only summary, no default for the budget or the timeout, a valid v2 body per kind. Mutants: Record check off, sent-store off, budget `<=`, 429 retry off: each caught.
- Not built: production Poster over `platform/egress`, the sent-store table (migration), the signer (key handling is an [OPEN] decision), the reader from Record events to Facts, the read route, the gate change for action-proposal.v2.

## Pre-work for the next agent
- Files to read first: `outcome/callbacks/README.md`, `contracts/schemas/outcome-updated.v2.json`.
- Do not touch: pinned contracts; outcome-updated.v1.


# Session 2027-01-02 (R27, R37; SR2's conditions) · ING-23 (BO2)

## Session summary
- What changed: the deliverer now takes the Founder's schedule of 2 Jan 2027 (R27) as required config with no default: `Attempts`, `FirstDelay`, `DelayCap`, `Timeout`, `TenantConcurrency` (the old `RetryBudget` is gone). Windows double from the first delay to the cap, the wait is drawn by full jitter inside the window and clamped to it, the clock is the clock interface. 3xx (never followed), 408, 429, 5xx, a timeout and a network error are retried; 401 and 404 mark the tenant's endpoint unhealthy (a `Health` port) and nothing is posted to it until cleared; another 4xx stops; an egress refusal stops; a per-tenant concurrency cap limits posts at once; a failed callback changes no outcome (the deliverer has no port that writes one).
- SR2's conditions: `Recorder.Event` returns the Record event and `Deliver` refuses with `ErrRecordMismatch` unless its kind, tenant, proposal and correlation are the fact's (a held event's id with a "released" fact does not send). The signer is handed `SigLabel` = `noema/outcome-updated/v2` (R37) and must refuse another label. The poster (`poster.go`, `EgressPoster`) reads the address by tenant id only, asks the egress guard before every post, never follows a redirect and reads at most the response cap.
- Tests (red commit `83b15a819` did not compile; green after): the Record match on four fields, the label, the ten-attempt schedule windows (5 s doubling to 15 min), clamp, retryable statuses including 3xx, budget, 401/404 unhealthy with no second post, refusal, egress refusal, tenant cap, expired-once, v2 shape, no defaults; poster: tenant-scoped address, guard before post, redirect returned, reply cap, required ports. Hand mutants caught: kind check off, proposal/correlation off, wrong label, unhealthy check off, clamp off, 408 as refusal, concurrency cap off, egress refusal retried (caught by a hang).
- Risks: none on Trust, Execution or the Record; the package writes nothing.
- Conflicts raised: none.

## Named gaps (not guessed)
- The timestamp: the body signs `occurred_at` and `event_id`, both fixed per event, so a retry carries the same bytes. A per-attempt send time would change the bytes; it is not in outcome-updated.v2 and is not added.
- The production `Signer` over Outcome's key `outcome.ed25519.N` and label `noema/outcome-updated/v2`: needs a signing tag and a verifier kind in `platform/sigverify` and `execution/signing`, both P0 paths; own PR next.
- The stores behind `Sent` and `Health` (a table and a migration), the `Endpoints` reader, and the Record-to-Fact reader: own PR next.
- The config values are read from the deployment's configuration; the Founder's values (10 attempts, 5 s, cap 15 min, timeout 10 s, response cap, per-tenant concurrency) are put there, not here. The response-size cap and the tenant concurrency have no figure from the Founder; needs Founder: two numbers.

## Pre-work for the next agent
- Exact next step: the Signer adapter, the sent and health store migration (EL reads), the wiring in `cmd/core`.
- Do not touch: `outcome-updated.v2` (new fields need a contract change).
