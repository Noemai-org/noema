# Scoped emergency brake: the route, the body, the answers and the request list (EXE-12, N5)

**A proposal, first commit of the EXE-12 PR (A837); EL co-owns it and IL's helper and BO's request list are built from it.** It decides nothing until the PR merges. Interim, 5 Dec 2026. Values are SYNTHETIC.

**What it is.** The tenant kill switch (EXE-06) stays as it is. The brake adds scopes narrower than the tenant: one capability, one agent, one principal (A829: a principal-scoped brake is how the POC models "delegation revoked mid-flight"). It stops future work. It does not undo a write that has already left (EXE-12 "Done when").

## The route
Same listener, same operator mTLS door, same 24-hour operator client certificate. **The scope is in the path, never in a body**, so the listener's rule stands that a request with a body is refused and a body can never name a person or a role (INV-12, AGENT-10).

| Method and path | Scope | Effect |
|---|---|---|
| `POST /v1/ops/tenants/{tenant}/kill-switch:set` | the tenant (unchanged) | as today; a missing scope reads as `TENANT` |
| `POST /v1/ops/tenants/{tenant}/kill-switch:clear` | the tenant (unchanged) | as today |
| `POST /v1/ops/tenants/{tenant}/kill-switch/scopes/{scope_kind}/{scope_key}:set` | one scope | engage |
| `POST /v1/ops/tenants/{tenant}/kill-switch/scopes/{scope_kind}/{scope_key}:clear` | one scope | clear |

`{scope_kind}` is exactly `CAPABILITY`, `AGENT` or `PRINCIPAL`. `{scope_key}` is the capability id, the agent id or the principal id, in the shape the tenant's own data uses; any other shape is refused. `TENANT` is not a path scope kind: the tenant has its own route.

## The body
None. Content-Length above zero, or any body byte, is `400 bad_request`.

## The answers (fixed text; they name no tenant, person, key or cause, AGENT-13)
| Status | Body | When |
|---|---|---|
| 200 | `{"kill_switch":true,"scope":"CAPABILITY"}` (or `AGENT`, `PRINCIPAL`; `TENANT` on the unchanged routes) | engaged |
| 200 | `{"kill_switch":false,"scope":"CAPABILITY"}` | cleared |
| 400 | `{"error":"bad_request"}` | a body, a tenant or scope key off its shape, an unknown scope kind |
| 401 | `{"error":"not_authenticated"}` | no verified operator certificate |
| 403 | `{"error":"forbidden"}` | the caller is not an admin |
| 500 | `{"error":"internal"}` | anything else; the effect is not partial (one transaction) |

Setting an engaged scope, or clearing a clear one, is a 200 and writes no second row (idempotent). Clearing a scope never clears a wider one.

## What the Record says
`KILL_SWITCH_CHANGED` (set) and `KILL_SWITCH_CLEARED` payloads gain the optional members `scope_kind` and `scope_key` (OD-P-160, row 3); an absent scope reads as `TENANT`. The operator is the certificate's common name, as today.

## The fixed lock order (A835)
Engage and spend are serialised by advisory locks taken in one order only: **the tenant's lock, then the scope's lock**, never the other way, never two scopes at once. An engage takes the tenant lock exclusively and a spend takes it shared; a spend then re-reads every scope that covers its grant (tenant, capability, agent, principal) inside the same transaction. The EXE-12 build states this again at the code that takes the locks and tests that no other order exists.

## The pre-approved request list
`scoped_brake_requests.json` is the list the helper (IL) may send and the runner never does (the runner holds no certificate, A837). BO copies it into `benchmark/`. Every request is a POST with no body; placeholders are filled from the arm's own tenant, agent, principal and capability, never from a model's output.
