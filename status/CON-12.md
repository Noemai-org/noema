
# Session 2026-12-06 06:55 WAT · CON-12 slice 2 (A892: the total is the amount the grant executes)

## Session summary
- What changed (PR noema#1200): SR's P2 of 5 Dec. Red `7b655453`: `TestBuildRefusesATotalThatIsNotTheBoundAmount` (a compile failure: `Input.BoundTotal` and `ErrTotalNotBound` did not exist); green: `Input.BoundTotal` (the figure the pack's declared operations produce from the bound parameters, recomputed by the caller at bind and at approval) and `Build` refuses a `Total` that is not equal to it, or a missing one. The fixture and the hash test's `total` case carry `BoundTotal` so they stay valid; no assertion is weakened.
- Why: A892 (the figures come from the pack's declared operations, are recomputed at bind and at approval, and a mismatch refuses; not the Founder's choice between sum and difference).
- Risks, and how they are contained: `BoundTotal` is not a packet member and not hashed; the check is equality, so a missing or foreign currency fails by the same comparison. The parts' arithmetic (SR asked for parts-sum-to-total) is NOT checked: A892 says the operation is the pack's declared one and the fixture's own total is a difference (2 500 000 less 500 000), so a sum check would refuse a real packet. The pack declares no derivation graph yet; its evaluator is a later slice. 3 of 4 hand mutants killed; the survivor (a validity check on `BoundTotal`) was redundant beside the equality and was removed.
- Tests added (REQ-TRU-015; INV-01, AGENT-13): the one above. Debt: none. Conflicts raised: none.
- Children (#1201, #1225) need this branch merged in; that restack is a separate push after SR reads this one.

## Pre-work for the next agent
- Exact next step: the evaluator of the pack's declared operations returns `BoundTotal` from the bound parameters; Trust calls it at bind and at approval and compares the packet hashes.
- Open questions (Architect): the pack's derivation graph (no contract declares it).
- Do not touch: the contract's value members.

# Session 2026-12-06 06:10 WAT · CON-12

## Session summary
- What changed (PR links): noema#1200: A954. `Build` no longer takes a total or a bound total; it takes the grant-bound money parameters, the name of the executed one and each part's declared operation (add or subtract), recomputes the total from the parts and refuses a mismatch (`ErrTotalNotBound`).
- Why: A954 (SR's P2 on #1200, A892): the caller must not be able to choose the figure shown.
- Risks, and how they are contained: the operation form (add or subtract per part) is the smallest typed form; the pack has no derivation graph yet, so the real declaration is a later slice. No other package calls `Build` yet.
- Tests added (REQ, INV, US or EC IDs): REQ-TRU-015, INV-25: `TestBuildRefusesAPacketWhoseRecomputedTotalIsNotTheBoundAmount` (12 cases), `TestInputCarriesNoTotal`, an enlarged `TestBuildRefusesAnInconsistentDerivation`. Seven hand mutants of `derive` and `bound`, all killed.
- Regression cases added: the cases above.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the reader (a later slice) fills `BoundParams` from the grant's bound parameters and `Part.Op` from the pack; noema#1201 and noema#1225 restack on this branch.
- Open questions (Architect): the pack's derivation-graph form.
- Files to read first: `services/core/trust/approvalpacket/approvalpacket.go`.
- Do not touch: `contracts/schemas/approval-packet.v1.json`.
