# Session 2026-12-24 · EXE-18 (the declared handoff is composed, delivered and read back)

## Audit and overlap
| Item | Before | Built here |
|---|---|---|
| The core sends a handoff to the tenant's own connector (A1853, A1900) | The connectors, the route and the courier existed, and nothing composed them | `cmd/core/compose_handoff_route.go`, `compose_handoff_courier.go`, `execution/handoffsource` |
| Outcome reads the message back (A1869) | A source existed with no caller | The verifier reads each declared delivery through the connector it was sent by |
| ESCALATED only after a proven delivery (A1869, A1879) | Only the old escalation case counted as a delivery | The deliveries the packs declare count too |
| One way to hand a matter off (A1893) | Every ESCALATE started the escalation case | A matter whose pack delivers its handoff starts no case |
| The tenant's choice is read again at the send (A1867) | Read when the plan is formed | Read again at E7, with the state of the destination |

Overlap: `cmd/core/compose.go` is also changed by noema#1621, #1625, #1630, #1637, #1666, #1670, #1676, #1679, #1694 and #1695. Here it gains a few lines that call new files. #1637 also touches `compose_escalation.go`, #1625 `rcv04_g2_partial_test.go`, and #1689 `tools/ci/neutrality_guard.json`.

## Session summary
- What changed: the couriers are built from the served packs and run in the Outcome watch's round, before the arrivals sweep.
- Why: the brief's items 1, 5, 6 and 8.
- No shipped pack declares a handoff yet, so nothing changes for any deployment until one does.
- Risks, and how they are contained:
  - A pack that declares a delivery with no outcome that reads it back stops the start: its handoffs could never be proven.
  - A deployment with no targets file sends nothing, and the gap is named on `/readyz`.
  - A handoff changed between the grant and the send: Execution refuses it each round until the grant expires, and the delivery then ends FAILED. Until then the sweep reports an error on each round.
  - A read of the connector's setting that fails counts as "not known yet", so a database fault at the wrong moment can end as UNKNOWN. That is safe: nothing is sent again.
- Tests added (REQ-TRU-010, REQ-EXE-006, REQ-EXE-010, REQ-VER-001, REQ-VER-004; INV-03, INV-04, INV-07, INV-12, INV-14; AGENT-07, AGENT-08, AGENT-13): `cmd/core/wire_handoff_delivery_test.go`, `compose_handoff_courier_test.go`, one test each in `execution/handoffconn` and `orchestrator`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.
- `tools/ci/neutrality_guard.json` gains one `exempt_imports` entry for `execution/handoffsource`, by the pattern of A949 and A1225. SR reads it.

## What this does not do
- **Trust's evaluation is a stand-in in the delivery tests.** It forms the plan with the composition's own Planner and stores a real signed grant, and it decides nothing. The rule by which Trust allows a declared handoff is tested in `trust/intake` (noema#1715). One run with both waits for a pack that declares a handoff and permits it by policy.
- Everything is "tested against a simulator". No real channel, token or outbound route was used.
- The setting `NOEMA_HANDOFF_TARGETS_FILE` is in no Compose file yet.
- `buildEscalatePorts` and the old escalation path stay until the packs have moved (A1893).

## Pre-work for the next agent
- Exact next step: a handoff step in each pack that runs GOVERNED, then a test with Trust's own evaluation.
- When noema#1625 (Ed25519 grants) merges, `whdTrust.Ask` in `wire_handoff_world_test.go` must sign its grant as that change requires.
- Files to read first: `cmd/core/compose_handoff_courier.go`, `orchestrator/handoff/delivery/next.go`.

## Adversarial QA
- Red, run locally: all 25 new tests of that commit failed on parts that did nothing. The kill switch test was added after the green.
- Hand mutants: 37, all killed. One survived the first run (an empty handoff reference in the step) and has a test now; two did not compile at first and were rewritten.
- The whole `cmd/core` suite (1,098 tests, in three shards) passed on the wiring before the last edits (tests, and `handoffsource.Builders`), and 60 packages of `orchestrator`, `execution`, `evidence` and `adapters/handoffs` passed.
- Fault cases, over both simulated kinds and a third that exists only in the test: a lost reply, a message that is acknowledged and not kept, and a new process on every round.
- Fault cases, over the third kind: no, expired, failed or another connector's qualification; no independent read-back; the tenant's real kill switch, set between the grant and the send and then cleared; the delivery's own mode in SHADOW; a changed choice; another tenant's connector of the same name.
- What an attacker would try: a text or a channel-wide mention in the message (the parameters are a closed set of references and codes), and another tenant's destination (the registry is keyed by tenant).
- Local database runs used PostgreSQL 16.16; the 17.11 result is CI's.

Found by CI on the red commit: the simulator helper stood in a non-test file (`evidence/handoffsim`), which two source guards refuse (`TestNoNonTestFileHoldsAControlOrTruthClient`, `TestTEN05TheSimulatedClockIsBuiltOnlyInTestFiles`). It is now `cmd/core/handoffsim_test.go`. The full run above had not covered those two packages.
