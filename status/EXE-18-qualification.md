# EXE-18, the handoff qualification (HO)

State: in review, pull request 2 of 3 (connector-qualification-record.v1 minor 1.2 and the tier gate). Rulings A1880, A1889, A1890, A1872, A1900 (DEC-2026-12-24-rulings-a1850-a1876).

## Audit (main at `78a91b241`)

| Item | On `main` | Missing, built here |
|---|---|---|
| The signed record says every safety check passed | no | `safety_checks_passed`, minor 1.2; inside the signature because `ring.Message` signs every member but `sig` |
| Nothing inconsistent is signed | `connector.Check` for tiers | the member in a 1.0 or 1.1 record; `false` with tier A or B |
| A handoff dispatches on the record, not on a tier | no: a step that is not a governed write was not gated at all | `connector.GateHandoff`; `execution/controller/tiergate.go` at E5 and E7 |
| Whether absence can be proven | in the record, not read | `Qualification.ProvesAbsence(now)` |
| A migration | 0050 checks named members only | none needed; proved by `qualstore/handoff_db_test.go` |

## Overlaps (open pull requests, 24 Dec 2026)

- `execution/controller/controller.go` and `ports.go`: noema#1584, #1588, #1622, #1625. This branch changes two conditions and adds one field.
- noema#1624 builds the record. No shared file. What it must add is below.

## What noema#1624 needs

In `services/core/platform/connectorsdk/conformance/tier.go`, `BuildRecord`:

    passed := !in.NotConformant
    ... SchemaVersion: "1.2", SafetyChecksPassed: &passed, ...

in place of `SchemaVersion: "1.0"`. Tried on a scratch merge of the two branches: its conformance tests and its record tests pass. In that suite a safety check that is NOT_APPLICABLE counts as passed and one that was not run does not; whether that is what A1889 means by "passed" is a point for the Architect.

# Session 2026-12-24 10:00 WAT · EXE-18

## Session summary
- What changed (PR links): the pull request of `feat/EXE-18-handoff-qualification`.
- Why: a channel with no deduplication window ranks tier C, which never dispatches; a handoff must still be deliverable, and only on signed evidence.
- Risks, and how they are contained: P0 path. The label `Handoff` on a plan step only asks for the check. The exemption needs the signed, unexpired record of that connector and the command `deliver_handoff`. A step with that command is checked even when it carries no label. A governed write keeps its tier rule whatever it is called.
- Tests added (REQ, INV, US or EC IDs): `connector/handoff_test.go`, `controller/handoff_gate_test.go`, `qualstore/handoff_db_test.go`, `tools/contracts/test_exe18_qualification_safety_checks.py` (REQ-EXE-010, REQ-OPS-006, REQ-SEC-004; INV-03, INV-34; AGENT-08).
- Regression cases added: none; no bug is fixed.
- Debt entries: none.
- Conflicts raised: none.

## QA
- Red: the commit does not compile, for the missing names (`r.SafetyChecksPassed undefined`, `undefined: connector.HandoffCommand`, `p.Handoff undefined`); the contract test fails with `None != 'boolean'`.
- One assertion of my own was corrected in the green: a voided grant that is presented again reaches the spend transaction, which refuses it, so the test checks that nothing is dispatched or spent, not that no spend was asked for.
- Hand mutants: 32, each built, each killed by a named test. They include reading the exemption from the plan step, lifting a governed write's tier, and leaving the member out of the signature.
- Boundaries: no record, an expired one, one that ends this instant, an unreadable one at E5 and at E7, one replaced between E5 and E7, a lapsed attestation, another tenant, connector or command, a tier A record with no statement.
- Every existing test of the gate, the Controller and the record is unchanged and passes, so a step that is neither a governed write nor a handoff behaves as before.
- Try to break: a forged, removed or added statement fails the signature; a newer record with a failed check is not replaced by the older good one.
- Not covered: a live connector; Record events for the send itself (HO's composition).

## Choices made (safer reading, AGENT-20), for HO
- A step labelled a handoff with any command but `deliver_handoff` is refused at bind.
- A record that carries the member under another version is refused whole, tier included.
- A record that says `false` reads as tier C.
- A refusal uses the existing error code CONNECTOR_TIER_INSUFFICIENT on the Record; no code is added.

## Pre-work for the next agent
- Exact next step: the plan source sets `PlanStep.Handoff` from the archetype the core determined, with `ConnectorRef` and `ConnectorCommand` from the descriptor.
- Open questions (owner): does NOT_APPLICABLE count as passed (Architect).
- Files to read first: `execution/connector/handoff.go`, `execution/controller/tiergate.go`.
- Do not touch: the signed form (A1040), migration 0050.

# Session 2026-12-28 · EXE-18 qualification (IO, review findings on #1705 at head `45dd9081b`)

| Finding | Answer |
|---|---|
| EL P2 (25 Dec, `connector/handoff.go:9-18`): `GateHandoff` ignores `q.Tier`; say so in its doc | Done, in the function's doc comment: the tier is left out on purpose (A1889), a failed safety check forces tier C and `false`, and nobody should add the tier check back or drop the safety and independent-verification tests. A comment only; no behaviour changed (`go vet` and `go test ./execution/connector` pass). |
| EL P2 and SR2 condition 2 (non-blocking): `ProvesAbsence` has no non-test caller | Not fixable in this PR: its caller is the read-back of #1713 (`handoffconn/source.go`), which is not in this allowlist. SR2 asks for the same in #1713 (the connector's own word must not become proof of absence). Owner: HO, in #1713. |
| SR2 condition 1: out of Draft, and SR's read at this head counted | Not fixable by IO: marking Ready is the owner's after green CI at the final head (and not done here). |
| SR (24 Dec): the meaning of `safety_checks_passed` is open (#1624 plans `passed := !NotConformant`, which counts a non-applicable check as passed) | Not fixable by IO: the Architect must answer before any record is signed `true`. |
| SR (24 Dec): the ops route signs operator-supplied records and `connector.Check` tests only consistency, so a tenant admin could assert `safety_checks_passed:true` with no evidence | Not fixable by IO: needs a ruling on who may sign a qualification record and on what evidence (Architect). |
| Codex (signature binds connector, tenant, command, scope, expiry; revalidation between bind and E7; cross-tenant and command substitution) | Not fixable by IO as a one-line fix: it is a review of the whole path; the record is signed by the qualification signer already (A1040) and the gate refuses a nil, expired, missing or false record (SR2 read it). The bind-to-E7 revalidation is main's EXE-16 work. |
| **Conflict with `main` (found now, not a finding)** | `main` has moved: EXE-16 (A2312) removed the case-system tier and the `step.qualified()` branch, so `controller.go` and `tiergate.go` conflict with this branch's handoff exemption (`services/core/execution/controller/controller.go` at bind and at E7; `tiergate.go`). That conflict is in meaning (every write now passes the tier gate; the handoff exemption of A1889 has to be put back in that shape), so IO did **not** resolve it and did not merge `main`. **Needs HO or the Architect** to say how `GateHandoff` sits in the new gate; it is a Tier 1 path, so SR reads the resolution again (A1224). |
