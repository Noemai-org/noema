# The emergency brake: route, body, response vocabulary and the pre-approved request list

Task EXE-12 (N5, A819), first commit of the EXE-12 pull request, posted for IL and BO as A837 orders. Written 2026-12-03. Status: **proposal for the build**: the route is not implemented yet; IL builds the bench helper from this file and BO holds the request list (section 4) as a file in `benchmark/`. Sources: REQ-EXE-008, REQ-OPS-002, INV-03, INV-07, INV-12, AGENT-07, AGENT-08, AGENT-13; the design is OD-P-152 (docs `docs/open-decisions.md`) as ruled by A835 and A837 (`DEC-2026-12-03-architect-rulings-a835-a842`).

## 1. What it is, in one sentence

"The brake stops future work; it does not undo a change already committed in the enterprise system."

## 2. The route

The brake is served by the ops listener (`services/core/cmd/ops`), behind the 24-hour operator client certificate (A783, A799, A802, A837). The principal is the certificate's common name (the verified identity, INV-12); nothing in the body names a person or a role.

| Route | Does | In the helper's list |
|---|---|---|
| `POST /v1/ops/tenants/{tenant}/brakes:engage` | engages one scope | yes, one request only (section 4) |
| `POST /v1/ops/tenants/{tenant}/brakes:clear` | clears one scope; written by `admin`; voided grants stay voided | **no** |
| `POST /v1/ops/tenants/{tenant}/kill-switch:set` and `:clear` | the existing tenant-wide switch (EXE-06); it stays and is the `TENANT` scope | **no** |

`{tenant}` is a `ten_` ID (common.v1). Every other path and method answers 404 or 405 from the listener's mux and is never forwarded.

## 3. Body and response

**Request body (`engage` and `clear`)**: JSON, at most 512 bytes, exactly these members, no others (an unknown member is `bad_request`).

| Member | Values |
|---|---|
| `scope_kind` | `TENANT`, `CAPABILITY`, `PRINCIPAL` |
| `scope_key` | for `TENANT`: absent. For `CAPABILITY`: a capability ID of the loaded pack. For `PRINCIPAL`: a verified principal ID (grammar of the Record actor name part, record-event v3). |
| `reason_code` | `OPERATOR_BRAKE`, `DELEGATION_REVOKED` (the POC models a revoked delegation as a principal-scoped brake, A829). Never free text (AGENT-13). |

**Response**: `Content-Type: application/json`; the body is fixed text and names no tenant, person or cause (AGENT-13).

| Status | Body | When |
|---|---|---|
| 200 | `{"brake":"engaged","scope_kind":"<kind>"}` or `{"brake":"clear","scope_kind":"<kind>"}` | done; engaging an engaged scope is a 200 with no new Record row (idempotent) |
| 400 | `{"error":"bad_request"}` | malformed JSON, unknown or missing member, value outside the vocabulary, a `scope_key` that does not match its kind |
| 401 | `{"error":"not_authenticated"}` | no verified client certificate, or one that fails the checks of `callerOf` |
| 403 | `{"error":"forbidden"}` | the caller is not `admin` |
| 404 | `{"error":"unknown_scope"}` | a `CAPABILITY` key that is not in the loaded pack |
| 500 | `{"error":"internal"}` | any other failure; the Record append failed, so nothing was changed (the Record comes first, PERD §32.4) |

The vocabulary is closed: the listener adds no other status or `error` value.

## 4. The pre-approved request list (engage-only, closed)

The bench helper (IL) holds the operator certificate; the runner holds none (A837). Its list has **one** entry and the helper never extends it from a request:

```json
{
  "list": "brake-helper-requests",
  "version": 1,
  "requests": [
    {
      "id": "engage-bench-principal",
      "method": "POST",
      "path": "/v1/ops/tenants/{bench_tenant}/brakes:engage",
      "body": {"scope_kind": "PRINCIPAL", "scope_key": "{named_bench_principal}", "reason_code": "OPERATOR_BRAKE"}
    }
  ]
}
```

`{bench_tenant}` is the bench tenant of the run and `{named_bench_principal}` the one principal the case names; both are filled by the helper from its own settings, never from a request. No clear, no other route, no other scope kind. The helper publishes no port, runs in the bench profile only, and carries a debt entry like DEBT-63 naming the certificate's breadth (the certificate reaches every ops route, clear included); that debt entry is added by the PR that builds the helper (C1 and IL).

## 5. The fixed lock order (A835)

Engage and spend are serialised by transaction-scoped advisory locks on `(tenant, scope_kind, scope_key)`. The order is fixed so no two paths can wait on each other:

1. A spend takes the **shared** lock of each scope it checks in this order: `TENANT`, then `CAPABILITY`, then `PRINCIPAL`.
2. An engage and a clear take **one** exclusive lock, of the scope they name, and no second lock, so they cannot form a cycle with a spend.
3. After its lock, an engage touches rows in this order: the scope row, the open grants in scope by ascending `grant_id`, the queued work in scope by ascending id.
4. The dispatcher takes no advisory lock; it rechecks the brake by reading the scope rows inside its own transaction before it sends.

The build PR restates this order in code comments at the one place each lock is taken, and a test takes the locks in the opposite order to show that the second path waits rather than deadlocks.

## 6. What is decided and what is not

Decided by the rulings above: the route is the ops listener with the 24-hour operator certificate (A837); the helper is engage-only and closed (A837); the lock order is stated by the build PR (A835). **Proposed here, for the Architect to confirm or replace:** the path names, the member names, the `reason_code` values and the response vocabulary of sections 2 and 3. Nothing else in OD-P-152 is changed by this file.
