# Session 2026-12-24 · EXE-18 (the `acct` pack declares its handoff)

## Audit: which packs run GOVERNED
| Pack | Runs GOVERNED | Handoff step |
|---|---|---|
| `acct_v1.json` | It has one governed write and is bound to the three GW1 tenants | Declared here |
| `benchmark/gwsyn_v1.json` | No. It is in no tenant's pack set, and `packs/tests/test_gwsyn_pack.py` refuses any path from it to a system | Not needed; unchanged |
| `fintech_v1.json` | Yes, in the benchmark modes | **Held.** Declaring one moves its escalations from a case to the tenant's channel, and the G1 and GW1 suites expect the case. It waits for the scoring of BEN-42 and a channel setting for each benchmark tenant |
| the conformance packs | No | Not needed |

Overlap: none of the open pull requests I read changes `packs/acct_v1.json`. `deploy/compose/bench-gw1.yml` is IL's to review.

## Does this change a recorded model request?
No. Measured, and nothing was re-recorded:
- the canonical inputs of the three acct cases, written again with the new pack by `TestWriteG1Fixture`, are byte for byte the committed file;
- the model service's compile route serves the ten GW1 cases from the committed recordings with the new pack (`tests/test_gw1_stack_compile_route_serves_ten_cases.py`, and 93 tests of that service in all).

## Compatibility
| Reader | Effect |
|---|---|
| The core before noema#1705 | Refuses a 3.1 pack at the start. So this merges after the stack it stands on |
| A tenant that has published policy `acct.pol` 1.0 | Must publish 1.1, or Trust refuses every decision of the pack. The GW1 stack publishes from the pack file at each start |
| A deployment with no `NOEMA_HANDOFF_TARGETS_FILE` | `/readyz` names the missing setting. The GW1 stack now has a file with no destination in it |
| A tenant with no channel setting | The handoff stays in the console, ESCALATING, with an operations alert |
| Stored history | Not touched |

## Session summary
- What changed: `packs/acct_v1.json` (3.1: one DELIVER_HANDOFF capability, its outcome, its source, its policy rule), its input schema, its label, the manifest pins; one rule of packcheck; the GW1 Compose overlay.
- Why: the brief's item 9 and A1855. An acct matter that Noema could not act on started nothing at all: the pack has no clock, so no case queue could be named.
- Risks, and how they are contained: the delivery's limits and settle window are the pack's own synthetic placeholders, copied and not chosen. They have an [OPEN] entry.
- Tests added (REQ-TRU-010, REQ-TRU-017, REQ-EXP-002, REQ-VER-001; INV-04, INV-05, INV-14): `packs/tests/test_exe18_acct_handoff.py`, one class in `tools/packcheck/test_exe18_handoff.py`.
- Two older tests are edited, and neither is weaker: the pack has exactly these two capabilities; the evidence mapping reads every entity except the handoff, which Outcome alone reads.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the mode rule that refuses GOVERNED without a declared handoff and a chosen destination (REQ-TRU-017).
- Open questions (owner): the hold on `fintech_v1.json` (Architect, B).
- Files to read first: `services/core/platform/packdoc/handoff.go`.
- Do not touch: the recordings.
