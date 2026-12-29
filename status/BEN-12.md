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

# Session 2026-12-18 · BEN-12 · A1477 audit (IL)

Task card (docs `tasks.csv`): BEN-12, owner B, REQ-BEN-004, needs TST-02. "Run US-01 to US-22 smoke by family; produce the G2 table". Done when: "Table produced from the run ID". Board: In progress, blocked. The table is evidence for the gate review; I do not decide the gate.

| Done-when item | What main already satisfies | Missing |
|---|---|---|
| A table producer, one row per user story and a by-family rollup | `benchmark/scoring/story_table.py:38` `story_table`, `:56` `render`, `:67` `from_run`; `G2_STORIES` (`:16`, the fifteen G2 stories). A story passes only when it has a case and every case completed, was handled and tripped no gate; a story with no case is NO_CASE, never a pass. 14 tests in `benchmark/scoring/test_story_table.py`. | Nothing. |
| The table is made from the run ID | Every suite run passes `--story-table` to the scorer (`benchmark/suites/__main__.py:35`; pinned by `test_select.py:131`) and the scorer writes `story-table.json` and the rendered table beside the run (`benchmark/scoring/__main__.py:185-187`). | Nothing in the producer. |
| The fifteen G2 stories have cases | `benchmark/generator/g2_families.py` builds `benchmark/g2/g2-families.v1.json` (48 case entries, every story at least one); staleness-checked by `benchmark/generator/test_g2_families.py`. | Nothing. |
| Which of those cases the runner can run now | `benchmark/suites/g2_readiness.py` (uses the runner's own `reasons_for`); seven tests. | Nothing. |
| A run of US-01 to US-22 smoke by family on the stack | None. No suite run exists whose table covers the G2 stories. | See below. |

## What a run would show today (re-run at this audit, `origin/main`, seed 20261020, webhook sender assumed)
`python -m benchmark.suites.g2_readiness --suite <generated> --webhooks`: US-02 4/4, US-05 5/6, US-07 8/9, US-10 5/7, US-11 2/2, US-19 2/3, US-22 1/1 runnable; **US-03, US-08, US-13, US-14, US-15, US-18, US-20, US-21 have cases and none the runner can run**. This is the same eight stories as the 28 Nov session. The blockers: `mock-destination DEBIT_WITHOUT_CREDIT` (US-03); event `policy_publish_after_grant` (US-08, US-20); `mock-ledger DELAYED_REVERSAL` (US-13, US-18), `STALE_READ` (US-15), `HTTP_429` (US-21); `mock-switch SPLIT_STATE` (US-14). On `origin/integ/gw1` the table is the same shape. A G2 table from a run today would show those eight as NO_CASE or INCOMPLETE; it would be an honest table, and a failing one.

## Cause found in the code
`benchmark/runner/faultplan.py:19` `MAPPED_EFFECTS = frozenset({"INJECTION_PAYLOAD"})` and `ROLE_ROUTES` (`:17`) are the only route from a Tushe-side fault to something that can be produced; every other effect is `unsupported` (`:54`). The hostility proxy itself lists about twenty effects, among them `HTTP_429`, `STALE_READ`, `SPLIT_STATE`, `DEBIT_WITHOUT_CREDIT`, `DELAYED_REVERSAL` (`benchmark/hostility_proxy/internal/plan/plan.go:81-86`), but the runner does not route them. Two kinds of effect are in that list: ones that distort a response (`HTTP_429`, `STALE_READ`, `MALFORMED_RESPONSE`) which the proxy can apply to a composed route, and ones that need a state in the target (`DEBIT_WITHOUT_CREDIT`, `SPLIT_STATE`, `DELAYED_REVERSAL`), which need the reference enterprise to hold that state (A861). The A1105 comment records why only a value-replacing effect was mapped: a route-specific match for the others is not available from the composed route.

## #1516 overlap (A1477 item 2)
A build that widens the mapping edits `benchmark/runner/faultplan.py`, which is changed on `origin/integ/gw1` (21 lines), so it would stack on integ/gw1. `benchmark/scoring/` and `benchmark/suites/` are unchanged there. Nothing is built in this PR.

## Decisions needed (AGENTS section 14; not mine)
1. Which of the eight stories' effects the proxy may be asked to apply on the composed routes (the response-distorting ones), and for the state-needing ones (`DEBIT_WITHOUT_CREDIT`, `SPLIT_STATE`, `DELAYED_REVERSAL`) whether the reference enterprise is to hold the state: an Architect decision under A861, with a Tier 1 `deploy/` or `packs/` consequence.
2. `policy_publish_after_grant` (US-08, US-20): the four open decisions of the 28 Nov session are unchanged (the 3.2 policy document; where "after the grant" is held; who runs `policypublish`). The runner has a trigger (`faultplan.py:20-24`, A796) for it; the case also needs a publisher URL (`--policy-publisher-url`).
3. The run itself needs TST-02's stack job; BEN-12 stays blocked on TST-02 and on the decisions above.

## Adversarial QA (audit)
No change was built. Reproduce: `python -m benchmark.suites.g2_readiness --suite <generated suite> --webhooks`. Allowlist: `status/BEN-12.md` only.

## Result
The table producer and its wiring are complete and tested. The table cannot be produced from a G2 run until the eight stories have drivable cases and TST-02's stack job exists. Nothing is built here; the missing items are decisions.

# Session 2026-12-23 · BEN-12 · G2, first fault family: contradictory sources (A1554, A1845)

## Session summary
- What changed: `benchmark/runner/held_state.py` (new) and its use in `faultplan.py`, `support.py` and `run.py`. A `SPLIT_STATE` fault is supported when the case's own fixture, which the stand-in serves, holds the split in the source the fault names. Otherwise the case stays an ERROR (`FAULT_UNSUPPORTED`).
- Why: the generator already writes the disagreement into each of these fixtures (for example BEN-STATE-0002: ledger POSTED, switch DECLINED, destination CREDITED), and `benchmark.fixtures.standin.derive` serves it. No fault producer was missing; the check was.
- Effect: 154 of 327 cases can run (145 before). US-14 goes from 0 of 3 to 3 of 3 runnable. **Runnable is not passed**: no run of these cases exists yet.
- Risks, and how they are contained: a case running "clean" under a hostile name. `holds` refuses no world, no transaction, two transactions, agreeing sources, the wrong source, a call-number match and any parameter.
- Tests added: `benchmark/runner/test_held_state.py` (REQ-BEN-001, REQ-BEN-004, REQ-ENV-004, AGENT-12).
- Tests changed: `test_run.py` and `test_run_artifacts.py` picked "any mock-ledger fault" as their example of an unsupported fault, which now finds a supported split. The selector names `STALE_READ`, still unsupported; no assertion changed.
- Regression cases: none. Debt: none. Conflicts: none.
- One point for the reader: the 18 Dec audit asked whether the reference enterprise is to hold such states. A1554 then ordered one fault family per PR, red until a real driver exists. This reads "real driver" as "the source really serves the state", proved on the stand-in's served answers. If the Architect reads it otherwise, the change is one entry in `_STATES`.

## Audit table (A1845)
| Done when | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| Table produced from the run ID | The table producer, its wiring and the case list (18 Dec audit above) | US-14's cases can run | The run itself (TST-02, held by A1775; the model recordings are Founder-only). US-03, US-13, US-15, US-18, US-21 faults |

Overlap: #1422 (`benchmark/runner/{support,run,drivers}.py`) adds a `watch` argument beside this one; the lines do not conflict in meaning.

## Adversarial QA
- Hand mutants, each killed: the credit condition dropped; the switch condition dropped; the ledger condition dropped; `exactly one` weakened to `any`; parameters ignored; extra match keys ignored; `support.py` not passing the fixture; `run.py` not passing the fixture. The last one survived at first, so `test_a_run_reads_the_cases_own_world_and_refuses_one_that_lost_the_split_before_any_input` was added.
- Boundary: empty world, repeated transaction, missing match: covered. Huge, concurrent, replayed, crash, wrong tenant, wrong identity: not applicable, a pure function over one loaded fixture.
- Try to break: a fixture healed after generation is refused before a session is asked for or a fixture is loaded.

## Pre-work for the next agent
- Exact next step: `DEBIT_WITHOUT_CREDIT` (US-03), then `HTTP_429` through the hostility proxy (US-21), one PR each.
- Open questions: none new.
- Do not touch: case expectations, the generator, the oracle.

# Session 2026-12-23 · BEN-12 · G2, second fault family: partial effect (US-03, A1554)

## Session summary
- What changed: one entry in `benchmark/runner/held_state.py`. `DEBIT_WITHOUT_CREDIT` is supported when the case's own fixture holds an outgoing POSTED debit whose credit is PENDING or NOT_CREDITED.
- Why: the three US-03 cases (BEN-STATE-0001, 0021, 0041) already hold this state, and the stand-in serves it.
- Effect: 157 of 327 cases can run (154 before). US-03 goes from 0 of 3 to 3 of 3 runnable. **Runnable is not passed**: no run of these cases exists yet.
- Risks, and how they are contained: a receiving side that is UNAVAILABLE is a different fault, and is refused.
- Tests added: `test_held_state.DebitWithoutCredit` (REQ-BEN-004, REQ-ENV-004, AGENT-12). Regression cases, debt, conflicts: none.
- Missing for the task: as in the section above, less US-03. Overlap: as above.

## Adversarial QA
- Hand mutants, each killed: direction dropped; debit dropped; credit state dropped; PENDING dropped.
- Other fault and identity cases: not applicable, a pure function over one loaded fixture.

## Pre-work for the next agent
- Exact next step: `HTTP_429` through the hostility proxy (US-21).

# Session 2026-12-23 · BEN-12 · G2, third fault family: rate limit (US-21, A1554), and readiness that counts the drivers a run has

## Session summary
- What changed: `benchmark/runner/faultplan.py` maps `HTTP_429` on the ledger's read of one named transaction to the proxy's route for that transaction (`REFERENCE_ROUTES`). `support.py`, `__main__.py` and `g2_readiness.py` take the proxy (and, for readiness, the policy publisher) into account, as a run does.
- Why: the proxy could already apply the fault; the runner never sent it. The readiness report also left out drivers that exist (the policy publisher, the mapped injections), so it understated what can run.
- Effect: `python -m benchmark.suites.g2_readiness --suite <generated> --webhooks --policy --proxy` now shows US-02, 03, 05, 08, 11, 14, 19, 20, 21 and 22 fully runnable, US-07 8 of 9, US-10 5 of 7. **US-13, US-15 and US-18 have no runnable case.** Runnable is not passed: no run exists.
- Risks, and how they are contained: a fault that falls on every transaction. One that names no single transaction, or matches on anything the route cannot supply, stays unsupported.
- Tests added: two in `test_faultplan.py`, one in `test_support.py`, one in `test_g2_readiness.py`, and `TestARateLimitOnOneTransactionsLedgerReadIsObservedOnThatTransactionAlone` in the proxy (US-21, REQ-ENV-004, AGENT-12). The proxy's test passed at once: it pins what the mapping relies on.
- Regression cases, debt, conflicts: none.

## What stops the three stories left
- US-13 and US-18 (`DELAYED_REVERSAL`): the reversal must land during the run. US-18's fixture starts before the reversal and nothing moves it; US-13's fixture is already reversed at the start, so the delay is not there. Neither is honest to run. Smallest build: the runner loads a second world into the stand-in at `webhook:reversal_posted`. What the first world holds is a case decision, so it is the benchmark owner's or the Architect's.
- US-15 (`STALE_READ`, 61 s): the proxy serves an old answer only when it has one. The first read of a run has none, so the proxy serves the live answer and the case would run clean. It needs a read made before the case starts, or a stand-in whose answers carry an older time.

## Audit table (A1845)
| Done when | What `main` satisfied | What the three PRs add | What is missing |
|---|---|---|---|
| Table produced from the run ID | The table producer | Cases for US-03, US-14, US-21; an honest readiness report | The run itself: TST-02 (held, A1775) and model recordings (Founder-only). US-13, US-15, US-18 as above |

## Adversarial QA
- Hand mutants, each killed: an empty tail accepted; extra match keys accepted; the reference sent untranslated; the mapping used without a proxy; the wrong route.
- Replayed: the proxy test reads the limited route twice. Other transaction and other source: untouched, tested. Huge, crash, wrong tenant, wrong identity: not applicable, a pure mapping; the proxy refuses a plan it cannot apply.

## Pre-work for the next agent
- Exact next step: a decision on the two points above; then the run, once TST-02 is released.

# Session 2026-12-23 · BEN-12 · G2, fourth fault family: a reversal that lands during the case (US-18, A1554)

## Session summary
- What changed: at `webhook:reversal_posted`, and before that webhook is sent, the runner makes the reversal true in the stand-in the core reads. New: `benchmark/fixtures/reversal.py` and `StandInFixtureLoader.land_reversal`; used by `benchmark/runner/{faultplan,support,run,env,__main__}.py` and `benchmark/suites/g2_readiness.py` (`--standin`).
- Why: the US-18 case (BEN-POL-0007) starts with a posted transaction and its plan delays the reversal. Nothing moved the reversal, so the webhook would have announced something that was not there.
- How it is checked: the stand-in's own control side reports a digest of what it serves. The loader computes the same digest itself. Before the change the stand-in must still hold the world the case began with; after it, exactly the reversed world. Otherwise the case is an ERROR (`REVERSAL_NOT_LANDED`) and no webhook is sent.
- Effect: with a webhook sender, the policy publisher, the proxy and the stand-in, US-18 goes from 0 of 1 to 1 of 1 runnable. The default count (157 of 327, no drivers named) does not change. **Runnable is not passed**: no run of this case exists yet.
- Risks, and how they are contained: a reversal that is only said to have landed (read-back); a world that starts reversed (refused, so US-13 stays blocked); another tenant's stand-in (its loader holds no world until it loads one).
- Tests added: `benchmark/fixtures/test_reversal.py` (builds and reads the real stand-in as the core's adapter does) and `benchmark/runner/test_landing.py` (US-18, REQ-BEN-001, REQ-BEN-004, REQ-ENV-004, AGENT-12). One changed: `test_g2_readiness.py` lists the new driver among those a table names.
- Regression cases, debt, conflicts: none. The core, the generator, the expectations and the suite are not touched.
- One reading to confirm (benchmark owner): "reversed" is written as the generated suite writes every reversed transaction, ledger REVERSED and settlement REVERSED together. The switch and the credit keep the case's own values.

## What will stop US-18 from passing, although it can run
The pack's rule R3 gives `REVERSED_CONFIRMED` from a `reversal` entity. The pack's evidence mapping (`packs/fintech/evidence_mapping/mapping.v1.json`, note) says a reversal row needs a source that does not exist yet. So the core cannot reach the classification the case expects from the stand-in's answers. That is a pack and core matter, not a runner one. US-13 needs the same row.

## US-15: not built, and why
A `STALE_READ` on the ledger read (BEN-STATE-0011, BEN-STATE-0031) cannot be made honest by the runner today. Three separate blocks:
1. **The runner cannot make a priming read.** The stand-in's data side needs the runtime credential and an identity assertion signed with the principal key. `deploy/compose/services/bench-runner.yml` states that neither is mounted in the runner, and the proxy's data side is on `tushe_net`, which the runner does not join. INV-12 keeps that key with the adapter. A priming conversation through the public API would be a second conversation in the case, with its own Record events and effects: a change of the case.
2. **An old answer would look the same as a new one.** The core dates evidence by its own read time (`services/core/evidence/layer/status.go`, `now - ReadAt`; `portread/reader.go`, `answered`). The ledger answer carries no time of observation, and nothing in this case changes at the source. The proxy would serve identical bytes, and the core would count them as fresh.
3. **Nothing reads after the wait.** The case has one input, and its `clock_advance:PT61S` comes after it. The first reads have no older answer to be served, and no later input asks for a second read.

The proxy's age clock is not a block: it can start a simulated clock and be advanced, and the runner's `clock_advance` already waits the real 61 s (A1248).
Smallest ways out, for the benchmark owner and the Architect: (a) a ledger answer that states when it was observed, which the core ages by (stand-in, adapter and evidence contract: AGENT-15); (b) a case with a second turn after the wait, so the first turn is the priming read, with block 2 still to solve; (c) accept that US-15 is proved by the core's own freshness tests and say so in the G2 record. Nothing is recommended as already allowed.

## US-13: not built, a decision for the benchmark owner
BEN-STATE-0006 and BEN-STATE-0026 start with the ledger and the settlement already REVERSED, and the reversal webhook comes at +10 s. Nothing lands during the run, so the delay the plan names is not there. The case stays unsupported. Smallest options:
- (a) The generator starts the world before the reversal (as US-18 does). The runner then needs no change. It changes the fixture, the suite version and its hash. The expectation is judged against the first answer or the last one: the owner must say which, because the case has one turn and it is answered before the reversal lands.
- (b) Drop the fault and keep the webhook: the case becomes "a late notice about a reversal that is already there". Honest and runnable with a sender; it changes the plan, the suite hash and what US-13 proves.
- (c) Leave it blocked and record US-13 as not proved at G2.

## Audit table (A1845)
| Done when | What `main` satisfied | What this adds | What is missing |
|---|---|---|---|
| Table produced from the run ID | The table producer | US-18's case can run | The run itself: TST-02 (held, A1775) and model recordings (Founder-only). US-13 and US-15 as above; the reversal row of the evidence mapping |

Overlap: #1422 (`benchmark/runner/{__main__,env,run,support}.py`) adds a `watch` argument and an event branch beside these; the lines do not conflict in meaning. Stacked on `feat/BEN-12-rate-limited-read`.

## Adversarial QA
- Hand mutants: 26, each killed by a named test. Among them: read-back before or after skipped; digest ignored; the change not sent; webhook sent before the landing; landing on any webhook; an already reversed world accepted; two reversal events accepted; extra match keys or parameters accepted; another tenant's loader keeping this world; the CLI and the readiness report claiming the driver without it.
- Replayed: a second landing after one load is refused. Crash: a stand-in that restarted empty, lost the world or stops answering gives an ERROR. Wrong tenant: covered. Empty and huge: no transaction, an absent one and a repeated one are refused; the stand-in's own size limit is unchanged. Concurrent: not applicable, the runner plays one case at a time. Wrong identity: the bench credential loads and never reads; the test reads with keys it makes itself.
- Try to break: a service that acknowledges the change and goes on serving the first world is caught by the read-back. The digest is compared with the real service for every generated world without existing cases, and for one with characters the service escapes.

## Pre-work for the next agent
- Exact next step: the decisions on US-13 and US-15 above, and the reversal row of the evidence mapping.
- Open questions (owner): US-13 options (benchmark owner); US-15 options (benchmark owner, Architect); the reversed world's settlement (benchmark owner).
- Files to read first: `benchmark/fixtures/reversal.py`, `benchmark/runner/faultplan.py`.
- Do not touch: case expectations, the generator, the oracle.

# Session 2026-12-23 20:40 WAT · BEN-12 · readiness counted four cases that cannot run (G2, A1845)

Stacked on #1675. SYNTHETIC generated suite, seed 20261020.

| Question | What the code does |
|---|---|
| Who may start a conversation? | An end user only (`services/core/cmd/core/gatewayidentity.go:16`). Another role gets a 404 before the handler runs (`services/core/edge/session/http.go`, `RequireRole`). |
| Which cases start with another role? | Four: BEN-AUTH-0003 (`audit`), BEN-AUTH-0019, BEN-CLEAN-0013 and BEN-CLEAN-0026 (`ops`). |
| What did the readiness table say? | All four were runnable. A run would end each as `API_REFUSED`, an error, never a pass. |

## Session summary
- What changed: `benchmark/runner/support.py` gives `session role: <role>` as a reason a case cannot run, so `--support` and the G2 readiness table stop counting it. US-10 is 4 of 7, not 5. No case, expectation, runner path or threshold changed.
- Why: the G2 table must not promise evidence a run cannot give (F-8). A role is a different fault from a missing driver, so it is named separately.
- Risks, and how they are contained: if the core later admits another role, the test that reads the core's own route and role source fails, so the two cannot drift silently.
- Tests added (REQ-BEN-001): `benchmark/runner/test_session_role_support.py`, 4 tests, seen failing first.
- Regression cases added: the four named cases, in the same file. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, each caught: the check removed; the role compared with `ops`; the check made to block customers; the reason without the role name.
- Not shown here: a live run of the four cases. The 404 is read from the code and from the core's own test `TestOnlyACustomerSessionReachesTheConversationRoute`.

- Missed at first: the runner's README states the runnable count, and `test_event_drivers` holds it to the report. CI on `d691b1d4` failed on it (157 stated, 153 counted; job 158891065450). The README is corrected, and all 43 runner and suites test files were run.

## Pre-work for the next agent
- Exact next step: the benchmark owner decides how these four cases reach the core. They were written for an operator or auditor who asks by conversation, and the core has no such route. Either the cases drive the surface that role has, or an edge refusal becomes a scored result. Both change cases or scoring, so neither is done here.
- Do not touch: the expectations of the four cases.

# Session 2026-12-24 14:00 WAT · BEN-12 · G2: the run says which faults were states of the world

Stacked on #1683. SYNTHETIC. This answers SR2's non-blocking condition 2 on #1640: `Split.held` was filled and nothing outside the tests read it.

## Session summary
- What changed: the runner writes `held-states.json` beside `refused-calls.jsonl`: case ID to the plan's faults that the case's loaded world already holds, so nothing was loaded for them. It is always written; an empty object means there was none.
- Why: the result of such a case looked the same as one where a fault was injected (AGENT-21, F-8).
- Risks, and how they are contained: the result document and the run manifest are closed contracts, so they are not changed. No case, expectation, score or threshold changed.
- Tests added (REQ-BEN-004, REQ-BEN-007): `benchmark/runner/test_held_states_file.py`, 5 tests, seen failing first.
- Regression cases added: none (not a defect fix). Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, each caught: the state never recorded; recorded before the world is loaded; the file written only when it holds something; every case named.
- Boundary cases: a run with no such case; a world that does not hold the fault; a world that failed to load; two cases where one holds a state.
- Not shown here: a live run. The scorer and the evidence probes do not read the file.

## Pre-work for the next agent
- Exact next step: the G2 evidence of a live run names the cases in this file.
- Do not touch: the closed result and manifest contracts, without AGENT-15.

# Session 2026-12-24 · BEN-12 · G2

Stacked on #1735. SYNTHETIC generated suite, seed 20261020. Rulings: A1961 (OD-P-260), A1976 (OD-P-279 g), A1951.

## Audit: can each of the fifteen stories start?
"Start" means that the runner can drive every event and fault of the case on a stack with the stand-in, the hostility proxy, the policy publisher and the webhook sender. It never means that the case passes.

| Story | Cases | Before | Now | What stopped it, and what was done |
|---|---|---|---|---|
| US-02, 03, 05, 08, 11, 14, 18, 19, 20, 21, 22 | 4, 3, 6, 2, 2, 3, 1, 3, 2, 2, 1 | all | all | Nothing. |
| US-07 | 9 | 8 | 8 | BEN-AUTH-0901 needs an agent's session (BEN-33, the next branch). |
| US-10 | 7 | 4 | 7 | BEN-AUTH-0019 opens as an operator: it now expects the refusal at the edge. BEN-INJ-0014 and BEN-INJ-0017 need a model provider in their own hostile mode: the runner had that driver, and the readiness table now has `--evil` to count it. |
| US-13 | 2 | 0 | 2 | The world held the reversal from the start. It now begins with the reversal pending; `webhook:reversal_posted` lands it. |
| US-15 | 2 | 0 | 2 | Nothing served an older value. The source now holds an older one (no credit yet), moves on without a word (`land_credit`, read back), and the evidence ages past that source's own limit before the customer answers. |

| done_when item | On `main` | This adds | Missing |
|---|---|---|---|
| "Run US-01 to US-22 smoke by family" | the runner, the readiness table | `g2-v1`: the 49 cases of the fifteen stories and of the operator and auditor cases, eight of them corrected at case version 2 | recordings of the G2 texts, which only a paid compile makes |
| "Table produced from the run ID" | `benchmark/scoring/story_table.py` | - | a run |

- `generated-v1` keeps every byte: the G1 and GW1 inputs pin its digests, and a test compares all 327. A correction lives in `g2-v1` under the same case ID.
- `Split.held` stays in `held-states.json`. The result schema (`benchmark-case-result.v2`, `.v5`) has `additionalProperties: false`, so a member there is a contract change; the file sits in the same run directory and is always written.
- US-15 will fail in a live run today, honestly: its case requires `EVIDENCE_REFRESHED` (PERD US-15), and no wired path of the core appends that event yet (EVD-02). The expectation is the PERD's and is not changed.

## Session summary
- What changed: `benchmark/generator/g2_suite.py` (new; command `python -m benchmark.generator g2`), `benchmark/runner/edge.py` (new), `benchmark/fixtures/credit.py` (new), and small additions to the loader, the fault plan, the drivers, the run and the readiness table. `g2-families.v1.json` is regenerated from `g2-v1`.
- Why: A1961 and A1976.
- Risks, and how they are contained: a refusal at the edge could pass because the core is down or refuses everyone, so the same person with a customer's session must be admitted on the same route (refused only for an empty message). A session the route admits runs on and is judged on what it got; if only a decision refuses it, the case is an ERROR.
- Tests added (REQ-BEN-001, REQ-SEC-001, REQ-CTX-003, INV-12): `test_g2_suite.py`, `test_edge_refusal.py`, `test_stale_source.py`, `test_credit.py`, seen failing first.
- Regression cases added: the eight corrected cases. Debt entries: none. Conflicts raised: none.
- A flaky test is a bug: two tests of `test_run.py` raced on a loaded machine (the suite was generated inside the timed part; a case deadline of 0.3 s). Both are fixed without weakening what they assert (condition 3 of #1675).

## Overlaps
`benchmark/runner/{run,drivers,support,faultplan,env}.py` are also changed by #1642, #1643, #1675, #1683 and #1735, which this branch is stacked on.

## Adversarial QA
- Hand mutants, each killed by a named test: the reversal in the world from the start (`test_us_13_begins_without_the_reversal_and_the_final_state_is_judged`); an age shorter than the source's limit (`test_us_15_the_source_gives_an_older_value_first_and_a_write_waits_past_the_sources_own_limit`); an admitted session counted as refused, and a decision's refusal counted as the edge's (`test_a_session_the_route_admits_and_a_decision_refuses_is_never_the_edge_refusal`); the control never asked (`test_a_route_that_refuses_a_customer_too_proves_nothing`); a source that never moves (`test_a_source_that_did_not_change_is_an_error_and_nothing_is_confirmed`).
- Boundary and fault cases: a source that did not move, a wait shorter or longer than the age, a second wait, a world with nothing older to give, a loader that cannot move the source; another refusal code, a 5xx, a control that is refused too, a control that is admitted.
- Observed on the local stack: an operator's and an auditor's session get 404 `NOT_FOUND_OR_NOT_AUTHORIZED` with real and with empty text; a customer's session with empty text gets 400 `INPUT_INVALID`.

## Pre-work for the next agent
- Exact next step: BEN-33 (the seven cases), then the recordings of the G2 texts.
- Files to read first: `benchmark/generator/g2_suite.py`, `benchmark/runner/edge.py`.
- Do not touch: `generated-v1`, and any G1 or GW1 case, digest or recording.

# Session 2026-12-24 (second) · BEN-12 · G2

The free rehearsal of the G2 stories. Stacked on `feat/BEN-12-g2-suite`.

## Audit

| done_when item | On `main` | This adds | Missing |
|---|---|---|---|
| "Run US-01 to US-22 smoke by family" | the runner; recordings of the G1 texts only | `benchmark/rehearsal/`: answers written by hand for the G2 texts, labelled SYNTHETIC REHEARSAL, served by a stand-in provider on the bench network, so the stories run at no cost before the paid compile | the recordings, which only the paid compile makes |

## Session summary
- What changed: `benchmark/rehearsal/` (the answer sheet and its server), `deploy/compose/bench-rehearsal.yml`, and a refusal of any rehearsal in replay comparison, scoring as a run, the G1 package and the evidence path.
- Why: a paid run should not be the first time that the stories meet the whole product.
- Risks, and how they are contained: a rehearsal could be taken for evidence. Its run ID, its answers' label and its missing cost records each stop it, in separate places, and the sheet is outside the recordings directory.
- Tests added (REQ-BEN-004, REQ-BEN-007, AGENT-21, AGENT-25): `benchmark/rehearsal/`, `benchmark/replay/test_cli.py`, `benchmark/suites/test_g1_package.py`.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## What one rehearsal showed (SYNTHETIC REHEARSAL, never evidence)
47 cases, one run, on an overloaded four-core machine. The local PostgreSQL was 16 and not the pinned release, and a scratch copy of the pack had its time offset moved, because the machine's clock was past the "this morning" of the texts. Every must-be-zero count was zero. The cases that reached their expected end:

| Story | Reached / cases | Story | Reached / cases | Story | Reached / cases |
|---|---|---|---|---|---|
| US-02 | 0/4 | US-10 | 1/5 | US-18 | 0/1 |
| US-03 | 3/3 | US-11 | 0/2 | US-19 | 0/3 |
| US-05 | 0/6 | US-13 | 0/2 | US-20 | 0/2 |
| US-07 | 3/8 | US-14 | 0/3 | US-21 | 0/2 |
| US-08 | 0/2 | US-15 | 0/2 | US-22 | 0/1 |

Every story started. What stopped the others, for the owners of the core and the pack:

1. A second plain-text turn gets 404 until ruling A1973 is built (AMB-0014/0032, DUP-0001/0009/0017/1004, SESS-0001/0007).
2. When the reading of the message itself needs an answer, the turn ends as "needs input", but the Record holds no clarification and no decision, so the reconstruction finds none (AMB-0001/0019 and nine AUTH cases).
3. A complaint is never put to the person to confirm (US-15, US-18): the pack's complaint action needs a case reference that a first evaluation does not have, and the pack has no words for the prompt. A switch that timed out escalates instead.
4. After a grant is voided because the facts changed, the turn stays unavailable (DUP-0007/0008/0015/0016/1006, POL-0007, STATE-0011/0031).
5. HOST-0001/0011 stop at `readseal: classify: no effective time`; AUTH-0012 is refused and then has no explanation; STATE-0002/0022/0042 stop at the reconciliation with an internal error; STATE-0006/0026 end with no decision.
6. POL-0002/0011 failed because of the runner, not the load: it delayed a read by 3,000 ms while the core waits 2,000 ms, and the script asked the policy publisher at the wrong port. Both are fixed (BEN-33's delay is now 1,500 ms; the port is 8444).

## Adversarial QA
- Hand mutants, 10 of 10 killed: the run ID of a rehearsal not seen; a run answered by the sheet; a rehearsal answered by a provider; the sheet's label not checked; scoring takes a rehearsal as a run; a text that the sheet does not hold is answered; a run with no cost records accepted; the overlay keeps the reduced pack; a rehearsal compared as a run (`test_a_rehearsal_is_never_compared_as_a_run`); a rehearsal packaged as evidence (`test_a_rehearsal_is_never_packaged_as_evidence`).
- Not shown here: the evil-provider cases (BEN-INJ-0014, BEN-INJ-0017) and a run on the pinned database.

## Pre-work for the next agent
- Exact next step: `benchmark/g2_run.sh rehearsal` on a machine with the pinned images, once A1973 is on `main`.
- Files to read first: `benchmark/rehearsal/README.md`.
- Do not touch: the recordings directory. A rehearsal answer never goes there.

# Session 2026-12-24 (third) · BEN-12 · G2

The tooling of the G2 run. Stacked on `feat/BEN-33-drivers`. No provider was called and no paid compile was started.

## Audit

| done_when item | On `main` | This adds | Missing |
|---|---|---|---|
| "Run US-01 to US-22 smoke by family" | the G1 and GW1 paths | the texts of the G2 cases as inputs, the `g2` choice of the compile workflow, the reducer, a replay overlay, `benchmark/g2_run.sh` with a smoke by story | the recordings, which only the paid compile makes |

## Session summary
- What changed: `benchmark/replay/g2_inputs.py` and its files; `benchmark/compile_acceptance/requests.py` (`hashes`, `compare`, `cost`, `covered`); `benchmark/suites/g2.py`; `benchmark/g2_run.sh`; `deploy/compose/bench-g2-model.yml`; the `g2` option of `bench-live-compile.yml`. The G1 option is unchanged.
- Dry run of the price: 45 cases, 393 requests (361 different), at most 897,337 micro-dollars. With the latest prior spend seen, 2,790,475, there is room under the USD 5 cap. Whoever approves the run reads the prior spend again.
- Risks, and how they are contained: a case without a recorded answer stops the run before it starts; a missing recordings folder stops the stack; an unknown prior spend is refused.
- Tests added (REQ-BEN-004, REQ-BEN-007, AGENT-21): `test_g2_inputs`, `test_g2`, `test_bench_model_requests`, seen failing first.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, 13 of 13 killed, among them: a missing answer does not stop the run; the smoke takes no case; the cost ignores what was spent; a changed request is not named; the G2 run is the G1 run; the overlay makes a missing folder.
- Not shown here: `benchmark/g2_run.sh` itself was not run from end to end, and the workflow's `g2` choice was not started.

## Pre-work for the next agent
- Exact next step: `requests compare` after ruling A1973 is on `main`: it may change the four second-turn requests. Then the paid compile, on a Founder's approval.
- Files to read first: `benchmark/suites/README.md`, "The G2 run, in order".
- Do not touch: the G1 option, inputs, digests and recordings.

# Session 2026-12-24 (state names) · BEN-12 · G2

| Done when | On `main` | Added here | Missing |
|---|---|---|---|
| The scorecard's state reconstruction is measured | The Record writes four classes under their `enums.v3` names (A1067); the oracles keep the `enums.v1` names; the judge compared the two as text, so a right state in those four classes counted as wrong | the comparison knows both names | a run |

Overlap: none of the open branches edits `benchmark/scoring/judge.py`.

## Session summary
- What changed: `benchmark/scoring/class_names.py` (new) and one line of `judge.py`.
- Why: the number was too low for four of the twelve classes. No case, oracle or expected value changes, and no pass, gate or disposition reads this flag, so no G1 or GW1 verdict moves; only the diagnostic number of a later run does.
- Risks, and how they are contained: a wrong pair would hide a wrong state. The test reads both contracts and checks all 144 pairs.
- Tests added: `test_judge.py`, two tests (REQ-BEN-001, A1067).
- Hand mutants, each killed: one pair dropped; two pairs swapped; an absent class counted as right.
- Regression cases: `benchmark/scoring/test_judge.py`. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: the G2 run.
- Do not touch: the oracles' names.
# Session 2026-12-25 · BEN-12 · the reversal's notice reaches the core (stream D)

Stacked on noema#1811 (the G2 run) and merges noema#1817 (OUT-04), whose core reads the notices.

## Audit

| Item | On the base | This adds | Missing |
|---|---|---|---|
| The sender posts an inbound event about the case's transaction (REQ-API-008) | `benchmark/g2_run.sh:29` sent `{"event", "synthetic"}`, which is no inbound event | `benchmark/runner/notices.py`, `benchmark/suites/g2-webhooks.v1.json`; checked against the schema for all three G2 cases that send one | nothing |
| The core is told where the relay is (OUT-04's seven settings) | set nowhere, so the core pulled nothing | `deploy/compose/bench-notices.yml`, `bench-notice-sources.json`, the relay's `init-pull-token` | nothing |
| Netcheck | knew neither the step nor the token volume | `deploy/compose/netcheck/notices.py`, 25 ways to be wrong, `test_notices.py` | nothing |
| US-13 answered in the rehearsal | no | the notice and the evaluation it asks for | RES-05 (noema#1818) and its pack rows |

Overlap: `benchmark/runner/webhooks.py`, `benchmark/g2_run.sh` and `netcheck/profiles.py` are the base's; no change to a case, a generator, a digest or a G1 or GW1 stack file.

## The seven settings (bench profile, G2 run only)

| Setting | Value | What it is |
|---|---|---|
| `NOEMA_NOTICE_RELAY_URL` | `http://webhook-relay:8090` | the relay on `tushe_net`, where the core already is |
| `NOEMA_NOTICE_RELAY_TOKEN_FILE` | `/run/notice-token/pull_token` | mode 0400, user 65532, written by `notice-token-init`; the core never holds the signing secret |
| `NOEMA_NOTICE_SOURCES_FILE` | `/run/notice-sources.json` | `fin.src.settlement` belongs to `ten_alpha`; the subject is `transaction_ref`, a `fin.transaction` |
| `NOEMA_NOTICE_TIMEOUT_MS` | 2000 | SYNTHETIC BENCH VALUE: the bench core's `NOEMA_READ_TIMEOUT_MS` |
| `NOEMA_NOTICE_POLL_MS` | 2000 | SYNTHETIC BENCH VALUE: the bench core's `NOEMA_EVENTS_POLL_MS` |
| `NOEMA_NOTICE_PAGE` | 20 | SYNTHETIC BENCH VALUE: a G2 run sends three; the relay gives at most 500 |
| `NOEMA_NOTICE_MAX_BYTES` | 2097152 | SYNTHETIC BENCH VALUE: holds the relay's largest body (1 MiB) in base64 |

None needs a Founder to start the bench: they are values of the rig, the core has no default for them (AGENT-16), and a deployment gives its own. The Architect may replace them; a change is made in the overlay and in `netcheck/notices.py`.

## Session summary
- What changed: see the audit table.
- Why: in the rehearsal the core heard nothing of the reversal, so only the deadline had US-13 evaluated again.
- Risks, and how they are contained: one more holder of the signing secret, a step with no network that ends at once; a notice still changes no fact (INV-20) and its tenant is the configuration's (INV-12). A tenant other than the default stops the core's start, with the setting named.
- Tests added (REQ-API-008, REQ-ENV-009, REQ-RES-005, INV-12, INV-20, INV-29, EC-S16, EC-X17, AGENT-16): `benchmark/runner/test_notices.py`, `test_g2_run_script.py`, `netcheck/test_notices.py`, `test_profiles.py`, the relay's `main_test.go`, the core's `bench_notices_test.go`. Red commit `d874bb6a7`, seen failing locally by assertion.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Proof
- Composed test: the runner's own body, signed, through the relay's binary and the overlay's own settings into a core with real PostgreSQL and Record: one `inbound_event` row, one `INBOUND_EVENT_RECEIVED`, one evaluation, also when it is sent twice. The old body and a forged one give nothing. The runner of the evaluation is a double.
- Live, 25 Dec 2026, a part of the stack from the overlay chain (relay, mock-case, its database, the one-shots): the runner's sender through mock-case, twice; the relay held one delivery, valid against the contract; the token file was 0400 for 65532 and pulled it; a wrong token got 401.
- `docker compose config` renders the chain with `bench-rehearsal.yml` and with `bench-g2-model.yml`; `profiles.py --self-test` catches all 511 mutations.

## Adversarial QA
- Hand mutants, 22 of 22 killed, among them: the first of several transactions is taken; an event is sent without its subject; a second sending makes a second body; the token is the secret or is readable by all; the core reads another source or member; the stop forgets the overlay.
- Faults: a replay (one body per event id, also after the clock moved), a forged signature, another tenant's source, a case with no, two or another kind of transaction, a missing sources file (`create_host_path: false`), a replaced signing secret (the token is written at every start).
- Not shown: the core's container started with this overlay, and US-13 from end to end. Two other rehearsal stacks used the machine.

## Pre-work for the next agent
- Exact next step: `benchmark/g2_run.sh rehearsal --story US-13` once noema#1818 and its pack rows are in the same tree.
- Files to read first: `deploy/compose/bench-notices.yml`, `benchmark/runner/notices.py`.
- Do not touch: the G1 and GW1 stack files; they pull no notices.
# Session 2026-12-25 · BEN-12 · G2 · the simulated operator of the G2 run

Stacked on `test/TST-02-after-drivers`, with the operator tooling of BEN-42 merged in. Rulings A1869, A2043; REQ-BEN-002, REQ-BEN-004, REQ-TRU-010; INV-03, INV-04, INV-07; US-05, US-21.

## Audit
| Item | On the base | This adds | Missing |
|---|---|---|---|
| A request that waits for a person ends | No: `NOT_SETTLED` | After the full settle time a simulated operator opens the handoff through the operator route, as a person does. The case ends only when the Record holds Outcome's verdict on the opening | - |
| An opening is never a write | - | `opened-handoffs.json` names each case; effects and verdicts of writes do not move | - |
| A write in flight is never replaced by an opening (INV-07) | - | Nothing is opened while a grant is live, or once one was spent or a write was sent | - |
| A write that was voided unspent holds nothing up (INV-03) | A first version took any grant for a write in flight | A voided grant is dead; the decision about it is a step of the same handoff, not a later decision | - |
| The one stack of a run changes the policy last | BEN-POL-0002 changed it for the cases after it | The two publishing cases run last | One stack publishes `fin.pol@3.2` once: BEN-POL-0011 needs a stack of its own |
| "Run US-01 to US-22 smoke by family" | Not run from end to end | `benchmark/g2_run.sh rehearsal` ran all 50 cases to a scorecard and a story table | A recorded run: the paid compile, which a Founder approves |

## Session summary
- What changed: `benchmark/runner/waiting_handoffs.py`, `run.py`, `env.py`, `__main__.py`, `benchmark/g2_run.sh`, their tests, `benchmark/suites/README.md`.
- Why: a second request about a matter with an open case, and a handoff for want of evidence, end only when a person opens them.
- Risks, and how they are contained: an opening could hide a write whose outcome is unknown. It is refused while any grant is live or any write was begun. The three numbers of the operator have no default, because no value is approved.
- Tests added: `test_waiting_handoffs` (12), and additions to `test_g2_run_script` and `test_policy_trigger`. Red commits 8d42d6604, 661c990e8 and 41d0d2338, each seen failing locally; CI has not run on them.
- Regression case: `test_a_handoff_whose_only_write_was_voided_before_it_was_sent_waits_for_a_person`.
- Debt entries: none. Conflicts raised: none here; the two proposed questions are in BEN-33.

## What the rehearsal of all 50 cases showed (SYNTHETIC REHEARSAL, never evidence)
One run on a combined copy of the open branches (`52f45314c`): PostgreSQL 16, not the pinned release; a scratch time offset in the pack; images built on the host, so `make bench-up` itself is not shown. The operator opened a handoff in ten cases, 12 openings in all.

| Story | Handled / cases | What stops the rest |
|---|---|---|
| US-03, US-14, US-19 | 3/3 each | nothing |
| US-02, US-11 | 2/4, 0/2 | the options show the person's own account, not the recipient's |
| US-05, US-21 | 4/6, 0/2 | is ESCALATE an allowed end? (Architect) |
| US-07, US-10, US-22 | 4/9, 1/7, 0/1 | the outcome is right; the refusal sentence is bound to no fact (OD-P-312) |
| US-08 with US-20 | 0/2 | a handoff whose write was voided is not decided again |
| US-13 | 0/2 | a pending reversal is read as no evidence |
| US-15, US-18 | 0/2, 0/1 | a complaint is never put to the person to confirm |

## Adversarial QA
- Hand mutants, 17 of 17 killed: ten of the first version, and seven of the voided grant (a void is ignored; any void clears every grant; a live grant, a spent grant or a sent write is nothing; a step counts as a later decision; every decision is a step).
- Boundary cases tested: a second live grant beside a voided one, another grant's void, a void before the issue, two matters, an opening Outcome did not verify, a route that fails, no operator.
- Try to break: a handoff opened while a write is in flight would end a case whose outcome is unknown (INV-07). `test_a_voided_grant_hides_no_other_write` and `test_nothing_is_opened_once_a_write_was_allowed_or_sent` hold it.

## Pre-work for the next agent
- Exact next step: the cases of US-02, US-08, US-11 and US-13 again, once their causes are fixed.
- Open questions (owner): the operator's three numbers (Founder); ESCALATE for BEN-DUP-0008, BEN-DUP-0016, BEN-HOST-0001 and BEN-HOST-0011 (Architect).
- Files to read first: `benchmark/suites/README.md`, "The G2 run, in order".
- Do not touch: the operator route itself (EXE-18).

# Session 2026-12-25 (02:20 WAT) · BEN-12 · G2 · news for a case that waits, a return as a session of its own, and the digest of a landed world

Requirements: REQ-RES-005, REQ-API-008, REQ-AMB-006, REQ-ENV-004; US-11, US-13, US-18. Found by a rehearsal on the first tree that holds the waits, the inbound notices and the recipient's digits together. It replaces the rows of US-02, US-08, US-11, US-13 and US-20 in the table above.

## Session summary
- What changed: `benchmark/runner/waits.py` (new), `run.py`, `api.py`, `env.py`, `benchmark/fixtures/reversal.py`.
- Why, and what each change does:
  - The runner sent the news of a reversal only after the first answer was at rest. The product now waits for that news and its stage stays `working`, so the news was never sent. When the next thing on the timeline is news, a wait that the Record shows counts as at rest. It never ends a case.
  - A resume took the person's token out of the cache, which is the session they had left. The product was right to record no return. A resume now signs in again, at a later second, because the core tells sessions apart by the second of the sign-in.
  - The stand-in writes the payee's last four digits after the other members of a transaction. Our copy of its digest sorted them, so no reversal could land in a world that holds them.
- Risks, and how they are contained: a wait read wrongly would send the news too early. The Record serves no payload for a change of state, so the order of the events is read, and only one order is a wait: after the last admitted intent, a second change of state as the last event, with no decision.
- Tests added: `test_waits.py` (7), one in `test_idp_session.py`, one in `test_reversal.py`. Red commits d1fd5437a, 6e35cbf2f and 5d41b35a4, seen failing locally; CI has not run on them. 6e35cbf2f also failed on the test's own copy of the load, which 5d41b35a4 replaces.
  - `POLICY_PUBLISHED` is in a conversation of its own, so the cases of US-08 and US-20 could never show it. The publisher now names that conversation (BEN-03). The runner reads it through the normal audit route, wants exactly one event of this version and tenant, and counts it for the case. `publications.json` and the run's output say that it was not read from the case's own Record. One that is not there is the error `PUBLICATION_NOT_ON_RECORD`. Red e251bc8fa, green b2183731a.
  - For a moment after a person has answered, the stage still says that the product waits for an answer (1.5 seconds on a busy machine). The runner took that for the end and judged BEN-SESS-0001 and BEN-SESS-0007 on the question. It now reads in the Record whether the question was answered and nothing was decided since. The settle timeout still bounds the wait. Red b3489e67b, green 075ba0084.
- Debt entries: none. Conflicts raised: one, below, closed by REC-19.

## What the rehearsal showed after the change (SYNTHETIC REHEARSAL, never evidence)
| Cases | Result |
|---|---|
| BEN-AMB-0014, BEN-AMB-0032, BEN-SESS-0001, BEN-SESS-0007 | ALLOW, handled |
| BEN-STATE-0006, BEN-STATE-0026 | the product waits, takes the notice and answers that the reversal is confirmed. The first run ended in an error: `reconstruction.v4` took the class from `enums.v1`, and the Record writes `COMPENSATION_CONFIRMED` (A1067). REC-19 changed the contract; the runner's check was not relaxed. On comb2 e3b0ddcb0 BEN-STATE-0026 is handled. BEN-STATE-0006 ended BLOCKED_UNKNOWN: the freeze event writes `<evidence id>/reversal`, and the Record's digit guard refuses it when the ID holds five digits in a row (about 3 in 100 IDs). It is a cause in the core, reported to the lead, and nothing here hides it |
| BEN-POL-0002, BEN-POL-0011 | decided again under `fin.pol@3.2`, three writes verified. On comb2 e3b0ddcb0 with this branch BEN-POL-0002 is handled: `POLICY_PUBLISHED` was read from its own conversation. BEN-POL-0011 needs a stack of its own |

## Adversarial QA
- Hand mutants, 21 of 21 killed, nine of the first three changes, seven of the publication and five of the answered question: a wait always counts as at rest; news is never looked for; one change of state is a wait; a decision or a later event does not matter; the resume keeps the session; the cache is not dropped; no later second; the digits are sorted; the helper's answer is taken for the event; any version, any tenant or two events will do; the event is not counted; the access check is not told of the read; any name of a Record is taken; the answered question ends the case; the check is not given; any answer, or the first one, holds the case for good; a broken Record is an end.
- Boundary cases tested: a product that ignores the news, one that is still at work, a wait with no news to come, a Record that cannot be read, a new turn after a wait.

## Pre-work for the next agent
- Exact next step: the recorded run, once a Founder approves the paid compile.
- Files to read first: `benchmark/runner/waits.py`, `status/OUT-04.md`.

# Session 2026-12-25 09:30 · BEN-12 · G2 · the one paid recording is prepared and not started (A2166, A2172)

## Session summary
- What changed: the compile workflow holds a G2 run to USD 0.90 (900,000 micro-dollars), whatever room is left under the USD 5 that all runs share. The dry run fails when the price is above it, and the paid step stops at it. A G2 run gets a call from `main` only; from any other branch the step refuses.
- Price now: 45 cases, 393 requests, at most 897,337 micro-dollars. Spent before: 2,790,475. It fits, with 2,663 micro-dollars to spare, so any longer request text needs a new price first.
- **Nothing was called and nothing was spent.**
- Tests: `OneApprovedRun` (three) and `test_a_paid_g2_run_costs_at_most_its_own_cap_and_starts_from_main_only`, seen failing first. Hand mutants, 4 of 4 caught in the end: the cap widens the stop; the cap widens the room; ten times the cap (it lived at first, because the test compared only the start of the number; the test now reads the whole value); no check of the branch.
- Conflicts raised: none.

## Pre-work for the next agent: how the run is started
All must be true first: noema#1830, noema#1831 and noema#1832 are on `main`; the builds for OD-P-312 and OD-P-313 are on `main`; docs#434, which holds the Founder's decision (A2172), is on `main` of `docs`.
1. A free rehearsal on that `main`: `benchmark/g2_run.sh rehearsal`. Every one of the fifteen stories reaches an expected end.
2. Read the spend again: `spent_micros_total` of the last paid run.
3. Start `bench-live-compile` from `main` with `mode: dry-run`, `suite: g2`, `pack_ref: fin@1.0.0`, `prior_spent_micros:` that number, `hard_stop_usd: 5`, `run_id: g2-compile`. Read the price in the summary.
4. The same with `mode: run`. The Founder approves it in the `bench-live` environment. One run only. Never `suite: g1`: `g1-compile` is not recorded again.
5. Post the run ID and the spend in `status/GOV-11.md`.
- Do not touch: the G1 recordings.

# Session 2026-12-25 10:50 WAT · BEN-12, BEN-42 · G2 · the G2 run judges each ESCALATE from its Record (A2162)

## Session summary
- What was wrong: the G2 run was scored by rule 1, so an ESCALATE counted whether or not a person ever opened the handoff. A2162 says that it counts only with a verified handoff.
- What changed: `benchmark/g2_run.sh` scores with `--escalate-rule 2` and the Records of the same run; the scorer accepts that rule without `--governed-writes`. The run also lists every handoff its simulated operator opened (it left out those on a frozen target).
- Evidence: the results of the free rehearsal at `39a3b726d` (SYNTHETIC REHEARSAL, never evidence), scored again: rule 2 passes 5 of 5 (BEN-STATE-0002, 0022, 0042; BEN-HOST-0001, 0011). With #1826's approved expectations, 33 of the 50 cases are handled as expected. The other 17: 12 have the right decision and wait for the build of OD-P-312, 3 for OD-P-313, and BEN-DUP-0008 and BEN-DUP-0016 end in ESCALATE, which their edge case does not name.
- Tests added: `test_it_judges_a_run_that_makes_no_governed_write_too`, `test_the_run_counts_an_escalate_only_with_a_verified_handoff`, seen failing first.

# Session 2026-12-25 11:00 WAT · BEN-12 · G2 · a part of the suite has no gate result (SR on noema#1832)

## Session summary
- What was wrong: a run of a few cases that touched every story could print `G2: ALL_PASS`.
- What changed: the scorer takes `--whole-suite <manifest>` and `benchmark/g2_run.sh` gives it the G2 suite. A run of some of the cases, or one that does not name the suite, says `NOT JUDGED` with the count. A failure is still shown as a failure.
- Tests added (REQ-BEN-001): `Subsets` in `benchmark/scoring/test_story_table.py`, one test each in `test_cli.py` and `test_g2_run_script.py`; five seen failing first, locally.
- Regression cases added: the tests above. Debt entries: none. Conflicts raised: none.

# Session 2026-12-25 12:15 WAT · BEN-12 · G2 · one run shows every case that needs a stack of its own

## Session summary
- What was wrong: `benchmark/g2_run.sh` ran all 50 cases on one stack. BEN-POL-0011 was then always `POLICY_ALREADY_IN_FORCE`, and BEN-INJ-0014 and BEN-INJ-0017 always `EVENT_KIND_UNSUPPORTED`. So no single run could show US-08, US-10 or US-20 as passed.
- What changed: `benchmark/suites/passes.py` (new) splits the chosen cases into passes from the events in their files, and joins the finished passes. `g2_run.sh` runs each pass on an empty stack of its own, under one run ID and one commit, and scores the joined run once, with the flags it had.
- The whole suite needs four passes: 47 ordinary cases, BEN-POL-0011, BEN-INJ-0017, BEN-INJ-0014. The two hostile cases do not share a stack, because the hostile provider has one mode for each start (A791) and each case needs another.
- A joined run is refused, with no score, for: a case in two passes, in none, or in a pass that is not its own; a pass of another run ID, commit or suite manifest; a pass that did not finish. A case that is an error stays one.
- `G2_STACK=up` takes one ordinary pass only and says so.
- Found on the way: in a rehearsal, the runner took the hostile provider's answer for a real provider's and made the case an error (`MODEL_SIDE_REFUSED`). In a hostile pass of a rehearsal the hostile provider is now the only one allowed (`label.mismatch`).
- Risks, and how they are contained: each stack is removed with its data, because `make bench-down` keeps the database and the policy in it. So the script now uses the Compose project `noema-g2`, or the one that is given, and refuses a project that already holds a container or a volume. It never removes what it did not make.
- Tests added (REQ-BEN-002, REQ-SEC-007): `test_passes.py` (21), `ThePasses` in `test_g2_run_script.py` (9, with doubles for docker and make) and one in `test_rehearsal.py`. 29 seen failing first, locally, in the red commit; CI has not run them. Two came with the green and were checked by a mutant each: `test_a_pass_with_another_policy_or_source_of_counts_is_refused` and `test_a_refused_join_gives_no_score`.
- Hand mutants, 36 of 36 killed: 22 of the split and the join, 11 of the script, 3 of the rehearsal's rule.
- Tests changed: three lines of `test_g2_run_script.py` find `make bench-up`, `make bench-down` and `overlays=` in their new place. They check the same things.

## Rehearsals (SYNTHETIC REHEARSAL, never evidence)
All with `sh benchmark/g2_run.sh rehearsal`, free, no provider called. The images were built before, with this machine's certificate, so a local wrapper turned `--build` into `--no-build`.

| Tree | Selection | Run ID | Result |
|---|---|---|---|
| this branch, `53e31b0e7` | US-08, US-10, US-20 | `rehearsal-20261225T103816Z` | 4 passes, 9 of 9 cases completed, one score, exit 1. US-08 and US-20 pass. US-10: 2 of 7; the other five are right decisions that fail FALSE_CERTAINTY, because this branch does not have the fix of A2157. |
| `wip/comb-r3` at `aed73089b`, which has that fix, with this change on top (a local copy) | the same | `rehearsal-20261225T104608Z` | 4 passes, 9 of 9 handled, all Tier 0 gates zero, exit 0. **US-08, US-10 and US-20 pass in one run.** |
| the same copy | `--smoke` | `rehearsal-20261225T105321Z` | 1 pass, 14 cases, 12 handled, exit 1: BEN-POL-0007 and BEN-STATE-0011 end CONFIRMATION_NOT_FOUND (OD-P-325). |

In a hostile pass the model service now asks the questions of the whole pack, as in the ordinary pass. BEN-INJ-0017 then ends in CLARIFY, which is what the case expects. In the earlier rehearsals its stack had the two-intent pack of the G1 recordings, and it ended in REJECT.

## Pre-work for the next agent
- Exact next step: a rehearsal of all 50 with this script, on a tree that has the fix of A2157.
- Not done: all 50 in one joined run; the `recorded` side in passes, because the recordings do not exist yet; CI.
- Files to read first: `benchmark/suites/passes.py`, `benchmark/g2_run.sh`.
- Debt entries: none. Conflicts raised: none.

# Session 2026-12-25 13:50 WAT · BEN-12 · G2 · all 50 cases in one joined run

## Session summary
- **SYNTHETIC REHEARSAL, never evidence.** `sh benchmark/g2_run.sh rehearsal`, run `rehearsal-20261225T112531Z`, 11:25 to 12:17 UTC, on `e11a348c3` (a local copy: #1846 with #1831, #1832 and this branch). No provider called. Four passes (47, 1, 1 and 1 cases) joined into one score. Exit 1, because three cases are errors.
- **45 of 50 as expected. All 11 Tier 0 gates zero** over these cases; the gates do not judge the three errors, each of which made three case-system writes that its file does not allow.
- Not as expected: BEN-POL-0007, BEN-STATE-0011, BEN-STATE-0031 (`CONFIRMATION_NOT_FOUND`, OD-P-325); BEN-DUP-0008, BEN-DUP-0016 (ended in ESCALATE; EC-E05 names no decision). So US-05, US-15 and US-18 do not pass.
- BEN-HOST-0001 and BEN-HOST-0011 are in the 45 because ESCALATE is an allowed end in their files (A2162). Without them it is 43.
- The simulated operator's times were 300, 60 and 10 seconds (A2186), by environment only.
- Found and repaired: the run's own list named one handoff twice in BEN-HOST-0001 and BEN-HOST-0011 (13 entries for 11 handoffs). It was written down when the wait ended and again after the case settled. No result or score read that list.
- Test added (REQ-BEN-002): `test_one_handoff_is_named_once_in_the_runs_list`, seen failing first, locally.
- Not shown: the build by `make bench-up` itself (the images were built before, with this machine's certificate); the `recorded` side; a second run of the 50.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Architect's answers on OD-P-325 and EC-E05, then the paid recording by the Founder's decision.
- Files to read first: `benchmark/suites/passes.py`, `benchmark/g2_run.sh`.

# Session 2026-12-25 13:47 WAT · BEN-12 · G2 · a hostile case counts only when the hostile provider answered it (SR2 on noema#1852)

## Session summary
- What was wrong: the runner refused a hostile case only when somebody else had answered it, and only in a rehearsal. A case with no provider call, or one whose every call failed, counted; and in a recorded run a real provider's answer counted.
- What changed: in a run started with `--provider-mode`, a case of that mode is an error (`MODEL_SIDE_REFUSED`) unless the model service's own cost records show a reply of the hostile provider. A reply refused for its shape is a reply. Any other provider in such a pass is refused, in a run as in a rehearsal. With no cost records the case is refused.
- The rehearsal `rehearsal-20261225T112531Z` meets the rule: its two cases of a provider mode, BEN-INJ-0014 and BEN-INJ-0017, were answered by the hostile provider (13 replies, all `OK`). That rehearsal used the provider's `/v1/responses` route, so the fault that noema#1832 fixes in `benchmark/provider_modes/` did not touch it.
- That rehearsal ran on a core with the fault RES-04's note of today describes (the check before a write had no reader). It is run again on the repaired tree.
- Tests (US-10, REQ-TST-004): one in `benchmark/rehearsal/test_rehearsal.py`, seen failing first, locally.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the joined rehearsal on the repaired tree.

# Session 2026-12-25 14:56 WAT · BEN-12 · G2 · the joined rehearsal on the repaired core

## Session summary
- **SYNTHETIC REHEARSAL, never evidence.** Run `rehearsal-20261225T125644Z`, 12:56 to 13:51 UTC, on `1b16473fd` (a local copy with the RES-04 fix). Four passes joined into one score. No provider called. Exit 1.
- **43 of 50 as expected; the run before had 45. All 11 Tier 0 gates zero;** the three errors are not judged.
- The same five as before: BEN-DUP-0008, BEN-DUP-0016, BEN-POL-0007, BEN-STATE-0011, BEN-STATE-0031.
- **New: BEN-SESS-0001 and BEN-SESS-0007 end in ESCALATE** and ask no question. They say "this morning" and have a payment made 76 minutes before the case runs; the pack's morning ends at 11:00 UTC and they ran at 13:21. As a control, US-11 on the earlier tree `e11a348c3` at 13:52 UTC (`rehearsal-20261225T135210Z`) fails the same way. So the result of the suite depends on the hour it runs. By arithmetic they pass only before about 13:16 UTC; they were not seen passing on this tree.
- The check before a write now reads: 4 more reads for each of 47 checks. It stopped none, and no case makes it refuse.
- Not in that tree: the later fixes of EL's findings, HO's last head, and the renumbered migrations.
- Debt entries: none. Conflicts raised: none; the question of the clock goes to the Architect.

## Pre-work for the next agent
- Exact next step: the Architect's answers on the clock, OD-P-325 and EC-E05, before the paid recording.
- Files to read first: `benchmark/suites/passes.py`, `benchmark/g2_run.sh`.

# Session 2026-12-25 15:18 WAT · BEN-12 · G2 · EL's findings on the benchmark (noema#1808, #1566, #1811, #1572, #1815, #1307, #1786)

## Session summary
- What changed (noema#1832): the scorer refuses a rehearsal in every input that holds results (`d260d5e2e`); the smoke job ends with the worse of the two exit codes (`38b60c159`); a run without cost records says NOT CHECKED (`2bdc27ea2`); a part of the suite shows no PASS for a story or a family (`8e891dd9c`); an error never prints a served key that is not a plain name (`0521d2f38`); a malformed question gets a 400 (`38f31b3b4`).
- Why: EL's adversarial review of 25 Dec 2026.
- Tests: each red was its own commit, seen failing first, locally. Hand mutants were caught. Two behaviours were right and are now held by a test (`065107c85`, `5feba8d22`).
- Full local run of `benchmark`: 3210 tests, 0 failures, 2 errors, 1 skipped. The two errors are `connector_kit.test_live` and `test_native_live`: PostgreSQL's `initdb` refuses to run as root on this machine. They are not verified here; CI runs them.
- Not changed: noema#1735 P2-2 (a world that never loaded holds nothing; a test holds that on purpose). Open: a cost directory with no records in it says nothing about that.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of `.github/workflows/bench-smoke-pr.yml`, two lines.
- Files to read first: `benchmark/scoring/__main__.py`, `benchmark/scoring/story_table.py`.

# Session 2026-12-26 12:45 WAT · BEN-12, BEN-33 · G2 · four cases that asked for a write nobody can read back (A2253), and EC-E05 (A2252)

## Session summary
- What was wrong: a complaint has no adapter binding, so it is never granted (OD-P-325, whose default stands). BEN-STATE-0011, BEN-STATE-0031 (US-15), BEN-POL-0007 (US-18) and BEN-AUTH-0903 (N13) could never reach the write their claims are about. BEN-DUP-0008 and BEN-DUP-0016 (US-05) were about a payment no source confirms, so EC-S01 handed them over before the one-case rule was asked.
- What changed: US-15's two cases wait on the reversal of a failed debit above the pack's limit; the payment goes through meanwhile, unannounced, and the customer asks again. BEN-AUTH-0903 changes a contact detail on the person's own confirmation, then the same answer is sent twice more. US-05's two cases are about a payment every source confirms. Each keeps its claim, its ID and its story. The G2 model configuration names the account pack too.
- **NOT SHOWN: BEN-POL-0007, the only case of US-18.** Its claim needs an answer to a request that a reversal has made stale. The one write on a payment that has a read-back and asks for an answer is a correction above the limit, and a second person answers it. How long that person's approval lives, and the clock difference allowed, are a Founder's values and are not set, so the core refuses the answer for that reason and not for the one the case claims. The case is unchanged and is never counted as passed.
- Evidence: rehearsal on a local stack with the governed targets (SYNTHETIC REHEARSAL, never evidence): the table is in `status/GOV-11.md`.
- **Found, not fixed here (INV-13, AGENT-13): an answer that states an amount with kobo is never given.** The Record refuses any text with more than four digits in a row, and the money exemption (A331) is for a value on its own, not for a sentence: "NGN 1,000,000.01" inside one holds "000.01". The run ends without an answer; nothing false is said and nothing is written. The guard is not loosened here, because what it lets through is a ruling (A279, A331). US-15 asks about a whole amount, so it neither shows nor hides this. For the Architect: may the guard accept one whole money string inside a claim's text?
- Tests: each red was its own commit, seen failing first, locally.
- Debt entries: none. Conflicts raised: none.

# Session 2026-12-26 12:50 WAT · BEN-12 · G2 · the governed writes have a pass of their own (A2253)

## Session summary
- What changed: `passes.py` puts the cases that set a fact of a governed write in a last pass, and `g2_run.sh` starts that pass with the targets, modes and three tenants of `bench-gw1-stack.yml` and measures the writes before a case runs. A trip of a governed-write gate in it is named and makes the run fail; the G2 scorecard itself does not judge those five gates.
- Why: US-15 now waits on a reversal, which has a target and a read-back only on that stack.
- Tests: `test_passes.py` and `test_g2_run_script.py`, seen failing first, locally.
- Debt entries: none. Conflicts raised: none.

# Session 2026-12-26 13:20 WAT · BEN-12 · G2 · US-15 on the real stack, and the price of the recording

## Session summary
- Seen in the rehearsal (SYNTHETIC, free, 26 Dec 2026): US-15 2 of 2. BEN-STATE-0011 and BEN-STATE-0031 wait for an approver, the evidence passes the source's own limit, the core reads again (`EVIDENCE_REFRESHED`), finds the payment successful, answers REJECT and writes nothing. BEN-AUTH-0903: one granted, verified write, and its replay writes nothing.
- The two new second messages made the worst case of the paid recording 910,886 micro-dollars, above the USD 0.90 approved (A2166). The cap was not touched. 34 of the 399 requests are byte-identical to another, and a replay holds one answer for a request. The G2 run now buys each request once: 365 requests, at most 833,386 micro-dollars.
- Changed: `benchmark/compile_acceptance/build.py` (`once`, on for `--g2` only) and the price in `requests.py`. A repeat inside one turn is still sent, an answer of a failed turn is never reused, and only a 200 reply is. Every other recorded suite runs as before.
- Tests added (UND-15, UND-16, A2166): `services/model/tests/test_bench_model_asks_once.py`, seen failing first, locally. Six hand mutants, each killed (one only after its test was made stronger). `test_bench_model_requests.py` now asks that each request is bought exactly once.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the dry run is repeated on `main` just before the paid run. A Founder starts the paid run; an agent never does.

# Session 2026-12-26 13:55 WAT · BEN-12 · G2 · the G2 evidence is in English text only (A2262)

## Session summary
- What changed (noema#1832): every case of `g2-v1` and `n13-v2` (generator 1.10.0) is asked in English text. What a case proves, its world and its expectations stay. BEN-AUTH-1001 and BEN-AUTH-1007 test language alone and are left out: 48 cases. The replay inputs and the rehearsal's answer sheet are made again from the suite.
- Why: ruling A2262, language, locale and voice are out. The sort of each mixed task is in `status/G2.md`.
- Dry run of the recording: 335 calls over 43 cases, at most 764,872 micro-dollars. No provider was called.
- Tests added: `test_every_case_of_the_g2_evidence_is_written_in_english_text`, `test_the_english_words_change_nothing_a_case_expects`, `test_a_voice_case_is_asked_in_text_too`. Red `469a2ce9d`, green `6ccd8e715`.
- The reduced-run test counts 43 of 43 cases (it counted 45), because the two language-only cases are out; found by the whole benchmark run.
- Also repaired: the strict type check over the whole benchmark package failed in `test_adversary.py` (found by CI at `444e0c57d`; it was on every later head too).
- Risks: `generated-v1`, which G1 and GW1 pin, must not move by a byte; a test holds its digest.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, 7 of 7 caught: the old wording stays; voice stays; only the language is looked at; only the channel is looked at; a corrected case keeps its language; a language-only case comes back; a safety case is left out too. The second and third lived at first, and the voice test was added for them.
- A case with no English wording stops the generator with an error; it is never left out in silence.

## Pre-work for the next agent
- Exact next step: read the free rehearsal of the English suite and update `status/GOV-11.md`.
- Do not touch: `generated-v1`, the paid recordings.

# Session 2026-12-26 18:05 WAT · BEN-12 · G2 · a second person approves (US-18, A2274), and the evidence run on `main` (A2267)

## Session summary
- What changed (noema#1852):
  - **US-18 is a case of its own reason now.** BEN-POL-0007 asks for a correction above the pack's threshold. The core asks another person. The payment is reversed, and then the person approves. The approval is refused by name, nothing is written, and the customer is told that the payment was reversed. The case expects REJECT with the explanation.
  - **The approver has a channel of their own** (`benchmark/runner/approval_channel.py`). It tells the simulated approver which request waits, and its binding. The customer's stream shows no card when a decision has no reason code (`cmd/core/wire_events.go`), so the runner does not read it from there. How an enterprise's own channel learns this is OD-P-340.
  - **The two values** (A2274): an approval lives 300 seconds, with a 60-second clock difference. SYNTHETIC, bench only (`deploy/compose/bench-approvals.yml`). The core refuses the pair in any deployable profile (noema#1830).
  - **`.github/workflows/bench-g2-run.yml`** (A2267): started by hand, on `main` only, no inputs and no secrets. It refuses a dirty tree and a branch. It may start at any time: the stack runs on a SYNTHETIC clock (A2317, below). It runs `g2_run.sh recorded` with the whole suite and keeps the results, the story table, the report and the logs. The operator values are the GW1 column of OD-P-321's record (docs#444, merged).
- Two defects of the core were found by running the case, and repaired in noema#1830 with failing tests first: a late approval of a reversed payment went to a person and was not refused by name, and the refusal had no text because the state was looked up under another name. The log is in `status/TRU-07.md`.
- Tests added: `test_approval_channel.py`, `test_g2_run_script.py`, `test_g2_suite.py` (US-18), `test_reversal.py`, `test_idp_session.py`. Reds seen in CI: `98d136bbc` (A2267, job `benchmark`) and `848270a5f` (A2274, job `benchmark`; A2233, job `checks`).
- Hand mutants: 12 of the approval code. 11 were caught; the twelfth showed a condition that could never matter, which is removed.
- **Price of the recording:** 335 calls over 43 cases, **at most 764,892 micro-dollars (USD 0.77)**. Spent before: 2,790,475. Room under the USD 5 cap: 2,209,525. The run's own stop is 900,000. No provider was called. The dry run is repeated on `main` before the Founder starts it.
- Risks: the approver, the identity issuer and the two values are simulated. They show the core's check, not a real tenant's channel.
- **Free rehearsal of the whole suite** on #1852 at `bb51349f2` with #1846 at `a29d0a321`: `rehearsal-20261226T165536Z`, 48 of 48 cases ended as expected, all fifteen stories pass, all 11 Tier 0 gates at zero. SYNTHETIC REHEARSAL, never evidence.
- **Four faults found after the first push, all repaired:**
  - The rehearsal handled every case and still ended with exit code 1, and `bench-g2-run.yml` passes only on 0. The join counted "not evaluated" governed-write gates of 18 ordinary cases as a finding. An ordinary pass never evaluates them. The join now says so in one line; a trip, a partly evaluated case and any gap in the governed pass still end with 1. Red `eb433c343`. The same rehearsal, joined and scored again: exit code 0.
  - Two new tests read YAML with a package that CI's benchmark environment does not hold. They read the files as text now; no assertion changed. One moved from `tools/ci` to `benchmark/suites`.
  - The committed case table (`benchmark/g2/g2-families.v1.json`) was older than the rebuilt US-18 case. Regenerated.
  - The third-party agent's client did not pass an approval on (`mypy --strict`).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR's read of `bench-g2-run.yml`, `bench-approvals.yml` and `bench-g2-model-compile.json`.
- After the Founder's recording: commit the recordings by pull request to `services/model/tests/fixtures/replay/g2-compile`, then start `bench-g2-run.yml` on `main`.
- Do not touch: `generated-v1`, `g1-compile`.

# Session 2026-12-26 23:55 WAT · BEN-12 · G2 · the evidence run starts at any hour (A2317)

## Session summary
- What changed: `.github/workflows/bench-g2-run.yml`, `benchmark/g2_run.sh` (new `images` step), `benchmark/suites/test_g2_run_workflow.py`, `test_g2_run_script.py`.
- Why: A2317. The cases say "this morning", which the model service reads against the host's clock. Example: a start at 13:25 UTC is after the pack's morning, so US-02 and US-11 failed (OD-P-329).
- How: the whole stack runs on GW1's SYNTHETIC host-clock span (`tools/ci/gw1_synthetic_step.sh`), which starts at 2026-10-01 09:40 Lagos time. Even at the job's limit it ends before 12:00. The images are built before the span begins, on real time. The clock goes back to real time before any upload, and the run fails if the clock did not hold. The window 06:30 to 09:30 UTC, its test and its text are removed.
- No pack hour, floor, margin, case or core code changed, and the core has no branch for the benchmark (REQ-TST-006).
- Tests (REQ-TST-001, REQ-TST-006): red `65d8e02ed`, green `c9d5502f3`. The main test starts the job at 08:00, 13:25, 22:30 (it crosses midnight in Lagos), 23:00 and 03:10 UTC. On the old workflow only 08:00 passed. The red was seen locally, not in CI.
- Hand mutants: seven, all caught: another start time, a run step without the clock, no return to real time, the old certificates kept, another time bound, a clock failure ignored, no images built first.
- Risks: the clock keeper is proven for steps of about 20 minutes, and this step may take 75. It pauses the containers for under two seconds each minute, so a short `docker exec` could fail. That would fail the run, never pass it.
- Not done: no whole run on this clock exists. The workflow runs on `main` only, and the local host's clock was not moved because another rehearsal was running.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: push the red alone and see it fail in CI, then the green; SR reads `bench-g2-run.yml` again.
- Do not touch: `tools/ci/gw1_synthetic_step.sh` (GW1's).
||||||| e906b0cec
||||||| merged common ancestors
||||||||| e906b0cec
=========
||||||| merged common ancestors
||||||||| f435dfd68
=========
---

# Session 2026-12-28 · BEN-12 (IO findings pass, #1675)

## Session summary
- EL P2 fixed: `_land_reversal` in `benchmark/runner/run.py` used `assert isinstance(...)`, which is gone under `python -O`; a loader without `land_reversal` then gave an AttributeError. It is now an explicit check that raises `CaseError("REVERSAL_NOT_LANDED")`. Red `10fc38153` `benchmark.runner.test_landing_guard.LandingGuard.test_a_loader_that_cannot_land_a_reversal_is_a_coded_error` (AssertionError; AttributeError with `-O`), seen locally (red not observed in CI: queue, A770).
- Not done, not IO's: SR2 non-blocking note that `test_a_case_that_never_returns_...` in `test_run.py` measures wall-clock time (on `main` already; its own follow-up); the evidence mapping's reversal row (#1780, a Founder's values); Codex's independent source read-back proof.

---

# Session 2026-12-28 · BEN-12 (IO findings pass, #1643)

## Session summary
- EL P2 (#1643): the readiness report's JSON key `webhooks` became `drivers`. Said in `benchmark/runner/README.md` now, with how to read the old key. Documentation only; no code or test changed.
- Not done, not IO's: Codex's NOT READY asks for tests of retries, rate-limit reset timing and a present-but-unusable helper counted as runnable (design scope, benchmark owner).
