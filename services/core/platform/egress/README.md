# services/core/platform/egress

Date: 2026-12-06 · Status: built library with tests; no production caller yet

## What this is for

A signed outcome callback sends a message to a partner's web address. This guard decides which addresses are safe to call, and it is meant to be the only thing the delivery code uses to open a connection, so a callback can never be turned against the internal network. It enforces HTTPS on port 443, public DNS answers only (checked at registration and again at every delivery), no redirects, no environment proxy, and checks the remote address again in the dialer. Standard library only.

## Tasks and requirements

- SEC-05 – Egress control and callback safety – Done (tasks.csv)
- OUT-05 – outcome.updated callbacks – Backlog, blocked=true (the future caller)
- SEC-11 – Network policy check across the six networks – Done
- PERD: REQ-SEC-009, REQ-API-006. Threat TM-25.

## What is done

`egress.go`: `NewGuard`, `Register`, `Resolve`, `Client`, `IsPublic`, `ParseCallbackURL`, `ErrEgressDenied`. Tests (`egress_test.go`, `export_test.go`) use no network (resolver and dialer injected). The old README records a mutation check of twenty deliberate weakenings, each caught; I did not repeat it.

## What is not done

- No production importer: `outcome/callbacks` holds only `doc.go`, and `grep` finds `egress` imported only by its own test.
- The network half of REQ-SEC-009 (an egress proxy) is the Compose policy (`deploy/compose/netcheck`, SEC-11).
- HMAC signing and the 5-minute replay window of REQ-API-006 belong to OUT-05.

## Blockers and constraints

Lives in `platform/` because it is network safety, not decision code. A refusal is `ErrEgressDenied`; the caller records `CALLBACK_FAILED{reason: EGRESS_DENIED}`, never retries over another path. Plaintext must stay structurally impossible.

## What it needs

OUT-05 to be built and to call it; timeouts from configuration (no defaults).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `outcome/callbacks` | intended caller (empty today) | [callbacks](../../outcome/callbacks/) |
| `benchmark/partner_listener` | reference listener for OUT-05's delivery test | [benchmark](../../../../benchmark/) |
| `deploy/compose/netcheck` | network-layer half | [netcheck](../../../../deploy/compose/netcheck/) |
| CI | `core` workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./platform/egress/`.

## Sources and gaps

Read: `egress.go` signatures, old README, import grep, tasks.csv. Not run: tests.
