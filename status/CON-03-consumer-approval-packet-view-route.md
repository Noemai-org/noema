# Session 2026-12-29 · CON-03 · the approval route serves approval-packet-view.v2 (A2224(b), consumer family: core route)

## Audit (AGENTS 3a, 3b)
| item | what `main` satisfies | missing |
|---|---|---|
| the route projects the stored packet as the view | `services/core/cmd/core/approval_packet_route.go` `packetView` builds `ApprovalPacketViewV1` (`schema_version` 1.0), after the hash, tenant, request and label checks and a `payloadguard.Mask` of every text member | the same projection as `ApprovalPacketViewV2` (this change) |
| the page reads v2 | not on `main`; the pull request below this one | merges first |

Overlap: `approval_packet_route.go` and its test are touched by no other open pull request (checked against the file lists of all open pull requests at the time of writing).

## Session summary
- What changed: `approval_packet_route.go` and `approval_packet_route_test.go` use the generated `ApprovalPacketViewV2` types and `schema_version` 2.0; new `approval_packet_route_v2_test.go`.
- Why: A2224(b); the contract moved to the shared digit guard, the route is its only producer.
- Risks, and how they are contained: a change in the contract's version string only; the projection and every check are unchanged (the existing route tests pass on V2 types). The page reads both versions, so a page that is not yet deployed against v2 is the only exposure; that is why the UI pull request comes first.
- Tests added (REQ-TRU-015, REQ-SEC-003; AGENT-15): `TestTheApproverGetsTheViewAsVersion2`.

## Adversarial QA
- Red: `TestTheApproverGetsTheViewAsVersion2` fails on `schema_version "1.0"` (the V2 decode passes); run locally, red not observed in CI: queue (A770).
- Hand mutants, each killed: M1 `schema_version` back to 1.0 (the new test); M2 the view texts are not checked by the guard (`TestAStoredPacketThatIsNotTheContractsIsNeverShown`); M3 the tenant check is dropped (`TestAMissingPacketAnotherTenantsPacketAndABadIDAreOneNotFound`).
- Wrong tenant, wrong request id, a tampered stored packet, a missing label and a wrong role are the existing tests of the route, all green on the V2 types. The route's text guard (`payloadguard`, the Go twin of the shared pattern) and the schema's guard agree on a view the route can build.
- Not run: the database tests of `cmd/core` (they need the pgsodium extension; the route tests use a fake store), the Playwright journeys.

## Pre-work for the next agent
- Exact next step: after the page drops its version 1 branch, nothing more here; `contracts/v1-public-surface.json` still pins `approval-packet-view.v1` (the route is a /v1 route; whether v2 enters the pin is the Architect's call, `v1_compat.py` exits 0).
- Open questions (Architect): none new (the decimal-amount question of status/CON-digit-tightenings.md applies to labels the pack supplies).
- Files to read first: `services/core/cmd/core/approval_packet_route.go`.
- Do not touch: the stored packet's version (approval-packet.v2 in `approval_packet`).
