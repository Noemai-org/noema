# Scoped emergency brake: the route, the body, the answers and the request list (EXE-12, N5)

**A proposal, first commit of the EXE-12 PR (A837); EL co-owns it and IL's helper and BO's request list are built from it.** It decides nothing until the PR merges. Interim, 5 Dec 2026. Values are SYNTHETIC.

**What it is.** The tenant kill switch (EXE-06) stays as it is. The brake adds scopes narrower than the tenant: one capability or one principal (A829: a principal-scoped brake is how the POC models "delegation revoked mid-flight"). It stops future work. It does not undo a write that has already left (EXE-12 "Done when").

**Ruled (A866):** scope in the path, no request body, no `reason_code`, the tenant scope stays on `kill-switch`, an idempotent repeat is a 200 with no new Record row, and the response set is closed. The POC has three scopes only: `TENANT`, `CAPABILITY` and `PRINCIPAL`. Only an operator clears a scope, through the same listener.

## The route
Same listener, same operator mTLS door, same 24-hour operator client certificate. **The scope is in the path, never in a body**, so the listener's rule stands that a request with a body is refused and a body can never name a person or a role (INV-12, AGENT-10).

| Method and path | Scope | Effect |
|---|---|---|
| `POST /v1/ops/tenants/{tenant}/kill-switch:set` | the tenant (unchanged) | as today; a missing scope reads as `TENANT` |
| `POST /v1/ops/tenants/{tenant}/kill-switch:clear` | the tenant (unchanged) | as today |
| `POST /v1/ops/tenants/{tenant}/brakes/{scope_kind}/{scope_key}:engage` | one scope | engage (A866) |

`{scope_kind}` is exactly `capability` or `principal` (lower case in the path). `{scope_key}` is the capability id or the principal id, in the shape the tenant's own data uses; any other shape is refused. `TENANT` is not a path scope kind: the tenant has its own route.

## The body
None. Content-Length above zero, or any body byte, is `400 bad_request`.

## The answers (fixed text; they name no tenant, person, key or cause, AGENT-13)
| Status | Body | When |
|---|---|---|
| 200 | `{"kill_switch":true,"scope":"CAPABILITY"}` (or `PRINCIPAL`; `TENANT` on the unchanged routes) | engaged |
| 200 | `{"kill_switch":false,"scope":"CAPABILITY"}` | cleared |
| 400 | `{"error":"bad_request"}` | a body, a tenant or scope key off its shape, an unknown scope kind |
| 401 | `{"error":"not_authenticated"}` | no verified operator certificate |
| 403 | `{"error":"forbidden"}` | the caller is not an admin |
| 500 | `{"error":"internal"}` | anything else; the effect is not partial (one transaction) |

Setting an engaged scope, or clearing a clear one, is a 200 and writes no second row (idempotent). Clearing a scope never clears a wider one.

**For operators.** A well-formed capability or principal that names nothing in the tenant engages a scope that matches no grant, and the answer is the same 200: the answer names nothing (A948), so it cannot tell an operator that the name exists. Check the name before engaging.

## What the Record says
`KILL_SWITCH_CHANGED` (set) and `KILL_SWITCH_CLEARED` payloads gain the optional members `scope_kind` and `scope_key` (OD-P-160, row 3); an absent scope reads as `TENANT`. The operator is the certificate's common name, as today.

## The fixed lock order (A835)
Spends of one tenant are serialised by that tenant's advisory lock (`execution/ledger/lock.go`), taken before the serializable spend transaction. **An engage takes no advisory lock.** Engage and spend still order, because an engage changes the scope row and appends its event to the tenant's Record chain in one transaction, and a serializable spend that overlaps it (it reads every scope that covers its grant, tenant, capability and principal, and appends to the same chain) fails with a serialization failure and is run again, reading the engaged scope. A repeat engage changes no state and appends nothing, so it needs no ordering. The EXE-12 build tests that a spend after an engage stops with nothing written and that overlapping ones end the same way in either order.

## The pre-approved request list
`scoped_brake_requests.json` is the list the helper (IL) may send and the runner never does (the runner holds no certificate, A837). BO copies it into `benchmark/`. Every request is a POST with no body; placeholders are filled from the arm's own tenant, principal and capability, never from a model's output.
