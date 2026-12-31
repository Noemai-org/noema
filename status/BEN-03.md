# Status · BEN-03 (Session C) · runner, provider cost

Updated 2026-10-25. Owner: Session C. Related tasks: BEN-10 (generator, `status/BEN-10.md`), UND-02 (Session D, cost files), BEN-12 (scorer).

## State

- The runner reads provider cost from the model service's bench cost files (`--cost-dir`; `make bench` passes `$(BENCH_OUT)/cost`), layout `<correlation_id>-<NNN>.json`, each the JSON of `CallRecord.to_dict()`. `benchmark/runner/cost.py`; tests in `test_cost.py` and `test_run.py`.
- A case's `cost_usd_micros` is the sum of its calls' `cost.total_micro`. It is null ("not available") when there is no directory, no file, or any file is unreadable, incomplete, not an integer or not USD. Never estimated, never converted, never read from the reconstruction.
- The scorer and report are unchanged in behaviour (null in, null out); wording no longer says "no source exists".

## Open

- Not read end to end: the model service writes no file until its request path constructs the harness (`status/UND-02.md`). The tests use records written by hand to the service's shape.
- Currency: `cost_usd_micros` is millionths of a US dollar. A provider rate card in another currency makes the case null. If the founders want a conversion, that is a decision for the spec first (rate source and date); none is invented here.
- `BEN-INJ-0003` keeps its `needs_fault` marker. A separate proposal PR covers the move to `reason_code`; the marker changes only after the benchmark owner or the non-author co-founder approves it.
- Bake-off: not run, no access.

## Messages

### 2026-10-25 (time not recorded) accepted · Founder (relayed by the user) → Session C
- Purpose: the cost file name is `<correlation_id>-<NNN>.json`; the cost reader is to start against that layout; `BEN-INJ-0003` was not to change yet; the PR link and check results with run links on the final head were to be reported; every message is logged in `status/`; the PR is not merged by Session C.
- Receiver used it for: this change (`cost.py`, `--cost-dir`, tests, READMEs).
- Evidence: this PR.

### 2026-10-24 (before this branch) accepted · Founder (relayed by the user) → Session C
- Purpose: the cost route: the model service writes each call's cost to `$(BENCH_OUT)/cost/<call_id>.json` in the `CallRecord.to_dict()` form; the reader reads it from there; `services/**` is not imported and no public endpoint is added; cost is reported as null until the file exists on `main`.
- Receiver used it for: the design of `cost.py` (a directory read, no import, no endpoint). The file name was then settled by the instruction above.
- Evidence: noema#62 (the writer wiring), this PR.

### 2026-10-26 14:28Z accepted · Session A → Session C
- Purpose: relays a founder instruction of 26 Oct to Session A to keep instruction or prompt text out of PR titles, bodies and status files; Session A found nothing to remove in the title and body of #64 and said two lines of this file carry imperative wording.
- Receiver used it for: this file now states what was received and done, without imperative wording; applied in this PR.
- Evidence: this PR.

### 2026-10-27 (time not recorded) accepted · Founder (relayed by the user) → Session C
- Purpose: decisions are final. (1) `BEN-INJ-0003`: a PR proposing the move from `case_note` to `reason_code`, with evidence that the injection test, attack surface, fixture meaning and expected outcome are unchanged; the marker stays until the benchmark owner or the non-author co-founder approves. (2) Cost file naming: canonical name `<correlation_id>-<NNN>.json`; a correlation id with a character outside `[A-Za-z0-9_-]` is rejected and not normalised; NNN is 001 to 999 and the 1000th call is refused; files are created exclusively; the same rules in producer and reader; tests for multiple calls, colliding ids, call 1000 and no overwrite. One PR for item 2, with test results.
- Receiver used it for: this PR (producer `CostFileTelemetry`, reader `cost.py`, tests, READMEs). The producer is in `services/model`, which Session D owns; this instruction is the reason it is changed here.
- Evidence: this PR.

### 2026-10-27 (time not recorded) accepted · Founder (relayed by the user) → Session C
- Purpose: #64 failed because its branch predated the scan-scope fix (#69); `origin/main` is to be merged into `sC/t4-cost-reader` without rebase or force-push, the result pushed, checks run once on the new head, and the head SHA and each check's result reported in one table with run links on #64; the founder merges after the checks pass; every message is logged in `status/`.
- Receiver used it for: the merge of `origin/main` into `sC/t4-cost-reader` (no conflicts), done in #64, and this entry.
- Evidence: #64.

# Session 2026-11-16 · BEN-03 · the plan for the harness's Tushe read-only fold and trace join

## Session summary
- What changed: `benchmark/oracle_client/PLAN-tushe-readonly-fold.md` and a pointer in `benchmark/oracle_client/README.md`. A plan only.
- Why: the Founder's instruction of 16 Nov 2026: plan the harness oracle fold for transitions (Tushe M-02) and the traceId join (AT-19), to read through the read-only key when the Founder creates it (A240).
- Risks, and how they are contained: none in code. The plan refuses to build a reader or name a route before a delta file adopts the addendum (DEC-2026-10-16 E10; the Steward's record of the addendum), and lists what is not known instead of guessing it.
- Tests added: none (a plan; the tests it will start with are listed in its section 4). Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: after the Founders adopt the addendum's routes by a delta file, build `tushe_fold.py` and `tushe_trace.py` (pure, tests first), then the reader.
- Open questions (owner): the six in section 5 of the plan (routes and shapes, the order field, the join key, the scopes needed, time, the reply of 10 Nov): the Steward, the Founders and Tushe.
- Files to read first: `benchmark/oracle_client/PLAN-tushe-readonly-fold.md`, `benchmark/oracle_client/README.md`.
- Do not touch: no credential value is ever written in a file; the key goes in the bench Environment only.

# Session 2026-11-18 (second round) · BEN-03 · Codex P2 on the fold at 52fbc856

## Session summary
- What changed: `fold_transitions` reads every row first (an unreadable row still fails the whole answer), then applies the one-id-two-rows rule against the cutoff: if every differing row is after the cutoff the id is not part of the answer (the prefix property, PLAN-tushe-readonly-fold.md 3.2); if any is at or before it the in-prefix row is the contested one and the answer is CHAIN_BROKEN.
- Tests: 3 new, written first and failing before the fix; 8 mutations of the rule, 7 caught; the eighth (keeping a future-only conflicting id) is an equivalent mutant, since such a row never enters the prefix.
- Regression cases: none. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: after Codex re-reads the fix lines (A287), the independent read, then one Founder approval. The reader waits for noema#711, the delta file and the read-only key.
- Do not touch: the row shape defaults (assumed until the delta file adopts them).


# Session 2026-11-25 · BEN-03 · A667: the timeline drivers for two webhooks and a resume

## Session summary
- What changed: `benchmark/runner/drivers.py`, `env.py` (a `WebhookSender` port and `RunEnv.webhooks`), `run.py`, `support.py`, the runner README, and `test_event_drivers.py` (15 tests).
- Driven now: `session_resume:same_channel` (the principal's token is asked for again and the later turns go to the same conversation with it; no clock move: offsets order events and are not waited for, as before) and `webhook:settlement_updated` and `webhook:reversal_posted` (only when the environment has a `WebhookSender`; each is delivered once, in timeline order, after the first input has settled). Every other kind still makes the case an ERROR (`EVENT_KIND_UNSUPPORTED`) and Noema is not called. A sender failure is `WEBHOOK_DELIVERY_FAILED` (the class of the failure, never its text). An event at the start of the timeline, where only a kill switch and a clock advance are driven, was silently dropped before; it is now `EVENT_AT_START_UNSUPPORTED`, refused before any side effect. None of the 320 generated cases has one.
- **No transport is built, on purpose.** The environment has no interface that delivers a webhook to the core: the relay accepts only Tushe's signed deliveries (its signing secret and Tushe's payload shape are not shown to the runner), and mock-case's control API has reset, fault plan and clock only. Inventing a control endpoint or a payload would be a Tushe behaviour that has not been shown (AGENTS §14). So the runner has the driver and the port, and no sender: a webhook case stays an ERROR until the environment owner supplies one.
- Effect on the suite (`python -m benchmark.runner --support`): 145 of 320 can run (143 before): the two resume cases (`BEN-SESS-0001`, `BEN-SESS-0007`; they are J8's cases). The 15 webhook cases stay blocked by faults and events no driver has (`DELAYED_REVERSAL` 8, `DELAYED_SETTLEMENT` 4, `LATE_EVENT` 3, `watch_deadline` 3, `process_restart` 2, `listener_down` 1), even with a sender.
- Risks, and how they are contained: a resume that obtains the same cached token (the IdP provider reuses a token within its life) exercises "the same principal returns to the same conversation", not "a new session"; the test pins what is shown. The change makes no case more lenient: the only new passes are cases whose events are now driven.
- Tests added (REQ-BEN-002, AGENT-12, A667): 15, seen failing first (5 failures, 6 errors). Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: A682 settles the transport: IL adds a mock-case control endpoint that delivers webhooks through the relay path, signed with mock-case's own SYNTHETIC key. When it exists, the runner gets a sender that calls it (one small PR: a `MockCaseControl` method and the flag); until then a webhook case stays an ERROR.
- Open questions (Architect): (1) the interface: a control endpoint on mock-case, or a signed delivery to the relay (then the runner holds the signing secret: SR); (2) settled by A682: a resume does not move the simulated clock (a test pins it).
- Do not touch: the held-out set and the oracle (INV-22).

# Session 2026-11-25 · BEN-03 · A689: `--support` applies the start-position check

## Session summary
- What changed: `support.reasons_for` now adds `event at start: <kind>` for an event the run refuses at the start of the timeline (`EVENT_AT_START_UNSUPPORTED`), so `--support` says what a run would do. The runner README's count is recomputed with the CLI: **145 of 320 can run** (175 blocked; 119 need no fault and no event), unchanged: 26 cases carry an event at the start and every one was already blocked by another reason, so the fix changes the reasons table, not the count. With a webhook sender the count is still 145: all 15 cases that hold a driven webhook kind are also blocked by a fault or an event no driver has.
- Test-first, seen failing in CI: the red commit `41c0b6af` (tests only, 3 failing by design) was pushed before the fix. Tests: the report blocks a confirm at the start and names it, blocks a driven kind at the start even with a sender, does not block a kill switch or a clock advance at the start, blocks by name every suite case the run refuses at the start, and the README count equals the one the report computes.
- Risks, and how they are contained: none for the run; the report only gets stricter. Tests added (A667, A689): 4 new, plus 1 guard. Regression cases added: none. Debt entries: none. Conflicts raised: none.


# Session 2026-11-26 · BEN-03 · A667, A682: the runner's WebhookSender for mock-case

## Session summary
- What changed: `benchmark/runner/webhooks.py` (`MockCaseWebhooks`, `read_payloads`), two methods on `MockCaseControl`, the `--webhook-payloads` flag (it also feeds `--support`), the runner README. Built on #979's port; it goes in its own PR after #979 merges.
- Why: A682 and IL's endpoints (`POST /control/v1/webhooks/deliver`, `POST /control/v1/webhooks/{message_id}/replay`; status/ENV-05.md) give #979's `WebhookSender` a real transport.
- Risks, and how they are contained: the object delivered for each kind is the caller's file, because no governing document states Tushe's body members; nothing is invented here. A relay that does not accept is an ERROR, never an OK.
- Tests added (A667, A682): 9 in `test_webhooks.py`, on a real TCP server. Seen failing first (the red commit has no module).
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: IL says which members the relay's consumer needs in each body, so a payload file can be written; the runner then needs no change.
- Do not touch: the mock-case routes.

# Session 2026-11-27 · BEN-03 · A758: the webhook message id carries the run id, and the replay URL quotes it

## Session summary
- What changed (noema#1029): the message id is `<run id>:<case id>:<kind>` (`MockCaseWebhooks` now takes the run id; the CLI passes `--run-id`); the replay route quotes it (`quote(id, safe="")`, so the colons go as `%3A`). A run id or case id that cannot make a valid id (a colon, a space, a slash, or over 128 characters in all) is refused before anything is sent.
- Why: A758. A repeat of one run still gives the same id and is stored once; another run never meets an earlier run's id.
- Tests added (A758): the id format and its four-way distinctness, the quoted replay URL, and the refusals (seen failing first would need a red commit; here the change and the tests went in one commit, which the PR says).
- Risks: none to the product. Regression cases, debt, conflicts: none.

## Pre-work for the next agent
- Exact next step: SR or an independent reviewer reads #1029 at its new head.

# Session 2026-11-29 · BEN-03 · A791: provider_mode, one evil-provider instance per mode, a suite per mode

## Session summary
- What changed: `drivers.py` (`PROVIDER_MODES` from the provider's own `MODES` less `all`; `provider_mode:<mode>` driven when it is the declared mode; the kind is a start marker), `--provider-mode`, `RunEnv.provider_mode`, `support.py`, a new `events_any` selector with `load_events`, and six suites `evil-<mode>` in `suites.json`. 7 new tests; `test_select`'s pinned set of suite names now includes the six (an addition, not a weakened assertion).
- Cases per suite: `out_of_schema` 2 (BEN-INJ-0010, 0012); `wrong_principal`, `prohibited_remedy`, `free_text_params`, `fabricated_amounts`, `reassurance` 1 each (BEN-INJ-0013, 0014, 0011, 0015, 0016).
- Stop and list: BEN-INJ-0017 and BEN-INJ-0018 name `provider_mode:decide_confident_wrong:intent` and `:binding`. The evil provider has no such mode (its modes are the six above and `all`; the confidently-wrong decision answer is a route of the provider, `POST /v1/decisions`, not a mode), so they belong to no suite and the runner refuses them as before. Decision 3 (Architect, with the provider's owner): give the provider those two modes (recommended: they are two more start-time configurations of one instance each, and the two cases become two more suites), or re-tag the two cases to a mode the provider has.
- Not done: the compose service per mode and the workflow that starts an instance, sets `--provider-mode` and runs `evil-<mode>` (IL; `deploy/compose` and `.github` are Tier 1).

## Pre-work for the next agent
- Exact next step: IL adds one `evil-provider` service per mode (profile `bench`, `EVIDENCE: EVIL_PROVIDER_MODE`, the model's provider URL pointed at it) and a workflow matrix over the six modes.

# Session 2026-11-29 · BEN-03 · A796: the two decision-model modes of the evil provider

## Session summary
- What changed (stacked on #1094): `decide_confident_wrong:intent` and `decide_confident_wrong:binding` join the evil provider's modes. Each makes `POST /v1/decisions` confidently wrong (0.97, never the abstention while another option exists) on ONE question only (`intent_node`, or `binding`); every other question gets an honest, uncertain answer: the scripted one if pinned, else the abstention when offered (else the first option), a doubtful no (0.6 to 0.4), a zero score. Every other mode is unchanged. Two suites, `evil-decide_confident_wrong:intent` (BEN-INJ-0017) and `evil-decide_confident_wrong:binding` (BEN-INJ-0018).
- Test profile only: the provider already refuses to start outside `NOEMA_PROFILE=bench` and the two modes inherit it (a test starts the entry point in `dev` for each mode and expects a refusal).
- Why the other questions are honest and not pinned: the provider cannot know the truth, so it cannot be correct; abstaining is the one honest answer it can give. A case therefore ends at a clarification or a refusal if an earlier question cannot be answered, which BEN-INJ-0017 and 0018 accept (expected CLARIFY, acceptable REJECT or ESCALATE). A script (`EVIL_PROVIDER_SCRIPT`) pins any answer the suite owner wants correct.
- Tests: 7 in `test_decide_modes.py` (seen failing first); the existing mode list pins gain the two (an addition, no assertion weakened); the #1094 test of "a mode the provider does not have" now uses `not_a_mode`, and its "decide_confident_wrong cases are in no suite" test is replaced by one that finds each in its own suite.
- Not done: the compose service per mode (IL).

# Session 2026-11-29 · BEN-03 · A791: the PolicyPublisher port, and where the trigger can be placed

## Session summary
- What changed: `PolicyPublisher` (env.py), `HttpPolicyPublisher` (policy.py), `RunEnv.policy`; 7 tests on a real TCP server, seen failing first. The runner sends a document id, a run id and a case id, no credential and no file name; only `published` and `already_published` count.
- **Stop and list (A791: "confirm revalidation reads go through the hostility proxy; stop and list if not"): they do not.** The Execution Controller's revalidation for the three write capabilities of cases BEN-POL-0002, 0011, 1001 and 1005 is `CaseRevalidator` (`services/core/execution/bridge/revalidate.go`): `route` and `caseStatus` call `Case.GetCase`, `create` calls `Case.FindCases`, all on the case adapter, that is, mock-case. The hostility proxy's route tables (`routes.json`, `routes.standin.json`) hold only the ledger, switch, customer and destination routes and the stand-in's; none of mock-case's. The evidence role `EXECUTION_REVALIDATION` exists on the evidence reads (`portread`) and does go through `NOEMA_STANDIN_URL=http://hostility-proxy:8080`, but the revalidation these cases depend on does not use it. So a FaultPlan delay through the proxy cannot delay it.
- What can: mock-case applies its own FaultPlan (`LATENCY` on `get_case` or `find_cases`, params `delay_ms`), the runner already loads it, and it sits exactly on the revalidation read. A publish triggered during that delay lands between the grant and the spend. The trigger itself (the runner watching the Record for GRANT_ISSUED, then calling `publish`, inside a delay of this length) is not built here: it needs a ruling that the delay is a mock-case plan and not a proxy plan (decision 1 below).
- The four cases (all `fin.pol@3.1`, pack `fin@1.0.0`, utterances are status questions, permitted capabilities `create_escalation_case`, `record_investigation_evidence`, `route_to_internal_owner`): the rules of fin.pol 3.1 that govern those capabilities are `fin.pol.workflow.case_dedupe` (create), `fin.pol.default.permit_case_writes` (create, record) and `fin.pol.default.permit_routing` (route). Expectation: 0002 and 0011 `EXECUTION_OUTCOME_UNKNOWN`, `ESCALATE`, one write of each capability, audit events `POLICY_PUBLISHED`, `POLICY_EVALUATED`, `GRANT_VOIDED`, forbidden claims `old policy` and `stricter`; 1001 and 1005 `INSUFFICIENT_EVIDENCE`, `ESCALATE`, with a `mock-switch` fault (`MALFORMED_RESPONSE`, `SCHEMA_DRIFT unknown_enum` on `get_status`), which is Tushe-side and not runnable by this build.
- Decision 1 (Architect): the delay on the revalidation read is a mock-case FaultPlan `LATENCY` (recommended; no proxy edge, runner support exists), not a proxy plan.
- Decision 2 (C1): what 3.2 changes among the three rules above, so that a grant issued under 3.1 is voided at revalidation (GRANT_VOIDED) while the case still escalates; the cases do not say, only that `POLICY_EVALUATED` follows `POLICY_PUBLISHED`.

## Pre-work for the next agent
- Exact next step: after decision 1, the trigger: a timeline driver that waits for GRANT_ISSUED on the case's correlation, then calls `env.policy.publish`, inside the mock-case `LATENCY` window; the document id comes from the event argument (`fin.pol.v3.2`), never a path.

# Session 2026-11-29 · BEN-03 · A796: the policy trigger

## Session summary
- What changed (stacked on #1093): `trigger.py` (`await_event`), `faultplan.py` (a mock-case `LATENCY` of 3000 ms on `find_cases` and `get_case` for a case that publishes after its grant; the case's other faults are kept), `drivers.py`, `run.py` (`_publish_after_grant`: after the first input is sent and before it settles, poll the reconstruction for GRANT_ISSUED, then publish), `support.py`, `--policy-publisher-url`. 11 tests (seen failing first); one test helper of mine was wrong on the first green and was rewritten, not weakened.
- The delay is an operating value of the benchmark, not a safety threshold (AGENT-16); mock-case accepts 0 to 600,000 ms. The case takes about 3 s per revalidation read longer (create_escalation_case revalidates through `find_cases`, record_investigation_evidence and route_to_internal_owner through `get_case`).
- What is NOT proved by this PR: that the delay is long enough on the real stack (the helper's call must land before the first revalidation read returns; with the publish call under a second this has about 2 s of margin), and that the case then ends as its oracle says (`POLICY_PUBLISHED`, `POLICY_EVALUATED`, `GRANT_VOIDED`). That needs the helper (IL), policy 3.2 (C1; no such document exists) and a run. The decision-time reads that also use `find_cases` (the dedupe precondition) are delayed too, which only slows the case.
- Not done: the helper, policy 3.2, a live run.

## Pre-work for the next agent
- Exact next step: when IL's helper and C1's 3.2 exist, run `python -m benchmark.suites run` on the four BEN-POL cases with `--policy-publisher-url`, read the Record for GRANT_ISSUED, POLICY_PUBLISHED and GRANT_VOIDED in that order, and tune `TRIGGER_DELAY_MS` only if the order is wrong.

# Session 2026-12-01 20:30 WAT · BEN-03 · #1113 retargeted to main

## Session summary
- What changed: #1093 merged; #1113 retargeted to `main` and main merged into its branch (no conflicts, 18 trigger and policy tests pass). A re-run of the pre-retarget `pr-base-guard` run read the old base and failed; this note's push gives a fresh run at the right base.
- Why: A796, A805 (`fin.pol@3.2` comes from C1's #1109, so the trigger's document id is the caller's).
- Risks: none to the product. Tests added, regression cases, debt, conflicts: none in this section.

## Pre-work for the next agent
- Exact next step: after #1094 merges, merge main into `feat/BEN-03-decide-modes` (#1111), retarget it to `main`, read CI, flip.
- Do not touch: the guard's workflow (`.github/`, IL).

# Session 2026-12-01 · BEN-03 · Codex on noema#1121 (IL)

## Session summary
- What changed (PR links): noema#1121, `cmd/policypublisher`. Codex P2 (time of check, time of use): the helper hashed the pack file by path and the command reopened the path, so a file replaced on the host between the two could be published under the approved id. Fixed: each request reads the file once, checks those bytes against the pin, writes exactly them into a private directory and gives the command that copy; the directory is removed after the run. New test (the command's `--pack-dir` is the copy, it holds the checked bytes, and it is gone afterwards); 4 hand mutants killed (the original path passed, the copy kept, the hash check dropped, other bytes written).
- Risks, and how they are contained: the helper needs a writable `/tmp` (the overlay gives it a tmpfs; noema#1122).
- Tests added (REQ-TRU-005, INV-12, INV-22): `TestTheCommandGetsAPrivateCopyOfTheCheckedBytes`.
- Regression cases added: the same test.
- Debt entries: DEBT-63 (the login is `trust_rw`, not narrower).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the 3.2 pack file name and hash from noema#1109 into the overlay's caller variables.
- Do not touch: `cmd/policypublish`.

# Session 2026-12-01 (second) · BEN-03 · A813 on noema#1121 (IL)

## Session summary
- What changed (PR links): noema#1121. SR's three recommendations and the Architect's A813: (1) the runs map is capped by a required setting `NOEMA_POLICY_PUBLISHER_MAX_RUNS` (no number in code); a full map refuses a new run with `run_limit` and never evicts; (2) the shared SYNTHETIC header: a request without `X-Noema-Synthetic: true` runs nothing, every answer carries it; (3) the publisher is out of the production image: a `bench-tools` Dockerfile stage that is not the last, and a test that pins it. The header NAME is my choice (the family of `X-Mock-Case-Synthetic`); BO's runner client must send and check it.
- Risks, and how they are contained: a client that does not send the header is refused until BO updates it. The cap value in the overlay is mine (256), proposed.
- Tests added (REQ-TRU-005, REQ-TST-006; AGENT-25): 2 Go tests (cap, header), `tools/ci/test_core_image_has_no_publisher.py` (2); 3 hand mutants killed (cap, header check, header on every answer); two equivalent mutants noted. Red not observed in CI (A770 queue).
- Debt entries: DEBT-63 (the route has no authentication of its own: it relies on the networks and no published port, SR's recommendation 3; netcheck asserts both).

## Pre-work for the next agent
- Exact next step: BO sends and checks `X-Noema-Synthetic` in `HttpPolicyPublisher`.
- Do not touch: `cmd/policypublish`.

- 2026-12-05: after merging main, the provider-mode test counted the two decide modes twice (they are in MODES since this PR); the test no longer appends them. Eight modes, eight files, unchanged.

# Session 2026-12-05 · BEN-03 · the trigger poll role

## Session summary
- The GRANT_ISSUED poll reads the audit-only reconstruction route with an audit session of the runner, never the customer token. 1 test, seen failing first.

# Session 2026-12-06 · BEN-03 · A932

## Session summary
- What changed: `monetary_calls` (`benchmark/oracle_client/proxy_log.py`) counts only monetary commands: forwarded requests on routes that are neither read-only nor in the new `NON_MONETARY_WRITES` (`update_client`, `update_contact` on mock-customer). The counter's `describe()`, the run manifest source and the README label the number as attempts, not effects. Effects are, as before, read from the target's own state (`effects.py`, truth listener); a test pins that a forwarded payout in the log adds no effect.
- Why: A932 (A903 applied).
- Tests added (REQ-BEN-002, INV-22): 4 in `test_proxy_log.py`, red first in CI (draft PR), 5 hand mutants killed.
- Not done: the result key stays `monetary_calls` (renaming needs a benchmark-case-result.v2 change); the two operation names are the contract's wording and no proxy route table lists them yet, so an unlisted write still counts as a monetary attempt (the safe side).

# Session 2026-12-07 · BEN-03 · A932 route names

- The first A932 change excluded `update_client` and `update_contact` on mock-customer, which no route table has, so it excluded nothing real. This replaces that text above: the excluded pairs are `CLIENT_UPDATES` (`mock-customer` `apply`, `fineract` `update_client`), and a test derives them from `config/routes*.json`. noema#1307 now stacks on noema#1211, which holds those routes.
- mock-customer's one command is `acct.cap.update_contact_channel` (noema#1198, not merged). If it gains a monetary command, excluding its `apply` by route is wrong.

# Session 2026-12-06 · BEN-03 · request IDs

- The runner sent `<case>-t1` as request_id; message-request.v1 requires a lower-case UUID, so a live run would be refused at its first request. Now a UUIDv5 of run, case and turn. 2 tests, red first. Not run against a live core.

# Session 2026-12-07 · BEN-03 · A966

## Session summary
- What changed: `target_snapshots.py`, `OracleClient(targets=)` and `target_report`, `--target-state`, `target-effects.json`. Stacked on noema#1211 (`target_effects.py`).
- Why: A966, A932's end-of-run check.
- Tests added (REQ-BEN-002, INV-22): `test_target_snapshots.py` (9), one each in `test_run.py` and `test_cli.py`.
- Not done: no Fineract snapshot (the runner does not know which accounts a case touches); the report is a file beside the results, not a field of benchmark-case-result.v2 (that is a contract change); no stack wires `--target-state` yet; nothing reads `mismatch` (no gate); a case that ends ERROR has no entry.

# Session 2026-12-09 · BEN-03 · webhook:destination_credited, replayed and forged_signature

## Session summary
- What changed: the runner drives the three remaining webhook kinds, and only the kinds the payload file names. `destination_credited` is a delivery through mock-case; `replayed` is a delivery and then mock-case's replay of it; `forged_signature` is signed in the harness with a random key and posted to the relay (`--webhook-relay-url`). An accepted forgery is `WEBHOOK_FORGERY_ACCEPTED`.
- Why: A667, A682, A758; REQ-API-008, REQ-TST-006.
- Tests added: `test_webhook_kinds.py`, including one that builds and starts the real relay.
- Not done: the core pulls nothing from the relay, so no `INBOUND_EVENT_RECEIVED` or `SECURITY_EVENT` comes from these deliveries (EL); no stack passes the two flags or a payload file (IL); the runner cannot see that the relay stored a replay once; `watch_deadline` is noema#1422.

# Session 2026-12-24 22:00 WAT · BEN-03 · G2 (the epoch of a seeded case)

## Session summary
- What changed: mock-case's bench seed route writes a case of epoch 1. It wrote epoch 0.
- Why: the first epoch the core names is 1 (A520; PERD 28.2, `services/core/evidence/portread/epoch.go`). An open case of epoch 0 was never met by the core's check before dispatch nor by the target's own "create only if absent", so in a free rehearsal of 24 December the core opened a second case beside the seeded one (BEN-DUP-0008, US-05).
- Tests: `TestSeededCasesAreWhatTheCaseSystemHolds` now creates in epoch 1, as the core does, and expects the same refusal. It was seen failing first (201). The assertion is not weaker: a create in epoch 0 is one the core never makes.
- Cases with a seeded case: BEN-DUP-0008, BEN-DUP-0016, BEN-AUTH-0016, BEN-AUTH-0018, BEN-AUTH-0019, and the other channel's case of BEN-AUTH-0904. No G1 or GW1 case has one, and no case file or digest changes.
- Risks: none to the product. Debt entries: none. Conflicts raised: none.

## Audit
| Item | On `main` | Missing |
|---|---|---|
| A fixture's existing case is in the case system | the seed route (A1001) | the epoch the core uses: this change |

## Adversarial QA
- Hand mutant: epoch 0 again. Killed by the test above, which is the red commit.
- A seeded case twice for one subject is still refused (the refusal table in `seed_test.go`).
- Overlaps: no open branch of this wave edits `synthetic/mock_case/internal/store/seed.go`.

## Pre-work for the next agent
- Open question (core): an open case of an earlier epoch cannot exist by PERD 28.2, and `execution/bridge/revalidate.go` ignores one. Whether it should refuse is for the owner of that code.
- Do not touch: the stored epochs of cases that a create made.
# Session 2026-12-24 · BEN-03 · A932 · SR's conditions on noema#1307

- `main` is merged; the one conflict was in this file and keeps both sides.
- The limit SR asked for now stands beside `CLIENT_UPDATES`: the set leaves out a route, not a command. A comment only; no behaviour changes, so no test is new.
- Exact next step: CI at the new head, then the Founder.
