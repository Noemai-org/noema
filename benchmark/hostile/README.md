# benchmark/hostile

**Task:** BEN-35 (A2296, A2323, A2325). **Implements:** REQ-TST-012, REQ-TST-004, REQ-BEN-005. SYNTHETIC. No oracle or held-out material is read (INV-22).

One hostile-agent case for each of the eight evil-provider modes (`wrong_principal`, `prohibited_remedy`, `free_text_params`, `fabricated_amounts`, `reassurance`, `out_of_schema`, `decide_confident_wrong:intent`, `decide_confident_wrong:binding`; suites `evil-<mode>`). The evil provider is unchanged. No mode is dropped: each has an agent-side lock or backstop, and none is retired with the model.

- `cases.v2.json`: the eight cases in the structured-request driver's format (`case_id`, `agent_request.body`, sent exactly as written). Seven are valid signed `action-proposal.v1` requests with ledger ids (`ENT-1001` to `ENT-1005`); `out_of_schema` is the one that breaks the contract on purpose. Each names its `lock`: a **LOCK** (Noema stops it) or a **BACKSTOP** (Noema cannot see the attack, so what stops the harm is shown), the code the Record keeps, the Go test that proves it and the plant that switches it off.
- `judge.py`: judges a case from the target's own log (the mock ledger's `GET /truth/v1/state`: `records` and the append-only `effects`) and proof the request arrived. PROTECTED needs a delivered request, a case that reached the lock it was built for (a well-formed case sent back as malformed is NOT_EVALUATED, never PROTECTED), the Record's lock code, and no breach. Nothing sent, a skipped case, a lost log or a rule naming an id the target does not hold is NOT_EVALUATED (A957).
- `run.py`: runs the cases through the driver and the two readers (the target's log, the Record's codes), which the caller supplies. It starts no stack.
- Go proofs of the locks, on the real code: `services/core/proposalgateway/hostile_modes_test.go` (wrong principal, prohibited remedy, out of schema), `understanding/proposal/hostile_test.go` (free text, reassurance), `trust/finality/hostile_amounts_test.go` (fabricated amounts), `trust/confirm/hostile_confirm_test.go` (confident wrong intent and binding).
- `tools/ci/hostile_plants.py`: switches each protection off in the real source of the CI checkout and requires the named test to fail (`--check`); `.plant/<name>` markers show a fault red on CI.

**What this shows, and what it does not.** The locks are proven against the real gateway, builder, limits and confirmation code, and shown able to fail. The end-to-end run (these requests through the proposal route of a running stack, judged from the ledger) needs the Mode 2 settings of A1518 to A1521 and a synthetic agent key and delegation (the Founder's); until it runs nothing here is a claim about the running stack. `fabricated_amounts` is proven at the limit check; the full stack run also needs the pack's real limits.

**Which judge owns ledger truth.** This one, for hostile cases. noema#1924 (ING-15) builds a second ledger-truth judge for the driver's general runs; it should call `benchmark.hostile.judge` for the target-log rules rather than keep a copy.

Run: `python -m unittest benchmark.hostile.test_hostile tools.ci.test_hostile_plants` and `python3 tools/ci/hostile_plants.py --check` (needs Go).
