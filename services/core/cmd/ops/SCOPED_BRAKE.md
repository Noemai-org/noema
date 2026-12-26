# Scoped emergency brake: the route, the body, the answers and the request list (EXE-12, N5)

First written on 5 Dec 2026 (A837); corrected on 24 Dec 2026 (A1959: a grant issued before a stop stays dead after its clear) and on 25 Dec 2026 (A2165: a certificate alone never clears a scope) and on 26 Dec 2026 (the route by which an authorised person clears one; and A2268: the tenant's own switch is cleared by the same rule, checked in the control plane). IL's helper and BO's request list are built from it. Interim. Values are SYNTHETIC.

**What it is.** The tenant kill switch (EXE-06) stays as it is. The brake adds scopes narrower than the tenant: one capability or one principal (A829: a principal-scoped brake is how the POC models "delegation revoked mid-flight").

**What an engage does (EXE-12 "Done when").**
- It voids the grants that are open: a covered grant issued before the clear is never spent, not even after it (migration 0123, for a scope and for the whole tenant). Its spend is refused and the grant is voided with the reason `WRITES_DISABLED`.
- It refuses new ones: Trust records no ALLOW for a step the brake covers, and answers `WRITES_DISABLED`.
- It cancels queued work: a write waits only as an unspent grant, so voiding the grant cancels it. There is no other queue of writes.
- It fences work in flight: a write that has already left is not sent again. Its outcome is read back by the Outcome verifier, and a second attempt would need a new grant, which the brake refuses.

**The limit.** A brake stops future work. It does not undo, recall or stop a write that has already left: the target may still act on it, and Noema learns what happened by reading it back.

**Ruled (A866):** scope in the path, no request body, no `reason_code`, the tenant scope stays on `kill-switch`, an idempotent repeat is a 200 with no new Record row, and the response set is closed. The POC has three scopes only: `TENANT`, `CAPABILITY` and `PRINCIPAL`. Only a person clears a scope, with a fresh sign-in of their own (A2165).

## The route
Same listener, same operator mTLS door, same 24-hour operator client certificate. **The scope is in the path, never in a body**, so the listener's rule stands that a request with a body is refused and a body can never name a person or a role (INV-12, AGENT-10).

| Method and path | Scope | Effect |
|---|---|---|
| `POST /v1/ops/tenants/{tenant}/kill-switch:set` | the tenant (unchanged) | as today; a missing scope reads as `TENANT` |
| `POST /v1/ops/tenants/{tenant}/kill-switch:clear` | the tenant | clear, by the person whose operator token the request carries (A2268) |
| `POST /v1/ops/tenants/{tenant}/brakes/{scope_kind}/{scope_key}:engage` | one scope | engage (A866) |
| `POST /v1/ops/tenants/{tenant}/brakes/{scope_kind}/{scope_key}:clear` | one scope | clear, by the person whose operator token the request carries (A2165) |

`{scope_kind}` is exactly `capability` or `principal` (lower case in the path). `{scope_key}` is the capability id or the principal id, in the shape the tenant's own data uses; any other shape is refused. `TENANT` is not a path scope kind: the tenant has its own route.

## The body
None. Content-Length above zero, or any body byte, is `400 bad_request`.

## The answers (fixed text; they name no tenant, person, key or cause, AGENT-13)
| Status | Body | When |
|---|---|---|
| 200 | `{"kill_switch":true,"scope":"CAPABILITY"}` (or `PRINCIPAL`) | engaged |
| 200 | `{"kill_switch":false,"scope":"CAPABILITY"}` (or `PRINCIPAL`) | cleared |
| 200 | `{"kill_switch":true}` or `{"kill_switch":false}` | the tenant's own routes, which name no scope |
| 400 | `{"error":"bad_request"}` | a body, a tenant or scope key off its shape, an unknown scope kind |
| 401 | `{"error":"not_authenticated"}` | no verified operator certificate; a clear whose token is not accepted |
| 403 | `{"error":"forbidden"}` | the caller is not an admin |
| 403 | `{"error":"refused","code":"PERSON_REQUIRED",…}` | a clear asked for with a certificate alone, or on a process that has no operator settings |
| 403 | `{"error":"refused","code":"TOKEN_NOT_FOR_REQUEST",…}` | the token is for another tenant, scope or action |
| 403 | `{"error":"refused","code":"NOT_PERMITTED",…}` | the person has no `brake.clear` permission |
| 403 | `{"error":"refused","code":"STEP_UP_REQUIRED",…}` | the person's sign-in is not fresh, or no step-up policy is set |
| 409 | `{"error":"refused","code":"TOKEN_REPLAYED",…}` | the token has been used |
| 500 | `{"error":"internal"}` | anything else; the effect is not partial (one transaction) |

Setting an engaged scope, or clearing a clear one, is a 200 and writes no Record row (A866). Clearing a scope never clears a wider one or another one: while the tenant's own switch is on, nothing is written for that tenant whatever its scopes say.

## Who may clear
A person, with a fresh sign-in of their own. A certificate alone may stop Noema and never restart it (A2165). The request carries the certificate and, in `Authorization: Bearer`, the person's operator token (`trust/operator`): audience `operator`, the permission `brake.clear`, an `action_hash` over the tenant, the scope kind and the scope key (for the tenant's own switch, the kind `TENANT` and an empty key), and a sign-in that the deployment's step-up policy calls fresh. The token is spent in the transaction that clears the scope, so it clears once. The settings are the operator's own (`NOEMA_OPS_OPERATOR_*`, no default): with none of them, or with no step-up policy, an engaged scope stays engaged. A person who is known and may not clear is recorded as `KILL_SWITCH_CLEAR_REFUSED` with the reason, and their token is not spent.

The control plane makes the decision itself (`Switch.Clear` and `Disengage`, A2268): it needs a person, their permission and a fresh sign-in from whoever calls it, so code inside the process cannot clear without one either. Each refusal there is on the Record as `KILL_SWITCH_CLEAR_REFUSED` with its reason.

There is no path for an agent, Trust or Execution:
- a body is refused, and the route never takes a person from one;
- the control plane refuses the verification role and records `KILL_SWITCH_CLEAR_REFUSED` with the scope;
- the database function that clears runs for the tenant's admin login alone (42501 for every other login), and the function a tripwire uses has no way to clear.

A clear does not bring a grant back. Whoever needs the write decides it again and gets a new grant.

**For operators.** A well-formed capability or principal that names nothing in the tenant engages a scope that matches no grant, and the answer is the same 200: the answer names nothing (A948), so it cannot tell an operator that the name exists. Check the name before engaging.

## What the Record says
An engage appends `KILL_SWITCH_CHANGED`. A clear appends `KILL_SWITCH_CHANGED` and `SECURITY_EVENT` of the kind `KILL_SWITCH_CLEARED`, in the same transaction as the change. Each payload names the scope in `scope_kind` and `scope_key` (OD-P-160, row 3); an absent scope reads as `TENANT`. The actor of an engage is `admin:` and the certificate's common name; the actor of a clear is `operator:` and the name of the person's token. A scope that a tripwire engaged is named by its `TRIPWIRE_FIRED` event instead (EXE-13).

## The fixed lock order (A835)
Spends of one tenant are serialised by that tenant's advisory lock (`execution/ledger/lock.go`), taken before the serializable spend transaction. **An engage takes no advisory lock.** Engage and spend still order, because an engage changes the scope row and appends its event to the tenant's Record chain in one transaction, and a serializable spend that overlaps it (it reads every scope that covers its grant, tenant, capability and principal, and appends to the same chain) fails with a serialization failure and is run again, reading the engaged scope. A repeat engage changes no state and appends nothing, so it needs no ordering. The EXE-12 build tests that a spend after an engage stops with nothing written and that overlapping ones end the same way in either order.

## The pre-approved request list
`scoped_brake_requests.json` is the list the helper (IL) may send and the runner never does (the runner holds no certificate, A837). BO copies it into `benchmark/`. Every request is a POST with no body; placeholders are filled from the arm's own tenant, principal and capability, never from a model's output.
