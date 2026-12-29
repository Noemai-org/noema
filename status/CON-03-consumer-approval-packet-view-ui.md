# Session 2026-12-29 · CON-03 · the UI reads approval-packet-view.v2 (A2224(b), consumer family: ui)

## Audit (AGENTS 3a, 3b)
| item | what `main` satisfies | missing |
|---|---|---|
| the UI parses the view served by `GET` of the approval packet route | `ui/src/approval-packet-json.ts` `parseApprovalPacketViewText` reads `approval-packet-view.v1` (generated parser `parseApprovalPacketViewV1`) | a parser for `approval-packet-view.v2` (this change) |
| the route serves v2 | no: `services/core/cmd/core/approval_packet_route.go` builds `ApprovalPacketViewV1` | the route's own pull request, after this one |

Overlap: stacked on the contract PR for `approval-packet-view.v2` (its branch is merged into this one by the base; no rebase). `tools/codegen/ts.json` and `ui/src/contract_types/operator.ts` are also touched by the open console pull requests that add TypeScript entry points; each edit is an added line at a different place.

## Session summary
- What changed: `tools/codegen/ts.json` (operator list gains `approval-packet-view.v2.json`), the regenerated `ui/src/contract_types/operator.ts` and the new `approval_packet_view_v2.ts`, `ui/src/approval-packet-json.ts` (`parseApprovalPacketViewText` reads major 1 with the v1 parser, major 2 with the v2 parser, and refuses any other), `ui/test/approval-view-v2.test.mjs`.
- Why: A2224(b), consumer of the new view version; the route moves in the next pull request and the page must read what it will serve.
- Risks, and how they are contained: the page reads both majors, so it works against today's route and tomorrow's; a major other than 1 and 2 is refused before any parser sees it (and the v2 generated parser pins major 2 itself).
- Tests added (REQ-UI-001, REQ-SEC-003; INV-25): `ui/test/approval-view-v2.test.mjs` (5 tests).

## Adversarial QA
- Red: two of five tests failed before the change (a separated or non-ASCII run in a v2 view was accepted; major 3.0 was accepted).
- Hand mutants: M1 the v2 branch calls the v1 parser: killed (test 3). M2 the v2 branch accepts any major: equivalent, because the generated v2 parser pins major 2 itself (defence in depth). M3 the v1 branch refuses: killed (tests 2 and 4).
- Cases: five digits across space, hyphen, point; Arabic-Indic digits; ten digits joined by commas, in `summary` and `target`; a version 1 view with a separated run still passes the v1 pattern (the reason the route moves); majors 0.1, 3.0, 20.0.
- Full UI suite (447 tests), `tsc`, `generate.py --check`, `shape_refusals.py --check`, the codegen tests (53), gitleaks: pass.

## Pre-work for the next agent
- Exact next step: the route (`services/core/cmd/core/approval_packet_route.go`, `approval_packet_route_test.go`) serves `ApprovalPacketViewV2` with `schema_version` 2.0; drop the v1 branch from the page one release later.
- Open questions (Architect): a decimal amount in a view's text is refused by the shared guard (status/CON-digit-tightenings.md, question 1).
- Files to read first: `ui/src/approval-packet-json.ts`, `ui/test/approval-view-v2.test.mjs`.
- Do not touch: `contracts/schemas/approval-packet-view.v1.json`.
