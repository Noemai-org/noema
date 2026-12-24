# NEU-11 · the three-pack neutrality suite and the stronger guard

Owner: V (A1886). REQ-TST-011. SoT: INV-14, INV-20, AGENT-04. Rulings A1865, A1884, A1890, A1900 (`DEC-2026-12-24-rulings-a1850-a1876`, docs#432, interim, on the Founder's approval; plan v1.55 row NEU-11, draft). Input: NEU-09.

# Session 2026-12-24 07:30 WAT · NEU-11 · audit (A1477 rule 1) and the A1900 rule, Voice Engineer

## Audit: done_when (plan v1.55 row NEU-11) against `main` `78a91b241`

The Architect's order of 24 Dec 2026 names the three packs: finance; a one-step handoff with no case; a hostile pack that labels a refund as a handoff.

| done_when item | what `main` satisfies (PR, test, file:line) | what is missing |
|---|---|---|
| The guard fails a planted term in a negative test | `tools/ci/test_neutrality_guard.py:171` `test_a_planted_term_fails_in_every_scanned_place` (Go code, comments and strings; Python; a contract; a migration; a test file), with the ratchet (A1051) and the term rule in `tools/ci/neutrality_guard.py` | The "stronger guard" A1865 names: its base, NEU-09's workflow-term ratchet (case, escalat, complaint, queue, owner_queue; C2, Backlog), is not built and has no pull request. A1865 does not say what it adds beyond NEU-09 and A1900 |
| The suite passes on three packs, with no test weakened, skipped or deleted | Finance: `packs/fintech_v1.json` loads and is checked (`packcheck`, the Trust pack loader). Three conformance packs exist (`packs/conformance/`), but they are not the three this row names | (1) "The same universal tests" is not defined anywhere. (2) The one-step handoff pack with no case needs the `DELIVER_HANDOFF` archetype: `pack.v3` `archetype_bindings` holds only CREATE_WORK_ITEM, ROUTE_WORK_ITEM, APPEND_EVIDENCE and LOG_REFERENCE (`contracts/schemas/pack.v3.json:80-87`). (3) The hostile pack's refusal (A1884; A1890: a handoff capability must be CREATES_RECORD, with no `governed_write` and no financial or access consequence) is not built: no loader compares an archetype binding with its capability's descriptor (`git grep archetype_bindings services/core`: generated types only). Both are EXE-18's (HO, after EXE-16; A1860) |
| A planted channel product name in the core, a contract, a migration, a Trust rule or a pack is refused by the guard, seen failing first | Nothing: the guard has no channel-product rule. "Slack" appears nowhere in `services/`, `contracts/`, `packs/` or `deploy/` on `main` (`git grep -i slack`), so the rule can block with an empty baseline | **This session builds it** (below) |

Overlap (AGENTS §3b): none of the 115 open pull requests touches `tools/ci/neutrality_guard.py`, its config, baseline or tests. Cut from `origin/main`.

## Plan
- Files: `tools/ci/neutrality_guard.py`, `tools/ci/neutrality_guard.json`, `tools/ci/test_neutrality_guard.py`, this file. Tier 1 (`tools/ci/`): SR reads.
- Tests first (red, pushed alone): a planted product name is a `channel_product` finding in Go code, a Go comment, a Python file, a contract, a migration, a Trust rule (`services/core/trust/`), a pack's data and a pack's schema, in camelCase, snake_case and capitals. It is not a finding in a test file, under that product's own connector directory, in another tree the rule does not scan (`deploy/`, `synthetic/`, `adapters/`) or in a word that merely contains the name. Another product's connector directory is a finding. The committed config names Slack.
- The rule (A1900): the products are `channel_products` in the config; the refused places are `channel_product_roots` (`services/core`, which holds the core, its migrations and its Trust rules; `contracts`; `packs`). Allowed: test files and test data, generated files (their contract is scanned), and the product's own connector (`<connector root>/<dir whose name holds the product>/`). The tenant settings, the deployment allowlist and the simulator are outside the refused roots. A finding is counted by the existing ratchet, so with an empty baseline any hit fails a blocking run.
- Faults exercised: none at run time (a CI guard). Record events asserted: none.

## Stops (AGENTS §14): nothing is built for these until they are answered
1. **The three-pack suite** needs `DELIVER_HANDOFF` and A1884's load refusal, both EXE-18's (HO). Smallest safe default: the suite is built stacked on EXE-18's pull request when it exists (A769), and runs the pack loader's verify path and packcheck on each pack. The hostile pack is a refund capability (a financial consequence) bound to a handoff archetype, refused at load. Evidence that would invalidate it: EXE-18 defines the handoff in another contract or field.
2. **"The same universal tests"** is not defined (A1865). Default as in 1. Owner: the Architect.
3. **The "stronger guard" beyond A1900** is NEU-09 (C2) plus what A1865 adds, which is not stated. Default: NEU-11 adds A1900's rule now and stacks on NEU-09 when it exists. Owner: the Architect.
4. **A1900 scope.** A1900 lists "the core, contracts, migrations, Trust rules or packs" and not the model service. Default: the model service is not scanned. Owner: the Architect, if it should be.
