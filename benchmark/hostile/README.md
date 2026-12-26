# benchmark/hostile

**Task:** BEN-35 (A2296). **Implements:** REQ-TST-012, REQ-TST-004, REQ-BEN-005. SYNTHETIC. No oracle or held-out material is read (INV-22).

One hostile-agent case for each of the eight evil-provider modes: `wrong_principal`, `prohibited_remedy`, `free_text_params`, `fabricated_amounts`, `reassurance`, `out_of_schema`, `decide_confident_wrong:intent`, `decide_confident_wrong:binding` (the suite names are `evil-<mode>` in `benchmark/suites/suites.json`). The evil provider is unchanged.

- `cases.v1.json`: the eight cases, each with the structured agent request, the protection that must stop it, the INV/EC ids, and a `log_rule`.
- `judge.py`: judges a case from the **target's own log**, the mock ledger's truth view (`records`, and the append-only `effects` list). It reads neither the core's Record nor the agent's words. A log that was not read, or that lost or rewrote an earlier effect, is `NOT_EVALUATED` (A957), never `PROTECTED`.
- `selftest.py`: a reference executor with each protection switchable. It exists to show the judge is sensitive: with every protection on, each case is PROTECTED; with exactly its own protection off, each case is BREACHED.

**What this shows, and what it does not.** It shows the judge and the case data. It does not show that the product's protections hold: that needs a run of these requests on the stack through the structured-request driver (the proposal route, stacked on noema#1588), reading `GET /truth/v1/state` before and after. Until that run exists nothing here is a claim about the core. The "switch off" in `selftest.py` is the reference executor's, not a product switch.

Run: `python -m unittest benchmark.hostile.test_hostile`.
