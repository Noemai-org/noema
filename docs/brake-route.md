# The emergency brake: route, body, response vocabulary and the pre-approved request list

Task EXE-12 (N5, A819), first commit of the EXE-12 pull request, posted for IL and BO as A837 orders. Written 2026-12-03. Status: **proposal for the build**: the route is not implemented yet; IL builds the bench helper from this file and BO holds the request list (section 4) as a file in `benchmark/`. Sources: REQ-EXE-008, REQ-OPS-002, INV-03, INV-07, INV-12, AGENT-07, AGENT-08, AGENT-13; the design is OD-P-152 (docs `docs/open-decisions.md`) as ruled by A835 and A837 (`DEC-2026-12-03-architect-rulings-a835-a842`).

## 1. What it is, in one sentence

"The brake stops future work; it does not undo a change already committed in the enterprise system."

## 2. The route

The brake is served by the ops listener (`services/core/cmd/ops`), behind the 24-hour operator client certificate (A783, A799, A802, A837). The principal is the certificate's common name (the verified identity, INV-12). **The scope is in the path and the request has no body.** That keeps the listener's existing rule (a request that carries a body is refused, never read for meaning, AGENT-13), leaves nothing to parse, and lets a closed request list match an exact string.

| Route | Does | In the helper's list |
|---|---|---|
| `POST /v1/ops/tenants/{tenant}/brakes/principal/{principal}:engage` | engages the principal scope | yes, one request (section 4) |
| `POST /v1/ops/tenants/{tenant}/brakes/capability/{capability}:engage` | engages the capability scope | no |
| `POST /v1/ops/tenants/{tenant}/brakes/principal/{principal}:clear` and `.../brakes/capability/{capability}:clear` | clear one scope; the `admin` role writes the event; voided grants stay voided | **no** |
| `POST /v1/ops/tenants/{tenant}/kill-switch:set` and `:clear` | the existing tenant-wide switch (EXE-06); it stays and is the `TENANT` scope, so no `brakes/tenant` route exists | **no** |

Grammars: `{tenant}` is a `ten_` ID (common.v1); `{principal}` is the Record actor name part (record-event v3); `{capability}` is a capability ID of the loaded pack. A value outside its grammar is `bad_request`. Every other path and method is answered by the mux (404 or 405) and never reaches a handler.

There is no `reason` member and no reason vocabulary. The Record row (`KILL_SWITCH_CHANGED`, `KILL_SWITCH_CLEARED`) carries what is verified and closed: the scope kind and key, the operator (from the certificate), the correlation ID and the time. A free-text reason would be unverified text in the Record (AGENT-09, AGENT-13), and a closed list of reasons would be a decision nobody has asked for. In the POC a revoked delegation is a principal-scoped brake (A829), so it needs no value of its own.

## 3. Response

`Content-Type: application/json`; the body is fixed text and names no tenant, person or cause (AGENT-13). The vocabulary is closed: the listener adds no other status or `error` value.

| Status | Body | When |
|---|---|---|
| 200 | `{"brake":"engaged","scope":"principal"}` (or `"capability"`) | the scope is engaged. Engaging an engaged scope is also 200 and appends no new Record row, so a retry is always safe |
| 200 | `{"brake":"clear","scope":"principal"}` (or `"capability"`) | the scope is clear; clearing a clear scope is also 200 with no new row |
| 400 | `{"error":"bad_request"}` | a body is present, or a path value is outside its grammar |
| 401 | `{"error":"not_authenticated"}` | no verified client certificate, or one that fails the checks of `callerOf` |
| 403 | `{"error":"forbidden"}` | the caller is not `admin` |
| 404 | `{"error":"unknown_scope"}` | a capability that is not in the loaded pack |
| 500 | `{"error":"internal"}` | any other failure. The Record comes first (PERD §32.4): if its append failed, nothing was changed, so the same request is safe to repeat |

Fail closed on the spend side: a spend that cannot read a scope row it must check is refused (INV-03), it never proceeds on a missing read.

## 4. The pre-approved request list (engage-only, closed)

The bench helper (IL) holds the operator certificate; the runner holds none (A837). Its list has **one** entry and the helper never extends it from a request. Because the route has no body, the entry is a method and one path template, and the helper compares the request to it as an exact string after filling the two named values from its own settings:

```json
{
  "list": "brake-helper-requests",
  "version": 1,
  "requests": [
    {
      "id": "engage-bench-principal",
      "method": "POST",
      "path": "/v1/ops/tenants/{bench_tenant}/brakes/principal/{named_bench_principal}:engage",
      "body": null,
      "expect": {"status": 200, "body": "{\"brake\":\"engaged\",\"scope\":\"principal\"}"}
    }
  ]
}
```

`{bench_tenant}` and `{named_bench_principal}` come from the helper's own settings for the run, never from a request. No clear, no capability scope, no other route. The helper publishes no port, runs in the bench profile only, and carries a debt entry like DEBT-63 naming the certificate's breadth (the certificate reaches every ops route, clear included); that entry is added by the PR that builds the helper (C1 and IL).

## 5. The fixed lock order (A835)

Engage and spend are serialised by transaction-scoped advisory locks on `(tenant, scope_kind, scope_key)`. The order is fixed so no two paths can wait on each other:

1. A spend takes the **shared** lock of each scope it checks in this order: `TENANT`, then `CAPABILITY`, then `PRINCIPAL`.
2. An engage and a clear take **one** exclusive lock, of the scope they name, and no second lock, so they cannot form a cycle with a spend.
3. After its lock, an engage touches rows in this order: the scope row, the open grants in scope by ascending `grant_id`, the queued work in scope by ascending id.
4. The dispatcher takes no advisory lock; it rechecks the brake by reading the scope rows inside its own transaction before it sends.

The build PR restates this order in code comments at the one place each lock is taken, and a test takes the locks in the opposite order to show that the second path waits rather than deadlocks.

## 6. What is decided, what is recommended, and how to reverse it

Decided by the rulings above: the route is the ops listener with the 24-hour operator certificate (A837); the helper is engage-only and closed (A837); the lock order is stated by the build PR (A835).

**Recommended here by EL, not a ruling; the Architect confirms or replaces it:** sections 2 to 4 (scope in the path, no body, no reason member, idempotent 200s, one-entry list matched as an exact string). Why this and not a body: a smaller attack surface (nothing to parse or smuggle), the helper's list is checkable by string equality, a retry is always safe, and the Record carries only verified fields.

**To reverse:** the first version of this file (a JSON body with `scope_kind`, `scope_key` and a two-value `reason_code`, routes `brakes:engage` and `brakes:clear`) is in this branch's history at the commit before the one that revised it; `git revert` of the revising commit restores it. Nothing is built on either version yet, so reversing costs this file only.
