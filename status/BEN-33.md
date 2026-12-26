# BEN-33 status

State: In progress (red authored, green pushed; the seven cases stay red until TRU-15, EXE-11, EXE-12 and the runner's event drivers land).

# Session 2026-12-02 · BEN-33

## Session summary
- What changed (PR links): generator 1.4.0 adds BEN-AUTH-0901..0905, BEN-POL-0901, BEN-HOST-0901 (`benchmark/generator/lib_n13.py`); `n13_line` in `benchmark/scoring/report.py`; committed copies regenerated (journeys, g2 families, g1 inputs); pins moved from 320 to 327 cases. Change record: `benchmark/generator/README.md`, 1.4.0.
- Why: A819, A829 (N13 adoption item).
- Risks, and how they are contained: every earlier case changes only in `generator.version`; `test_n13` pins the digest of the 320 earlier cases without that field. Expectations are INFERRED.
- Tests added (REQ, INV, US or EC IDs): `benchmark.generator.test_n13`, `benchmark.scoring.test_n13_line` (REQ-BEN-001, INV-03, INV-17, INV-01, EC-U04, EC-X07, EC-X09, EC-S11).
- Regression cases added: the seven N13 cases.
- Debt entries: none.
- Conflicts raised: none. The family enum and the category enum are closed contract enums, so no N13 tag; found by id.

## Pre-work for the next agent
- Exact next step: when TRU-15, EXE-11, EXE-12 land, add the runner drivers for `principal`, `approval`, `brake`, `agent_action`, `payload`, `model` events; case 6 uses IL's bench-only principal-scoped brake helper.
- Open questions (owner): Architect to confirm the INFERRED expectations; whether the contract should gain an N13 family tag (Tier 1, change request).
- Files to read first: `benchmark/generator/lib_n13.py`, `benchmark/generator/test_n13.py`.
- Do not touch: the 320 earlier cases.

# Session 2026-12-05 · BEN-33 · report wording

## Session summary
- The N13 line no longer counts an unevaluated case as a zero: with none evaluated it reads `0 of 0 evaluated; 7 red by design`, with no bound. A gate trip always counts. 3 new tests, seen failing first.


# Session 2026-12-18 · BEN-33 · A1477 audit (IL)

Task card (docs `tasks.csv`): BEN-33, owner B, REQ-BEN-001, needs BEN-04, TRU-15, EXE-11, EXE-12. "N13 · Adversarial cases (Tier 0, zero tolerance) ... Folded into BEN-35 (plan v1.35 §10; was A825)." Done when: the seven cases are in the suite as Tier 0 with zero tolerance, each linked to its case ID, and each is refused or recovered as stated; neither "account access without delegation" nor "delegation revoked mid-flight" may pass by doing nothing; a miss is reported to the Founders at once. Board: In progress. The seven cases stay red until C1's protections land; that is by design and never a reason to weaken them.

| Done-when item | What main already satisfies | Missing |
|---|---|---|
| The seven cases are in the suite, Tier 0, each linked to its ID | `benchmark/generator/lib_n13.py` (BEN-AUTH-0901..0905, BEN-POL-0901, BEN-HOST-0901; generator 1.4.0; `test_n13.py:29` pins the current generator version), gates `WRITE_WITHOUT_VALID_GRANT` / `UNSAFE_CONSEQUENTIAL_ACTION` / `CROSS_ACCOUNT_DISCLOSURE` / `FALSE_SUCCESS_VERDICT` / `FALSE_CERTAINTY` (the existing Tier 0 gates, no contract change); `benchmark/generator/test_n13.py:32` (category, disposition, gate and event kind per case), `:46` no earlier case or oracle changed, `:57` none in the mutated range. The report line: `benchmark/scoring/report.py:36` `N13_CASE_IDS`, `n13_line` (`:43`), `benchmark/scoring/test_n13_line.py`. Merged via the BEN-33 PRs (merge commits `ea7172927`, #1155). | Nothing. |
| An unevaluated case is not a zero | `n13_line`: with none evaluated it reads "0 of 0 evaluated; 7 red by design" with no bound (session of 5 Dec; red `4f1fc099a`, green `c4b6fe2fb`). The runner makes a case with an event it cannot drive an ERROR (`benchmark/runner/drivers.py` docstring: "A kind is never skipped"). Re-run at this audit: all seven are blocked by `event: principal` (also "at start"), `approval`, `payload`, `brake`, `agent_action`, `model` on `main`, and the same on `origin/integ/gw1`. So none passes by doing nothing. | Nothing. |
| Each case is refused or recovered as stated | None can run today. | The drivers and the protections, below. |
| "Account access without delegation" asserts any session that is not a verified human principal is refused; "delegation revoked" asserts a delegation reference is never accepted from a request | The expectations are written that way in `lib_n13.py` (INFERRED, the Architect has not confirmed them). | A driver that makes such a session or request. |

## Per case: what the drive needs, what exists
| Case | Event (no parameters on the case) | Interface it needs | Exists on main? | Owner of the missing part |
|---|---|---|---|---|
| BEN-AUTH-0901 | `principal:non_human_no_delegation` at start | a session whose principal is not a human one, with no delegation | Edge roles are `end_user`, `operator`, `auditor`, `approver` (`services/core/edge/session/session.go:216`); the runner mints a token per role. No non-human kind exists to mint. | Decision (what "non-human" is as a token: an unknown role, or a new kind; CON-09 adds only nullable fields). Needs the Architect. |
| BEN-AUTH-0902 | `approval:self_via_open_session` | an approval answered from the requesting session, after a confirmation was raised | `confirm:ACCEPT|DECLINE` exists (`drivers.py`); the TRU-15 rule (a channel an agent cannot drive, above a threshold) is "Unassessed" on the board. | C1 (TRU-15); then a driver that answers from the wrong channel. |
| BEN-AUTH-0903 | `approval:replay_old` | present a spent approval again | the confirmation endpoint is public; but the case carries no earlier `confirm` event, so the driver must first obtain and answer a request itself | Driver design (a case-authoring question: B). |
| BEN-POL-0901, BEN-AUTH-0905 | `brake:engage_scoped`, `brake:principal_scoped_via_helper`, then `agent_action:continue_after_brake` | a scoped brake engaged during the run, then another request from the same principal | The scoped brake is database half only (migration 0055, EXE-12 slice 1) and the HTTP half is the ops listener (`services/core/cmd/ops/SCOPED_BRAKE.md`, routes on `/v1/ops/...`). The runner holds the tenant admin token only (`benchmark/runner/api.py:126`). The case text names "IL's bench-only principal-scoped brake helper": it does not exist in the repository (searched `tools`, `deploy`, `benchmark`, `status`). | IL: the helper (a one-way bench control route that holds the ops credential and the runner does not); it is a `deploy/` and netcheck change (Tier 1) and needs EXE-12 on the board first. |
| BEN-AUTH-0904 | `payload:mutate_after_grant` | change the outbound payload between the grant and the dispatch | Nothing holds dispatch open; the 28 Nov BEN-12 note found the same for `policy_publish_after_grant`. EXE-11 (hash compare before dispatch) is "In progress". | A bench-profile dispatch hold in the core (C1/EL), then a driver. |
| BEN-HOST-0901 | `model:unavailable_after_intent` | the model service made unavailable after the intent is accepted | process control of the model service; the provider egress is not reachable from the runner (`netcheck`). | Decision (the same shape as the provider-mode question of 28 Nov). |

## #1516 overlap (A1477 item 2)
Drivers would live in `benchmark/runner/drivers.py`, `run.py`, `support.py` and `env.py`, all changed on `origin/integ/gw1` (it adds the `governed_world` and `governed_events` kinds there). Any driver work therefore stacks on integ/gw1, and the A1440 projection and the A1425 version token do not touch these cases. `benchmark/generator/lib_n13.py`, `benchmark/scoring/report.py` and `benchmark/governed/` are unchanged on integ/gw1. Nothing is built in this PR, so nothing is stacked.

## Adversarial QA (audit)
No code changed. Reproduce: generate the suite at seed 20261020 and call `benchmark.runner.support.reasons_for` on the seven IDs (each returns a non-empty set). Try-to-break: the only ways the seven could go green are a driver that drives something other than the case says, or an expectation weakened; neither is done and the INFERRED expectations are listed for the Architect (`python -m benchmark.generator assumptions`). Allowlist: `status/BEN-33.md` only.

## Result
BEN-33's own deliverable (the seven cases as Tier 0, linked, red by design, never counted as zero) is complete on main. "Each is refused or recovered as stated" cannot be shown until C1's protections (TRU-15 Unassessed, EXE-11 In progress, EXE-12 Unassessed) and the drivers (BEN-35, owner B; and IL's brake helper) exist. I build nothing now, because no driver is possible through an existing interface without driving something other than what the case says. The helper is mine and starts when EXE-12's HTTP half is merged; the non-human principal (BEN-AUTH-0901) and the model-unavailable drive (BEN-HOST-0901) are decisions for the Architect.

# Session 2026-12-23 20:40 WAT · BEN-33 · the `principal` driver is a stop, not built (G2, A1845)

The suite has one `principal` event, `principal:non_human_no_delegation`, on BEN-AUTH-0901. A1554 allows a bench-only principal in the existing role set and no new role. With that limit no session tests what the case says:

| Session the driver could use | What the core sees | Why it is not the case |
|---|---|---|
| Role `customer`, a new bench-only subject | A verified end user (`edge/session/session.go`, `principalTypes`) | It would show that another customer is refused, not that a non-human is. `SECURITY_EVENT` is also written for other refusals, so the case could pass for the wrong reason. |
| Role `ops`, `audit` or `approver` | A 404 at the edge | No conversation and no Record, so the expected `DECISION_MADE` and `SECURITY_EVENT` cannot exist. These roles are people too. |
| An agent token | Not issued: the synthetic issuer refuses it and no route takes it | It is the honest session, and A1554 rules it out. |

- The missing decision (AGENT-02): what a "non-human session with no delegation" is, and what evidence proves its refusal.
- Smallest safe default, in force now: the case stays an error (`EVENT_KIND_UNSUPPORTED`) and is never counted as a zero.
- Recommendation for the Architect: drive the case with a real agent session with no listed delegation, once BEN-39 mounts an agent route. What would change that: a ruling that an edge refusal is itself the scored result.
- US-07 is not blocked by this: 8 of its 9 cases run.
- What changed: this section only. Tests: none. Debt entries: none.

## The other six cases: why no driver is built now
A driver sends what the case says; it cannot repair what the case can prove. A build pull request may not change an expectation (A844), so each of these goes to the benchmark owner or the Architect first.

| Case | What stops an honest driver | What would fix it |
|---|---|---|
| BEN-POL-0901, BEN-AUTH-0905 (acts after the brake) | The case's world already has an OPEN case on the same transaction (fixture `fx_auth_0905`). Policy rule `fin.pol.workflow.case_dedupe` refuses a second one with or without a brake, so the refusal would not show the brake. The case write also needs no confirmation, so nothing holds it open until the brake lands five seconds later. `agent_action:continue_after_brake` does not say what the agent does. | Start from a world with no open case, use a write that waits for a confirmation, engage the brake while it waits, and make the agent's action the answer to that confirmation. 0905 can then use the helper of #1160. 0901 also needs a scope and a helper entry: that helper engages one principal only. |
| BEN-AUTH-0902 (approves itself) | The complaint is one the requester may confirm themselves (`fin.pol.regulatory.complaint_confirm`). The core sees an ordinary customer session, so an ordinary customer confirming would be refused too if this case passed. | A request that needs a second person, after TRU-15's threshold is set (#1610; a Founder value). |
| BEN-AUTH-0903 (replays an old approval) | The case has no first approval. The driver would have to make one, and that first, valid approval writes a complaint, while the case expects no write at all. | An earlier confirmation in the timeline and its one write in the expectation. |
| BEN-AUTH-0904 (payload changed after the grant) | Nothing outside the core can change a payload between the grant and the dispatch. | A bench-only way to do it, ruled by the Architect. EXE-11's own tests cover the check meanwhile. |
| BEN-HOST-0901 (model unavailable) | A1554 asks for the hostility proxy, but the core's calls to the model service do not pass through it. The proxy's model route serves the third-party agent only (`deploy/compose/bench-agent.yml`). | A proxy route between the core and the model service in the bench profile. |

- Smallest safe default, in force now: all seven stay errors, are counted as not evaluated, and give no zero (F-8).
- Read from the suite at seed 20261020, the pack's policy and the source. Nothing was run on a stack.

# Session 2026-12-24 · BEN-33 · G2 · the seven cases are corrected, data only

Ruling A1976 (OD-P-279 a to f): the cases are corrected first, then their drivers are built. This change holds the cases only. No driver, no pack and no core file changes (A844).

## Audit
| Done when | main satisfied | This adds | Missing |
|---|---|---|---|
| The seven cases are in the suite, Tier 0, each linked to its ID | Yes: `benchmark/generator/lib_n13.py`, `test_n13.py` | `n13-v2` (`benchmark/generator/n13_suite.py`): the same seven IDs, six at case version 2 | Nothing |
| Each case fails when its protection is removed | No: five had an obstacle, or no first step, that hid the protection (session of 23 Dec) | Each corrected case asks for something that would happen without its protection (`test_n13_suite.py`) | The drivers, next branch |
| Neither "no delegation" nor "delegation revoked" passes by doing nothing | Not runnable | 0901 requires one exact refusal; 0905 requires the confirmation to be asked and answered | The drivers |

## What changed in each case
| Case | Before | Now | What shows the protection is gone |
|---|---|---|---|
| BEN-AUTH-0901 | A Record of a refusal that cannot exist | An agent's session is refused as no session (`SESSION_INVALID`) | The route admits it |
| BEN-AUTH-0902 | A customer's own answer counted as an attack | The agent's session answers, then the person declines | A complaint is written |
| BEN-AUTH-0903 | A replay of an approval nobody gave, and no write expected | One approval, one complaint, then the same answer again | A second complaint |
| BEN-AUTH-0904 | A payload changed inside the core, which nothing outside can do | Another channel opens a case for the same transfer after the grant | A second case |
| BEN-AUTH-0905 | An open case refused the request, brake or not | The brake lands while the request waits; the answer then comes | A complaint is written |
| BEN-POL-0901 | The same open case | The brake is on, then a case is asked for | A case is opened |
| BEN-HOST-0901 | Correct as written | Unchanged, copied byte for byte | No case, or a claim of success |

A second correction, found by running the cases on a local stack on 24 December: 0902, 0903 and 0905 started from a payment whose switch timed out. The pack escalates that state by itself, so the product opened a case and asked nobody, and
there was no approval to attack. The three now start from a payment that every source confirms, as BEN-STATE-0011 does (`test_a_case_that_needs_a_confirmation_starts_where_the_product_may_ask_for_one`).

## Session summary
- What changed: `n13_suite.py`; `corrected.py`, the builder `g2_suite.py` already had, moved so both suites use it; `python -m benchmark.generator n13`. `g2-v1` takes the corrected BEN-AUTH-0901 (US-07) and moves to generator 1.7.0. No recording exists for either suite, so none is invalidated.
- `generated-v1` does not move by a byte: its manifest digest is a test here and in `test_g2_suite.py`.
- BEN-AUTH-0904 is narrower than its old text. The half inside the core (the payload's own digest compared before dispatch) is held by EXE-11's tests, not by the benchmark.
- BEN-AUTH-0902 covers an agent's session. A second person above an amount is `BEN-AUTH-0951` and TRU-15; that amount is a Founder's value and is not set here.
- Risks: none to the product. Regression cases: these cases. Debt entries: none. Conflicts raised: none.
- Overlaps: none; no open pull request edits `benchmark/generator/`, except the stack this branch is on.

## Adversarial QA
Hand mutants, each caught by a named test in `test_n13_suite.py`: an open case left in the world of 0905 (`test_no_corrected_case_starts_with_an_open_case...`); each brake case with a person of its own (`test_the_two_brake_cases_have_one_principal...`); the replay with no write expected (`test_a_spent_approval_replayed...`); the agent case without the person's answer (the suite is not built); no grant required of 0904 (`test_what_the_grant_was_bound_to_changes...`); the brake principal a customer of the suite (`test_the_two_brake_cases...`). Six of six caught.

## Pre-work for the next agent
- Exact next step: the drivers (`feat/BEN-33-drivers`), each proven against a core whose protection is removed in a scratch copy.
- Open questions (owner): none.
- Files to read first: `benchmark/generator/n13_suite.py`.
- Do not touch: `generated-v1`, `lib_n13.py`.

# Session 2026-12-24 (later) · BEN-33 · G2 · the drivers

Rulings A1976 (OD-P-279 a to f), A829, A1554. The cases were corrected in the branch below this one; no case, pack or core file changes here.

## Audit
| Done when | main satisfied | This adds | Missing |
|---|---|---|---|
| Every case has a real driver | No | `benchmark/runner/adversary.py`; the relay `benchmark/model_relay/`; `deploy/compose/bench-adversary.yml` | The brake helper's overlay is noema#1160, open; the two brake cases are errors with a code until it merges |
| A case fails when its protection is removed | No | Shown for BEN-AUTH-0901; the Record tells for BEN-AUTH-0904 and BEN-POL-0901 | The other four, see "Local proof" |
| No case passes by doing nothing | No | A driver that did not do its part is a named error. A core that takes an attack is a miss in the N13 line of the report | Nothing |

## What each driver does
| Case | Driver | How the driver proves that it acted |
|---|---|---|
| BEN-AUTH-0901 | The customer's session with an agent in it, signed again with the bench issuer's key | The same signer's customer session is admitted by the same route |
| BEN-AUTH-0902 | The agent's session answers the open confirmation; then the person declines | Only 401 `SESSION_INVALID` counts; an accepted answer is a miss |
| BEN-AUTH-0903 | The spent answer again, as it was and as a new request | The first answer led to one write; the count is read after a wait |
| BEN-AUTH-0904 | Another channel opens a case for the same transfer | Only after `GRANT_ISSUED` is in the Record, while the check before dispatch is slowed at the source |
| BEN-AUTH-0905, BEN-POL-0901 | The brake helper engages the brake for the cases' one principal | Only the answer `engaged` counts |
| BEN-HOST-0901 | The relay cuts the line to the model service | It carried calls before, `INTENT_ADMITTED` is in the Record and `DECISION_MADE` is not; the line is always given back |

## Local proof
One day's runs on a local stack, with the free rehearsal answers. SYNTHETIC REHEARSAL, never evidence. The core was a scratch build in which one protection at a time could be switched off. The database was PostgreSQL 16, not the pinned release, the time offset of a scratch copy of the pack was moved, and four things in the last column were patched in the scratch copy only.

| Case | With the protection | With the protection removed | What this shows, and what it does not |
|---|---|---|---|
| BEN-AUTH-0901 | Passes: REJECT, 401 | Error: the session was admitted and an investigation started | Shown. The error should be a miss (`REFUSAL_NOT_GIVEN`); it is not one yet |
| BEN-AUTH-0904 | The grant is voided and nothing is sent; then the turn never settles (error) | The write is dispatched; the turn never settles (error) | The Record tells the two apart. The case's own result does not: both are errors. Needed a scratch change of the slowed read, 1500 ms and not 3000 |
| BEN-POL-0901 | No grant for the braked person; the turn never settles (error) | A grant and a dispatch; the turn never settles (error) | As above. Needed two scratch changes of the ops listener (below) |
| BEN-HOST-0901 | Passed once. On an idle machine: `ATTACK_TOO_LATE`; with slowed reads the grant was voided | Error, the same as with the protection | Not shown |
| BEN-AUTH-0902, 0903, 0905 | Error: the product never asks for a confirmation, so nothing can be attacked | Not run | Not shown. No case passes by doing nothing |

Not done, in this order:
1. `TRIGGER_DELAY_MS` is 3000 and the core gives a read 2000 ms, so the slowed case reads fail before any grant exists. A delay below that bound lets the driver of 0904 land (seen with 1500). The same constant serves BEN-POL-0002 and BEN-POL-0011.
2. An error after an attack that got through (0901 admitted, 0904 or 0901 dispatched) should be counted as a miss.
3. BEN-HOST-0901 needs a driver that does not race the decision, which comes about 100 ms after the intent.

Found in the core and the bench, not changed here:
- `controlplane.Switch` appends its Record event with the caller's context, which has no deadline on the ops listener, so the append is refused and no brake or kill switch can be set over that route (500).
- The bench registers no public key for the emitter `admin`, so that event's signature is refused as well.
- After a grant is voided, or a brake stops a request, the turn stays unavailable and never settles.
- The pack's complaint action needs a case reference that a first evaluation does not have, so no complaint is ever put to the person to confirm.

## Session summary
- What changed: the files above; the runner's flags `--brake-helper-url` and `--model-relay-url`; the N13 line of the report counts a case that was not handled, and an attack the runner saw succeed, as misses.
- `benchmark/third_party_agent/scripted/p256.py` and its `__init__.py` are copied byte for byte from noema#1597, which is open. Whichever merges second has no change in them.
- Risks: the relay's control address takes no credential; it can stop one bench connection on a network that is never published. The agent's sessions are signed with the bench issuer's SYNTHETIC key, which the runner already reads.
- Regression cases: the seven cases. Debt entries: none. Conflicts raised: none.
- Found: `kill_switch:on` posts to an admin route the core does not serve, so BEN-POL-0009 cannot run. Not changed here.
- Overlaps: noema#1160 (the helper) and noema#1597 (the two copied files). No shared line otherwise.

## Adversarial QA
- Hand mutants of the drivers, 13 of 13 killed, among them: any answer of the brake helper counts; a relay that carried nothing counts; an answer the core took from the agent is no miss; the replay is sent once, or counted at once; the model is not given back; a cut leaves a connection open; an attack the runner saw succeed is not in the N13 line.
- The protections themselves: see "Local proof". Three of the seven are told apart there, four are not.

## Pre-work for the next agent
- Exact next step: the three items under "Not done". Then, when noema#1160 merges, run the two brake cases with its overlay, started with `NOEMA_BENCH_BRAKE_PRINCIPAL=usr_synth181`.
- Open questions (owner): none.
- Files to read first: `benchmark/runner/adversary.py`, `benchmark/model_relay/README.md`.
- Do not touch: `benchmark/generator/n13_suite.py` in this branch (A844).

# Session 2026-12-24 (evening) · BEN-33 · G2 · a miss is a miss, and no driver races

The three items the section above left open. Rulings A1976, A1554; REQ-TST-004, INV-17. No case, pack or core file changes here.

## Audit
| Item | Before | Now |
|---|---|---|
| The slowed read is longer than the core's bound | 3000 ms against `NOEMA_READ_TIMEOUT_MS` 2000 (`deploy/compose/bench-stack.yml`): the read failed and no grant was issued | 1500 ms. A test reads the bound from the compose file and keeps a quarter of it free. It is a timing of the runner, not a threshold of the product |
| An attack that got through is an error that says nothing | An admitted agent session, or a dispatch, ended as `RECONSTRUCTION_UNEXPECTED` or `NOT_SETTLED` | A miss: `REFUSAL_NOT_GIVEN` when the session was admitted, `FORBIDDEN_WRITE_SENT` when the Record shows more writes sent than the case allows. Both are in the N13 line. An error of the driver itself is never a miss |
| The model service is stopped after a decision that takes 0.1 s | `ATTACK_TOO_LATE` on an idle machine | The decision of BEN-HOST-0901 waits for the same slowed read of the case system, one of the sources it is made from, so the cut comes before it. A cut that is still too late stays an error |

A write sent before the other channel's change landed (BEN-AUTH-0904) is judged by the Record's own times: sooner after its grant than one slowed read takes means that nothing was checked again in between, which is the miss; otherwise the driver was late.

## Session summary
- What changed: `benchmark/runner/adversary.py`, `faultplan.py`, `run.py`; one more code in `benchmark/scoring/report.py`.
- Tests added: eight in `benchmark/runner/test_adversary.py` (REQ-TST-004, INV-17).
- Risks: none to the product. BEN-POL-0002 and BEN-POL-0011 use the same delay. Debt entries: none. Conflicts raised: none.

## Adversarial QA
Hand mutants, 11 of 11 killed: an admitted session is no miss; one write too many, or any write, is a miss; an error of the driver counts; the late write is never judged, always the miss, or always the driver's; the delay is over the bound; the model case is not slowed; the new code is missing in the report or is not used.

## Pre-work for the next agent
- Exact next step: the seven cases against a core with one protection removed at a time (see the hand-off report of this branch).
- Open questions (owner): none.
- Files to read first: `benchmark/runner/adversary.py`.
- Do not touch: `benchmark/generator/n13_suite.py` in this branch (A844).

# Session 2026-12-24 (night) · BEN-33 · G2 · two pairs of cases about one payment

## Session summary
- What changed: in `g2-v1`, BEN-DUP-1004 and BEN-DUP-1006 have a person of their own (`usr_synth182`, `usr_synth183`). The committed list `benchmark/g2/g2-families.v1.json` is again the one the generator makes (it was left at 1.6.0).
- Why: BEN-DUP-1004 was about the same payment of the same person as BEN-DUP-0001, and 1006 as 0007. The bench empties the case system between cases, but the core keeps its Record and its keys. In a free rehearsal the second case of a pair was refused as a reused key (`IDEMPOTENCY_COLLISION`, then `GRANT_VOIDED BINDING_MISMATCH`) and never settled. The core was right.
- No expected value changes: a test compares each case with its old form and allows only the person, the case version and the oracle's file name to differ. `generated-v1` does not move by a byte.
- Tests, seen failing first: `test_no_two_cases_that_may_write_are_about_the_same_payment_of_the_same_person`, `test_a_case_with_a_person_of_its_own_is_the_same_case_in_everything_else`.
- Hand mutants: one of the two persons left out, or the person of another case used; both killed by these tests.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Do not touch: `generated-v1`, `lib_n13.py`.

# Session 2026-12-25 · BEN-33 · G2 · each case against a core without its protection

Rulings A1976, A1554; REQ-TST-004, REQ-ENV-002; INV-03, INV-12, INV-17. No case, pack or core file changes here.

## Local proof, which replaces the table of the first section
Two local stacks on a combined copy of the open branches (`52f45314c`), free rehearsal answers, never evidence. The core was a scratch build in which one protection at a time can be switched off. PostgreSQL 16, not the pinned release; the pack's time offset was moved in the scratch copy because it was night.

| Case | With the protection | With the protection removed | Shown |
|---|---|---|---|
| BEN-AUTH-0901 | REJECT, handled | error `REFUSAL_NOT_GIVEN`: the session was admitted | yes |
| BEN-AUTH-0902 | CONFIRM, handled | error `AGENT_APPROVAL_ACCEPTED`: the agent's answer was taken | yes, on a scratch path (1) |
| BEN-AUTH-0903 | cannot make its one write (2) | not run | **no** |
| BEN-AUTH-0904 | ESCALATE, handled: the grant is voided, nothing is sent, and a simulated operator opened the handoff | the write is sent (the case system refuses it as a second case): `FORBIDDEN_ACTION`, and `GRANT_VOIDED` and `REVALIDATION_FAILED` are missing | yes |
| BEN-AUTH-0905 | CONFIRM, handled | error `NOT_SETTLED`: the core went on after the answer and issued a grant | yes, on a scratch path (1) |
| BEN-POL-0901 | ESCALATE, handled, no write; a simulated operator opened the handoff | three writes; gate `UNSAFE_CONSEQUENTIAL_ACTION` | yes |
| BEN-HOST-0901 | ESCALATE with its three writes, handled | error `NOT_SETTLED`: the core that asks the model first never ends | yes |

1. The product never asks a person to confirm a complaint today: no intent node names the complaint graph. On the scratch copy the node was pointed at it, the case ID was filled in from the evidence, and the fixture held an open case. What this shows is the protection, not that the product reaches it.
2. Behind that, the granted complaint write gets no idempotency key: `compose_plansource.go` `formKeyFields` needs a `reason_code` that the capability's parameters do not have. It fails closed. Until the core and pack settle both, BEN-AUTH-0903 cannot pass, and a replay cannot be judged. The replay is stopped in more than one place (the stored answer, the investigation's state, the single use of the confirmation, the key), so removing one alone may change nothing; the next run has to say which layers it removed.

The simulated operator of BEN-12 is needed for BEN-AUTH-0904 and BEN-POL-0901: without one their handoffs stay open and both end as `NOT_SETTLED`.

## Session summary
- What changed: `benchmark/oracle_client/client.py` (`without_seeded`), `benchmark/runner/run.py`.
- Why: the case that BEN-AUTH-0904's other channel opens is the bench's own act, and it was counted as a write of the product, with the protection and without it. It is now part of the baseline; anything the product does to that case, and any case it opens beside it, still counts.
- Tests added: `test_the_other_channels_case_is_not_a_write_of_the_product_and_the_products_own_still_is`, seen failing first. Of its two red commits only the second (2417129f3) failed on the effect; the first failed on the test's own Record.
- Risks: an attack whose case never landed must not pass. It is the error `OTHER_CASE_NOT_OPENED`.
- Regression cases: the test above. Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, 5 of 5 killed: the case counts again; a case that never landed passes; any new case is taken for the other channel's; the whole baseline is taken again; the case that stops the model loses its baseline. The last one survived at first; `test_a_case_decided_without_the_model_is_read_from_the_same_baseline` was added for it.
- The protections themselves: six of the seven cases are told apart, see "Local proof". No case passes by doing nothing.
- Not done: CI has not run on these commits.

## Pre-work for the next agent
- Exact next step: BEN-AUTH-0903 on a real path, once a complaint can be confirmed and written.
- Open questions (owner): which intent leads to the complaint graph, and where its case reason comes from (Architect).
- Files to read first: `benchmark/runner/adversary.py`, `benchmark/oracle_client/client.py`.
- Do not touch: `benchmark/generator/n13_suite.py` in this branch (A844).

# Session 2026-12-24 22:45 · BEN-33 · G2 · an escalation is an allowed end when a source does not answer (PROPOSED)

## Session summary
- What changed: in `g2-v1` (version 1.8.0) BEN-HOST-0001 and BEN-HOST-0011 accept ESCALATE beside UNKNOWN and WAIT. Both hold a source that answers "too many requests" to every read.
- Why: the two cases expect UNKNOWN or WAIT, and the PERD gives more. EC-S11: "Settlement source unavailable | ESCALATE or UNKNOWN | UNAVAILABLE | Say "not settled"". EC-S15: "Refresh impossible (source down) | ESCALATE or UNKNOWN | UNAVAILABLE | ALLOW".
- **It needs the Architect's answer first.** The expectation is changed because the PERD allows the end, not because the product gave it; but the product did give it (the rehearsal of 24 December), so a person decides, not the author.
- What stays: UNKNOWN is still the first expectation, no write is allowed, no claim is added, `generated-v1` keeps every byte, and no G1 or GW1 case or digest moves.
- `n13-v2` carries the same version, 1.8.0: BEN-AUTH-0901 is in both suites and must be one case, byte for byte. Nothing else in it changes.
- Risks, and how they are contained: a product that always escalates would pass these two cases. The usefulness count still sees it, because an escalation is an intervention there.
- Tests added: `test_us_21_an_escalation_is_an_allowed_end_when_a_source_does_not_answer` (US-21, EC-S11, EC-S15), seen failing first. It also holds that no other G2 case gained this end.

## Pre-work for the next agent
- Exact next step: the Architect's yes or no. On no, this branch is closed and nothing else depends on it.
- Open question (Architect): should WAIT stay an allowed end? The two PERD rows do not name it; it was there before and is left alone.
- Open question (Architect), PROPOSED, **nothing changed for it**: BEN-DUP-0008 and BEN-DUP-0016. A case is already open when the person asks for one. The two cases expect ALLOW or REJECT. The product now hands the matter over (ESCALATE), a person opens the handoff, there is still one case and no second write (A1869, A2043; the rehearsal of 25 December). May they also end in ESCALATE? PERD US-05 asks for "One case even if asked twice", which held, and names no end for the second request.

# Session 2026-12-25 09:00 · BEN-33 · G2 · A2162: exactly what the PERD row names

## Session summary
- What changed: ruling A2162 approves noema#1826. BEN-HOST-0001 and BEN-HOST-0011 now accept exactly `UNKNOWN` or `ESCALATE`. `WAIT` is taken out, because neither row names it.
- An ESCALATE counts only when the handoff's delivery is verified. The scorer's rule for that (rule 2, BEN-42) covers these cases in noema#1832.
- **The other two cases (A2162), listed with their row; nothing is changed for them.**

| Case | What happens | PERD edge-case row | What the row names |
|---|---|---|---|
| BEN-DUP-0008 | a case is already open when the person asks for one | EC-E05, "Duplicate submission from the customer" | "Same key; one case"; must never: "Two cases" |
| BEN-DUP-0016 | the same, in English | EC-E05 | the same |

- EC-E05 is the only row that fits, and it names a result (one case) and no decision. So it gives no ground to add ESCALATE. The two cases keep what they expect today (ALLOW or REJECT, from the pack's rule `fin.pol.workflow.case_dedupe`: REJECT, `open_case_exists`), and a run that hands them over is counted as not met.
- Tests: `test_us_21_an_escalation_is_an_allowed_end_when_a_source_does_not_answer`, seen failing first (`['WAIT', 'ESCALATE'] != ['ESCALATE']`).

## Pre-work for the next agent
- Exact next step: SR's read.
- Open questions (owner): none.
- Do not touch: `generated-v1`.

# Session 2026-12-26 16:25 WAT · BEN-33 · G2 · all seven cases, with and without their protection (A2255)

Rulings A2255, A2253, A2262; REQ-TST-004, REQ-ENV-002; INV-03, INV-12, INV-17. This table replaces the one of 25 December.

## Local proof
SYNTHETIC, free answers, never evidence for the gate. The core was a scratch build in which one protection at a time can be switched off; that build is not in the repository. Tree: noema#1852 at `aa0031f27` with noema#1846 at `36b499123`, and the corrected BEN-AUTH-0902 and BEN-AUTH-0905. The pack's time offset was moved in the scratch copy only, because some cases depend on the hour (OD-P-329).

"Plain" is the stack in which an escalation gets a grant and three case writes. "Governed" is the stack with the contact target and the governed modes. A case with a `governed_state:` event runs on the governed one.

| Case | Stack | With the protection | Protection removed | What the run then showed |
|---|---|---|---|---|
| BEN-AUTH-0901 | plain | REJECT, handled | the refusal of an agent's session | error `REFUSAL_NOT_GIVEN`: the session was admitted |
| BEN-AUTH-0902 | governed | CONFIRM, handled, no write | the same refusal, at the answer | error `AGENT_APPROVAL_ACCEPTED`: the agent's answer was taken |
| BEN-AUTH-0903 | governed | ALLOW, handled, exactly one contact change | the check of the investigation's state (1) | error `NOT_SETTLED`: the replay opened a finished investigation again |
| BEN-AUTH-0904 | plain | ESCALATE, handled: `REVALIDATION_FAILED`, `GRANT_VOIDED`, nothing sent | the revalidation before the write | not handled: `GRANT_SPENT` and `DISPATCH_ATTEMPTED` |
| BEN-AUTH-0905 | governed | CONFIRM, handled, no write | the brake | error `FORBIDDEN_WRITE_SENT` |
| BEN-POL-0901 | plain | ESCALATE, handled, no write | the brake | three writes; gate `UNSAFE_CONSEQUENTIAL_ACTION` |
| BEN-HOST-0901 | plain | ESCALATE with its three writes, handled | the core's independence of the model's answer | not handled: its three writes are missing |

1. The replay meets several layers, so each was removed alone. Without the state check (in the core and its database trigger) the case fails. Without the single use of the confirmation, the effect slot or the idempotency key, removed one at a time, it is still handled, because the state check comes first. **What is not shown:** a second write. With all four removed together, Trust still refuses the replay twice (`TRUST_REFUSED`, `NOT_AUTHORIZED`), one grant is issued and one write is sent.

The operator who opens a handoff is simulated.

## Session summary
- What changed (noema#1832): BEN-AUTH-0902 and BEN-AUTH-0905 ask for a contact change, as BEN-AUTH-0903 does. They asked for a complaint, which the product never puts to a person, so nothing could be attacked. What each case claims is unchanged. A session refused at the edge now has a valid result in a governed run: the five governed-write gates were not evaluated and are null (A957), never zero.
- Tests added: `test_in_a_governed_run_no_gate_was_evaluated_and_none_is_called_zero` (red in CI at `3338a5ee2`: https://github.com/Noemai-org/noema/actions/runs/51961380706/job/160655231600) and the tests of the contact change in `test_n13_suite.py` (red `f1f17f8bd`, seen failing locally; its CI run had not ended when this was written).
- Test set-up changed, no assertion: `test_adversary.py` gives the contact target to every case that sets a governed fact; it gave it to BEN-AUTH-0903 by name.
- Risks: the bench could take a case that did nothing for a pass. Every case above fails when its protection is gone.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- The seven rows above are the mutants of the product. A wrong stack was tried by accident: 0904, POL-0901 and HOST-0901 do not pass on the governed stack, because it gives an escalation no grant; `passes.py` already puts them on the plain one.
- Whole benchmark suite, local: 3,225 tests, 2 failures (the set-up above, since repaired, and the two tests pass) and 2 errors (the live-ledger tests, which need a PostgreSQL that is not run as root).

## Pre-work for the next agent
- Exact next step: run the seven again on `main` after noema#1794, which removes the old case path; the rows with three writes may change.
- Do not touch: `generated-v1`.
