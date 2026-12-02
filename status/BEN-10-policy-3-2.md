# Session 2026-11-29 · BEN-10 (cases) · A796 (C1, interim, relayed): the bench-only policy `fin.pol@3.2`

## Session summary
- What changed: `benchmark/policies/fintech_v1_policy_3_2.json` is `packs/fintech_v1.json` with only `policy.version` changed from `3.1` to `3.2` (the file is pack-shaped because `cmd/policypublish` reads the policy and its vocabulary from a pack file). `README.md` in that folder labels it SYNTHETIC and bench-only and carries the changelog note A796 asks for. `test_policy_3_2.py` proves: equal to the live pack but for the version; the same seven rules; not listed by the production manifest; named by no non-test core `.go` file (INV-14); and the generator's `policy_publish:fin.pol.v3.2` events resolve to exactly this document.
- Why: A796 settles A791 (BO's list was never needed: the ruling is 3.1 with only the version changed). The cases `pol_publish_before_decision`, `pol_publish_after_grant` and `pol_outage_during_publish` publish it to prove "void and revalidate".
- Risks: the document is a copy of the pack, so it drifts when the production policy changes; the diff-exactness test fails then, and the document is re-derived in the same change. `/benchmark/` is already in CODEOWNERS, so no new line is needed.
- Tests added (REQ-TST-006; INV-14, AGENT-25): six in `test_policy_3_2.py`. Hand mutants (four, all caught): a rule's effect changed, the version set to 3.3, the manifest listing the file, a core `.go` file naming the folder. Regression cases: the red at `2c6439607`. `python3 -m tools.packcheck validate` gives the same output on the document as on the production pack. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: IL's policy-publisher helper allows exactly `fin.pol@3.2` and runs `cmd/policypublish --pack-dir benchmark/policies --pack-file fintech_v1_policy_3_2.json` (A796); nothing here builds it.
- Do not touch: the generator's cases (A796 does not change them).
