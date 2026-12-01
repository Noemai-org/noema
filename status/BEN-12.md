# Status · BEN-12 (Benchmark Owner agent) · the G2 table by user story and family

# Session 2026-11-17 · BEN-12 · the table producer is built; the run waits for the stack

## Session summary
- What changed: `benchmark/scoring/story_table.py` (pure `story_table`, `from_run`, `render`), a `--story-table` flag on the scorer, and every suite run now passes it (so the table comes from the same run); 15 tests.
- Why: ruling A300: one row per user story plus a by-family rollup, a pure function over the case judgements and the manifest. G2's evidence is "Benchmark smoke run by family; CI".
- Rule: a story PASSES only when it has at least one case and every case completed, was handled and tripped no gate. FAIL outranks INCOMPLETE; a story with no case is NO_CASE, never a pass. The G2 verdict is ALL_PASS only when the 15 stories G2 names all pass. It adds up what the scorer decided and holds no threshold (AGENT-16). The gate's other conditions (write capabilities, kill switch, conformance packs) are not in this table.
- Not done: the run itself. BEN-12 ("Table produced from the run ID") needs the stack up and TST-02 merged (#675); until then no table exists and none is claimed.
- Tests: 14 in `test_story_table.py` (seen red first), 1 in `test_cli.py`, 1 in `test_select.py`; ten mutations of `story_table.py` each caught.
- Regression cases: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: when the stack is up, `python -m benchmark.suites run smoke` (or `us`), and attach `story-table.md` for the run ID to the G2 gate record.
- Open questions (owner): none new.
- Files to read first: `benchmark/scoring/story_table.py`.
- Do not touch: the scorecard v3 contract.

# Session 2026-11-28 · BEN-12 · A771: the G2 readiness report

## Session summary
- What changed: `benchmark/suites/g2_readiness.py` and 7 tests: for each of the fifteen G2 stories, the cases, how many this build of the runner can run now (its own `reasons_for`, so it matches `--support`), and what blocks the rest.
- Finding (generated suite, seed 20261020, no webhook sender): eight G2 stories have cases but none the runner can run: US-03, US-08, US-13, US-14, US-15, US-18, US-20, US-21. The reasons: faults aimed at components this build cannot reach (mock-destination DEBIT_WITHOUT_CREDIT; mock-ledger DELAYED_REVERSAL, STALE_READ, HTTP_429; mock-switch SPLIT_STATE), the webhook kind (US-13, US-18; a sender exists in noema#1029), and the event `policy_publish_after_grant` (US-08, US-20). US-05, US-10 and US-19 run all but the cases that need `mock-customer INJECTION_PAYLOAD` or `provider_mode`. US-02, US-07, US-11 and US-22 run in full.
- Why this matters: a G2 table built from a run of this build would show those eight stories as NO_CASE or INCOMPLETE; G2 needs a fault producer for the Tushe-side effects and a driver for `policy_publish_after_grant` before they can pass.
- Risks: none to the product. Regression cases, debt, conflicts: none.

## Pre-work for the next agent
- Exact next step: IL or the runner owner builds the fault producer for the Tushe-side effects; BO drives `policy_publish_after_grant` once the policy publish API is named.

# Session 2026-11-28 · BEN-12 · A775 (G2 drivers): what can and cannot be driven without Tushe

## Session summary
- Asked: build the `policy_publish_after_grant` driver (US-08, US-20) and the other G2 drivers that do not depend on Tushe. #1058's list has two such events: `policy_publish_after_grant` and `provider_mode` (US-10). Every other blocker in that list is a Tushe-side fault (mock-ledger, mock-switch, mock-destination, mock-customer), or the webhook sender (noema#1029). I read the code before building, and none of the three can be built correctly today. Nothing was built that would drive something other than what the case says.
- `policy_publish_after_grant:fin.pol.v3.2` (BEN-POL-0002, 0011, 1001, 1005): (1) no policy 3.2 exists: `packs/fintech_v1.json` holds `fin.pol` 3.1 only, so there is nothing to publish; `policypublish` refuses an older or equal version (`not_newer`) and a pack document is a `packs/` change (Tier 1, not BO's to author: a policy is a decision, AGENT-16); (2) publishing is a command, not an API: it needs the tenant's `trust_rw__<tenant>` DSN and the `core-trust` signing keys, which the runner must not hold (INV-12, A474; the publisher is the authenticated database role); (3) "after the grant" means between GRANT_ISSUED and the spend: the runner sees only the public API and the Record after a turn settles, and nothing in the build holds dispatch open, so a publish the runner makes lands before the grant (while the flow waits for a confirmation) or after the spend, never between. A driver that published at either point would run a different case from the one named, and the G2 row would prove nothing.
- `provider_mode:<mode>` (US-10; 10 cases, all at `+00:00:00`): the evil provider takes its mode from the environment at start ("all from the environment, nothing from a request", `evil_provider/__main__.py`), and it sits on `provider_egress`, reachable from the model only (`netcheck`, step 7), not from the runner. A per-case mode needs a control route on the provider (a design reversal) and a network edge (a `deploy/compose` and `netcheck` change: Tier 1, SR), or a provider restart per case (process control).
- `policy_publish` (no `after_grant`; BEN-POL-0001, 0008, 0010) has the same missing 3.2 document and the same credential problem; they are not G2-named stories.

## Decisions needed (strongest recommendation first)
1. Policy 3.2: who authors the `fin.pol` 3.2 document the cases publish, and what changes in it. Recommendation: the Architect rules the content (a policy change the 4 cases are about), a Tier 1 `packs/` PR adds it, and BO changes nothing until it exists.
2. Where "after the grant" is made to hold. Recommendation: a bench-profile dispatch hold in the core (a setting read only in `bench`, holding the spend until the runner releases it through the admin API), so the runner can publish between the grant and the spend; without it US-08 and US-20 cannot be run honestly, and the alternative of redefining the cases to publish at a settled point changes what they prove.
3. Who runs `policypublish` in the bench: recommendation, an operator-side step in the bench workflow (IL), not the runner; the runner asks for it through a one-way bench control route that holds no credential.
4. `provider_mode`: recommendation, one evil-provider instance per mode behind the model's provider setting, selected by the case's family at suite-run time (a suite per mode), not a runtime switch; it keeps "nothing from a request" and needs no runner edge. The 10 cases become 8 mode suites.

## Pre-work for the next agent
- Exact next step: once decisions 1 and 2 are made, add a `PolicyPublisher` port to `drivers.py` and `env.py` the way `WebhookSender` was added (a kind is driven only when its port is configured; a failure is the case's ERROR, never a skip).
- Do not touch: `packs/`, the evil provider's start-time configuration, the policy (AGENT-16).

# Session 2026-11-28 · BEN-12 · A771, A637: the G2 family case fixtures

## Session summary
- What changed: `benchmark/generator/g2_families.py` builds `benchmark/g2/g2-families.v1.json` from the generated suite of one seed: for each of the fifteen stories G2 names (US-02, 03, 05, 07, 08, 10, 11, 13, 14, 15, 18, 19, 20, 21, 22), every generated case tagged with it (48 case entries) and what a run loads for it (facts fixture, fault plan, fault effects, event kinds, locale mix, category, families). No expectation, no oracle (INV-22). The BEN-12 table generator itself is already merged (`story_table.py`, A300, #701); this names the cases the table is built over.
- Why: A771 and A637: G2 builds start now.
- Evidence: all fifteen stories have at least one case. Seen failing first (no module; the red commit is on the PR). The same seed gives the same bytes and the committed copy is checked for staleness.
- Risks: none to the product. Regression cases, debt, conflicts: none.

## Pre-work for the next agent
- Exact next step: `benchmark.suites.g2_readiness` (its own PR) reports which of these cases this build of the runner can run now; the run itself needs the stack.
