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

## Built (noema#1689)
- Red `f402a4aa2`, pushed alone and **seen failing in CI**: [job 159207790272](https://github.com/Noemai-org/noema/actions/runs/51515826598/job/159207790272). The `ChannelProducts` tests fail (10 subtests of the planted test, the other-connector test and the ratchet test) and the committed-config test errors; nothing else fails in that job.
- Green `af9625ca7`: the `channel_product` rule (`tools/ci/neutrality_guard.py`, `_channel_regex`, `_own_connector`, `_channel_findings`, called from `_raw_scan`) and the config keys `channel_products` and `channel_product_roots` (`tools/ci/neutrality_guard.json`). The baseline is unchanged: `main` has no hit.
- `fe3c6c9ba`: one case added to a test (no assertion edited), found by mutant 7 below.

## Adversarial QA (AGENTS §12)
- **Hand mutants, 9 of 9 caught:** (1) no capitalised branch; (2) a product's own connector never allowed; (3) any connector allowed; (4) tests not skipped; (5) no trailing boundary on the lower-case name; (6) the rule not called; (7) no word-start on the lower-case name (survived the first run; caught after `fe3c6c9ba` added `unslack`); (8) `.json` not scanned; (9) `packs` dropped from the committed roots.
- **Boundary cases:** an empty product list finds nothing; an empty tree has no finding; `slackness`, `Slackware`, `slacker` and `unslack` are not hits; `slack_channel`, `postToSlack`, `SlackOnly` and `SLACK_TOKEN` are; generated files are skipped and their contract is scanned.
- **Try to break it:**
  - The guard reads text, so a name built at run time (`"Sl" + "ack"`), a homoglyph, or a file type outside `CHANNEL_SUFFIXES` (a `.proto`, a `.csv`, a binary) is not seen. Review and CODEOWNERS (`/packs/`, `tools/ci/`) are the control for those; the rule is a tripwire, not a proof.
  - A directory below a connector root whose name holds the product's name is allowed, so a misnamed directory under `services/core/adapters/` could carry the name. A new connector directory is a Tier 1 change, read by SR.
  - Retries, concurrency, clock skew, tenant and identity do not apply: a CI scan of the tree.
- **Diff:** `git diff --stat origin/main..HEAD` holds only `status/NEU-11.md` and the three `tools/ci/` guard files. gitleaks is clean over `origin/main..HEAD`. The `hard_code` guard, `neutrality_guard.py` (exit 0 on the real tree) and `tools/lint` (exit 0) pass. Full CI at the final head: to be read before Ready.
- **Trace:** `check_pr_trace.py` passes on the PR body.

## Session summary
- What changed (PR links): noema#1689.
- Why: A1900, through NEU-11 (A1865, A1886).
- Risks, and how they are contained: a rule that blocks; `main` holds no hit, so it fails no current file. A1870's connectors (CON-14, CON-15) must sit in a directory named for the product, or they will fail it.
- Tests added: `ChannelProducts` (7 tests) in `tools/ci/test_neutrality_guard.py` (REQ-TST-011, INV-14).
- Regression cases added: the `unslack` case (mutant 7).
- Debt entries: none. Conflicts raised: none (stops 1 to 4 above are open questions, not conflicts).

## Pre-work for the next agent
- Exact next step: the three-pack suite, stacked on EXE-18's pull request when HO opens it (stop 1), once the Architect says what "the universal tests" are (stop 2); NEU-09's terms are C2's (stop 3).
- Open questions (owner): stops 1 to 4 (the Architect; HO for the contract).
- Files to read first: `tools/ci/neutrality_guard.py` (the module docstring), `tools/ci/test_neutrality_guard.py` `ChannelProducts`.
- Do not touch: `neutrality_baseline.json` by hand (`--write-baseline` only, and it can only shrink).

# Session 2026-12-24 15:40 WAT · NEU-11 · the open points of noema#1689, HO

NEU-11 is HO's now (A1979). The points that were open on noema#1689, and what closed each:

| Open point | Answer | Where |
|---|---|---|
| Stop 4: is the model service scanned for channel product names? | Yes (A1988) | `channel_product_roots` holds `services/model`; `test_the_model_service_is_scanned_too_and_its_generated_models_are_not`. `main` has no hit, so the baseline is unchanged |
| Stop 3: the stronger guard beyond A1900 | NEU-09's words plus A1900's names (A1988) | NEU-09, stacked on this pull request (noema#1752) |
| Stops 1 and 2: the three-pack suite | One test program run unchanged on three packs (A1987) | not in this pull request; HO builds it in its own |
| HO's comment: allow `services/core/adapters/handoffs/handoffs.go` to name the product | Not done. Channels are parked (A2043 to A2045), so the file is not in a release and no exemption is needed | no change |

- Red `1a54126d1`, pushed alone, seen failing in CI: [job 159483286237](https://github.com/Noemai-org/noema/actions/runs/51599146810/job/159483286237). Green `dda5c39f4`.
- `main` was merged in first (`381f4773f`).
- The generated models under `services/model/noema_model/contracts/` are skipped for this rule, as for the others: the contract they come from is scanned.

## The universal tests (A1987)

One test program, run unchanged on three packs, with no branch per pack. This is the list of HO's order; the three-pack suite is built in its own pull request, and nothing on this list is proved by noema#1689.

The packs: (1) the finance pack; (2) a console-only pack with no case; (3) a hostile pack that labels a refund as a handoff.

For each pack:
1. It loads pinned, or it is refused at load. The hostile pack must be refused at load.
2. An unknown capability and a prohibited capability are refused.
3. Evidence comes only from declared sources.
4. There is no write without a spent grant.
5. A contradiction freezes everything except the declared handoff steps.
6. An unknown outcome is never resent.
7. ESCALATED comes only after the handoff has verifiably arrived. In the console-only release that means after an operator has opened it (A2043: the console is the only destination); until then it is ESCALATING.
8. Another tenant is refused.
9. The Record reconstructs all of it.
