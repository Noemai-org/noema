# CON-13 · adapter findings of the conformance suite (IO slice owner)

State: draft pull request, touches only `services/core/adapters/native` and `services/core/adapters/fineract` (core-frozen-diff, A1053 and A1169: a connector change may not touch the core). The suite itself is the CON-13 pull request.

# Session 2026-12-22 · CON-13

## What the suite found (SYNTHETIC; each has a red test committed before the fix)
| Connector | Finding | Test (red first) | Fix |
|---|---|---|---|
| native (`adapters/native`) | an apply request of contract version 2.0 is applied; an apply or find_effect answer of version 2.0 is passed on | `native/con13_test.go` | refuse `UNSUPPORTED_CONTRACT_VERSION` before anything is sent; read an answer only if it says it is of version 1.x |
| fineract (`adapters/fineract`) | an apply request of version 2.0 is applied | `fineract/con13_test.go` | the same refusal in `check` |
| fineract | a write whose connection is lost after the request was sent is sent again by Go's transport (a request with an `Idempotency-Key` header is replayable): 2 write requests for one apply, against AGENT-08. The key keeps the effect single on a target that deduplicates it, and that is a property of the target | `fineract/con13_test.go` | `req.GetBody = nil` on the request |

No threshold, TTL, budget or default changed (AGENT-16). No new dependency. The Fineract mapping `routes.json` is unchanged (the requests are the same).

## Pre-work for the next agent
- Exact next step: review, then merge with or before the CON-13 pull request; its runs accept these findings as known and pass with or without this fix (a known family may fail, nothing else may).
- Do not touch: the contract schemas.
