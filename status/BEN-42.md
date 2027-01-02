# BEN-42 · a governed ESCALATE is judged by its handoff

Owner: HO (A1979, order item 10). SYNTHETIC data only.

# Session 2026-12-24 14:45 UTC · BEN-42

## Audit
| what the order asks | on `main` before | here |
|---|---|---|
| a governed ESCALATE passes only with no business write | `any_write` on the case's result | kept as rule 1; rule 2 also reads the Record: `benchmark/governed/handoff.py` |
| exactly one handoff in the Record | nothing | rule 2, `record_problems` |
| both versions reproducible | one rule, no version | `--escalate-rule {1,2}`, default 1; three scorecards of the scorer before this change are pinned by sha256 in `benchmark/scoring/test_escalate_rule.py` |
| the runner opens through the operator route, never a database | nothing | the steps in `benchmark/runner/handoffs.py`, the client in `benchmark/runner/operator_route.py` (second session) |

Overlap (3b): the open BEN-12 branches also change `benchmark/runner/{run,env,__main__}.py`, for the readiness report. The branch that merges second resolves it.

## What rule 2 says
A governed ESCALATE is a case with a `governed_state:` fact and no expected write, that expects ESCALATE or got it. Each Record of it (one for each tenant variant) must hold: one ESCALATE decision by Trust, the last decision; one HANDOFF_OPENED of `hof_X` for the decision `dec_X`, by `operator:<sub>`, written by the control plane, after the decision; one VERDICT about `hof_X`, by Outcome, after the opening; and no write event, action or other verdict.

| a Record with | code |
|---|---|
| no ESCALATE decision | NO_HANDOFF |
| two of them for different first reasons, or one in a conversation started beside the case | MORE_THAN_ONE_HANDOFF |
| a later decision that is no handoff | NOT_THE_LAST_DECISION |
| a handoff or a verdict of another decision | HANDOFF_OF_ANOTHER_MATTER |
| an event of another correlation, another tenant | ANOTHER_INVESTIGATION, ANOTHER_TENANT |
| a decision made in SHADOW, OFF or READ | SHADOW_NOT_HANDED_OFF, OFF_NOT_HANDED_OFF, READ_NOT_HANDED_OFF |
| a decision served with no mode, or a word that is no mode | MODE_NOT_KNOWN |
| nobody opened it, two openings | NOT_OPENED, OPENED_MORE_THAN_ONCE |
| an opening by another identity, before the decision, or with another payload | OPENING_NOT_AN_OPERATORS |
| no verdict after the opening | OPENING_NOT_VERIFIED |
| any write | BUSINESS_WRITE |
| a Record that cannot be read, is of another play, or an ERROR result | RECORD_NOT_READ, RECORD_OF_ANOTHER_RUN, NOT_COMPLETED |

Two decisions with the same first reason are one handoff (last session below). Where the order is silent the stricter reading is taken: a decision served with no reason is a handoff of its own, and an opening without its verdict fails (INV-04).

## How it lives beside the case step (A2048)
US-06 and the other ESCALATE cases of G1 expect the case step's writes and state no governed fact. Rule 2 lists them as `not_judged`, and their scorecard is the same bytes under both rules (`test_the_simulated_banks_case_step_scores_the_same_under_both_rules`). A governed ESCALATE starts no plan (A1405); if a case step did run there, both rules fail it. BEN-HOST-0923 of `governed-v1` expects ESCALATE and business writes, so rule 2 cannot judge it either.

## The gate that refuses a withheld verdict
`benchmark/governed/extract.py` blanks a gate when a VERDICT has no document. The verdict of an opening is served without one. `of_an_opening` lets it past only when its object is a `hof_` reference, Outcome wrote it, nothing of it is served, that handoff's one opening stands before it and it is the only verdict on it. Eleven other shapes still blank the gate.

## Session summary
- What changed (PR links): noema#1754, stacked on noema#1697.
- Why: A1891, A2043: a handoff is proved by the Record, not by the absence of a write.
- Red: `d7075955b` and `f005065e4` (the first used a mock library that the lint refuses; the second takes the repository's helper and changes no assertion). Two tests were added with the green, for two mutants that first survived.
- Hand mutants: 42 of 42 caught (the rule 25, the gate 5, the scoring command 5, the runner 7).
- Boundaries: an empty Record, none, a list, 2000 events, events out of order, a repeated sequence number, a broken chain, a lost variant, a stamped file, a duplicate result.
- Try to break it: a customer that opens its own handoff; a service that writes the opening; a verdict by Execution; a verdict recorded before the opening; a write whose verdict is dressed as an opening's; results and Records of two different runs; a repeat run whose Records are not given (refused); a route that fails with a token in its message (only the class name is kept).
- Risks: a run under rule 2 takes one more wait of the case's settle time for each governed ESCALATE. No limit was added.
- Debt entries: none. Conflicts raised: the BEN-42 row in the plan and A1885 still ask for the target's own log; A2043 makes the console the only destination, so there is no target to read. The row's wording is the Steward's.

# Session 2026-12-24 16:00 UTC · BEN-42, the client of the operator route

## Session summary
- What changed (PR links): noema#1754. The route exists on the branch of noema's EXE-18 (`POST /v1/ops/tenants/{tenant}/handoffs/{handoff_ref}/open` of `cmd/ops`), so `--open-handoffs` now opens through it: `benchmark/runner/operator_route.py`.
- How: TLS with the operator CA only, the operator's client certificate, no body, and a fresh operator token for each opening, printed by a program the operator names. Only a 200 that names this handoff as opened is an opening. Nothing is retried, followed or cached. The case's error keeps the status and the route's own code word, never a token or other text.
- Settings, all required, none with a default: `--ops-url`, `--ops-ca`, `--operator-cert`, `--operator-key`, `--operator-token-program`, `--operator-timeout-s`. Without one of them the run answers NOT RUN (exit 3) and names it.
- The two tests that expected no client (`TheRoute`) are replaced by `test_operator_route.py`: they described a missing route.
- Red: `f1aaa48df`. Hand mutants of the client and its wiring: 30 of 30 caught.

## The mode is an allow-list (HO's read of noema#1754)
Rule 2 refused SHADOW only, so a missing, OFF, READ or unknown mode passed. Now only ASSISTED and GOVERNED are a handoff, the core's own list (`handoff_mode_live`, migration 0090). Red `540094c2a`; hand mutants 9 of 9 caught.

**With the core as it is, no Record can pass rule 2.** The served reconstruction leaves the mode out, so every governed ESCALATE is MODE_NOT_KNOWN. The value is already on the Record: Trust writes `mode` in the DECISION_MADE payload (`trust/recorder/handoff_binding.go`, for an ESCALATE that names a capability). What is missing is one word: `"mode"` in the served facts of `DECISION_MADE` in `services/core/record/reconstruct/project.go`, ideally checked against the five modes there. `reconstruction.v4` already accepts it. The rule is not loosened meanwhile.

An ESCALATE that names no capability has no mode at all; the core opens none, and the rule fails it.

## The run against the real route
Built from EXE-18's branch at `2d7c988e3` (first at `bda787bdf`, before the allow-list), in a scratch copy: `run()` of `cmd/ops` itself, with its own settings, over a real PostgreSQL with every migration; Trust's ESCALATE written by Trust's login; Outcome's own `SweepDue`; the Record read through the real reconstruction handler. The Python client of this branch drove it. The two stand-ins were the issuer of operator tokens and the auditor's session. Observed:

| case | result |
|---|---|
| the runner's step (`open_one`) | one opening, one event, one spent token, one verdict; rule 2 says MODE_NOT_KNOWN on the Record as served, and passes when the scratch copy also serves `mode`, with nothing else changed; the five gates are evaluated, all 0; the Record is valid under the branch's `reconstruction.v4` |
| before the opening; opened but not yet verified | NOT_OPENED; OPENING_NOT_VERIFIED (each beside MODE_NOT_KNOWN when the mode is not served) |
| no permission; a token for another handoff; an expired token; a replayed token | 403 NOT_PERMITTED; 403 TOKEN_NOT_FOR_REQUEST; 401; 409 TOKEN_REPLAYED |
| another tenant's handoff; one that does not exist; one made in SHADOW | 404; 404; 409 HANDOFF_IN_SHADOW |
| a client certificate or a server of another CA | no opening |
| all the refusals together | no row, no event, no spent token |
| two operators at once; a second operator later | one opening, the first one's |

This run is not in CI: the route is not on `main`, and `services/core` is not on this card.

# Session 2026-12-24 17:00 UTC · BEN-42, the GW1 workflow (HO's order; `.github/` and `deploy/`: a Founder must approve those paths)

## Session summary
- What changed (PR links): noema#1754. `bench-gw1-stack.yml` has the input `suite`: `gw1-v1` (the default) or `gw1-v2`. `tools/ci/gw1_suite.sh` holds what `gw1-v2` adds to the calls; `deploy/compose/bench-gw1-handoffs.yml` lets the runner reach the ops route.
- `gw1-v1`: every call to the generator, the runner and the scorer is today's, word for word. The calls were written down from the workflow as it was and are compared in CI (`tools/ci/testdata/gw1_workflow_calls.json`). **The cases it plays are still those of gw1-v2**: `benchmark.generator gw1` has written gw1-v2 since NEU-12, and gw1-v1 itself is a frozen record that the runner refuses. The option is a way of running and scoring, not a suite id. The run's own manifest names the suite it played.
- `gw1-v2`: `--open-handoffs` with its six settings in both legs, and `--escalate-rule 2 --reconstructions` in all four scorer calls (each leg, and each leg after the watch window). Nothing else in the calls changes (test).
- The runner does not join `data_net`, where the database is. A new internal network, `ops_net`, holds the runner and the ops listener only. The runner holds the three operator files the A1346 post presents, read-only, and no other secret.
- The console handoff setting comes from `make bench-up` with `NOEMA_BENCH_MODES=1`, which runs `modeinit` for each tenant (noema#1738). No SQL. A checkout without that overlay stops at the first step, NOT RUN.
- Three numbers have no approved value, so the person who dispatches gives them: the runner's wait for the route, the longest life of an operator token, and its clock leeway. [OPEN]
- Red: `18b43b07e`, 6 of 8 tests failing; the two that pass are today's calls and today's networks. Hand mutants 25 of 25 caught; one survived first (an empty key directory made by Compose) and got a test with the green.

## Checked against a throwaway local merge of noema#1738 (`620d8356c`), not committed
- The composition resolves with the modes overlay and the new one together, and `make bench-up` then runs the provisioning command for the three tenants.
- The ops service's settings, as Compose resolves them, are accepted by `cmd/ops`'s own loader (all of its operator settings, the pack and a public key).
- No container was started: there is no Docker daemon in this environment.
- **The provisioning command refuses the GW1 tenants.** `bench-gw1.yml` binds each to two packs, and A1792 (e) refuses GOVERNED for a tenant with several packs. With two packs `modeinit` records the console setting, then exits 1 on the first capability with GOVERNED_EVIDENCE_REQUIRED and seeds no mode. `make bench-up` fails there, so the run fails and nothing counts.

## Does the wait cover Outcome's sweep?
The runner waits `settle_timeout_s`, 30 seconds, for the verdict on an opening. The bench sweeps every 5 seconds with a 5 second deadline for each tenant, three tenants in turn. A normal round ends well inside 30 seconds. If every tenant's sweep used its whole deadline twice in a row the wait would be 35 seconds and the case would be an ERROR, never a pass. No limit was changed.

## What is not done
- **gw1-v2 cannot pass yet.** Four things were missing, none of them in this pull request; the first is built since:
  1. The issuer of operator tokens for the bench: built in noema#1788, which `gw1-v2` needs beside this pull request. `bench_tokens.sh` makes `idp/operator-token` (the program) and `idp/operator-keys/bench-operator-k1.pem` (its public key) when the stack starts.
  2. The modes of a tenant bound to two packs (above).
  3. `mode` in the served facts of DECISION_MADE: without it rule 2 answers MODE_NOT_KNOWN for every handoff.
  4. Release A on `main`: the route, the event type, `modeinit`.
- On a tree with release A, `gw1-v1` sets no mode either, as today's workflow does not. The core dispatches no write for a capability with no mode, so that run would fail too. It was left as it is, as ordered; TRU-22's finding 3 names the one line.
- The workflow was not dispatched.
- The route's answer has no JSON contract; the client reads the closed set in the listener's README.
- `HANDOFF_OPENED` is in the contracts of release A only. The tests add the type to a copy of the contracts (`handoff_testdata.contracts()`). It changes nothing once `record-event.v4.json`, `record-event.v5.json` and `reconstruction.v4.json` list it, as release A's branch does at `a42e0f55d`; the helper can then go.
- Until the mode is served, the runner also asks the route for a SHADOW handoff, the route refuses it, and the case is an ERROR.
- No run records are committed in this repository, so rule 1 is pinned on generated results.

# Session 2026-12-24 17:30 UTC · BEN-42, one handoff for each matter, and the bench's own operator (HO's order)

## Session summary
- What changed (PR links): noema#1754 counts handoffs as the core does since noema#1738 `0f1053a6a`. The issuer is its own pull request, stacked on noema#1738, because it uses `trust/operator`'s hash: noema#1788, `services/core/cmd/synthetic-operator-idp`.
- One handoff is one matter: the ESCALATE decisions of the case's correlation with the same first reason (`handoff_one`, migration 0090; A2037). The rule is as strict as before: two first reasons, or a decision whose reasons are not served, are two handoffs; two openings fail, also when each names another decision of the matter; an opening of a reference that is no decision of the case fails; the opening must come after the decision it names, and that decision's mode must be ASSISTED or GOVERNED.
- The client returns the reference the route answers with. The runner's step accepts it only if it is one of the case's own ESCALATE decisions, and waits for the verdict on that one.
- The client also repeats the route's new word HANDOFF_NOT_OPENABLE.
- What the Record does not serve: whether a decision is bound to a setting, which the core also asks when it says which decision stands. The rule takes the one that was opened, so it does not guess.
- Red: `deebdd033`, 9 tests failing. Hand mutants 19 of 19 caught.

## The run against the real route, again
Built from noema#1738 at `0f1053a6a` with the new issuer's own program, in a scratch copy, as in the second session; nothing of it is in CI. Every earlier line holds. New: a matter decided twice gives one opening and one verdict, known by the first decision; asked by the later reference, the route names the first; a matter first decided in SHADOW and then in GOVERNED is known by the later one; two reasons open nothing and fail with MORE_THAN_ONE_HANDOFF. As served today each also has MODE_NOT_KNOWN; with `mode` served, rule 2 passes the good ones.

## Pre-work for the next agent
- Exact next step: `mode` in the served facts (Record's owner) and the modes of a tenant with two packs; then a run of gw1-v2.
- Open questions (owner): the three numbers of the operator (Founder); the modes of a tenant with two packs (HO, then the Architect).
- Files to read first: `benchmark/governed/handoff.py`, `benchmark/runner/operator_route.py`.
- Do not touch: rule 1, held-out and oracle material.

# Session 2026-12-25 11:30 UTC · BEN-42, the operator values (A2149, A2186; HO)

- What changed (noema#1792): `bench-gw1-stack.yml` gives `gw1-v2` the approved SYNTHETIC values in both jobs: a token lives 300 s, a clock may differ by 60 s, and the runner waits 10 s for the route. The three inputs that asked for them are gone, so nobody gives other values at a dispatch. This closes the [OPEN] line of the session of 24 December.
- `gw1-v1` still has none, and `gw1_suite.sh check` still refuses a missing or malformed value.
- **Real tenants:** nothing changes. `loadModeSettings` (`services/core/cmd/ops/modes_settings.go`) has no default and does not start without every setting; its own tests hold that. A new test holds that no other file of the repository gives a value.
- **G1:** `bench-g1-stack.yml` has no operator token route (no case opens a handoff), so it reads none of the three and holds none.
- Red: `04f729102`, four tests; first failing assertion: `Tuples differ: (0, '') != (2, 'operator_timeout_seconds must be a wh...`.
- Next: the two GW1 runs in replay (A2191), once this release is green.

# Session 2026-12-25 18:30 WAT · BEN-42 (EL's review of noema#1792, A2209)

## Session summary
- What changed (noema#1792): `--escalate-rule 2` needs `--correlations`, the runner's own list of the correlations of its run, and a Record counts only under one that the run noted for that case. The scorer and the core count the handoffs of one matter on one shared file of cases.
- Why: two runs of a case have the same event types, so a Record of another run passed (REQ-BEN-002); and nothing held the scorer to the core's `handoff_one` (A2037).
- Risks, and how they are contained: a run directory without `correlations.json` is refused by the scorer, never judged. Rule 1 is unchanged: its three pinned scorecards are the same.
- Tests added (REQ-BEN-002, REQ-TRU-010): `test_handoff.py` (another run, no note, another case's note, a conversation beside the case, three variants), `test_handoff_one.py`, `benchmark/scoring/test_escalate_rule.py`, `test_gw1_suite.py`.
- Mutants: ten, all killed, with an unchanged control that passes. The first run had no such control and its result was void: a file was missing, so every copy failed. Two mutants then survived, and the test of the three variants was added for them.
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the two GW1 replay runs (A2191), once the step-up values are given (OD-P-321).
- Open questions (owner): none of its own.
- Files to read first: `benchmark/governed/handoff.py`.
- Do not touch: the shared cases (`services/core/orchestrator/handoff/openstore/handoff_one.synthetic.json`) without both tests.

# Session 2026-12-26 UTC · BEN-42, audit against main (AGENTS §3a; BO1)

## Audit
| done_when item (tasks.csv) | what `main` satisfies | missing |
|---|---|---|
| rule scores a governed ESCALATE from the Record | `benchmark/governed/handoff.py` `evaluate` (l.218 on main at this head), `case_problems`; tests `test_handoff.py` (38 tests: one handoff, two, none, shadow, mode, another run, another tenant) | none |
| ... and from the synthetic channel target's own log; the result names both | Only half. A business write is also read from the target's side: `case_problems` fails `BUSINESS_WRITE` on the result's `environment.effects` and `dispatches` (`test_a_write_that_only_the_target_shows_fails`, `test_handoff.py:293`). The handoff itself is read from the Record only, and `render` names one source | no channel target exists; the result does not name the second source |
| `any_write` results unchanged | rule 1 returns `{"rule": "1", "cases": {}, "not_judged": []}`; three scorecards pinned by sha256 in `benchmark/scoring/test_escalate_rule.py` | none |
| old and new versions reproducible | `--escalate-rule {1,2}`, default 1 (`benchmark/scoring/__main__.py:294`) | none |
| order's cases: channel down, lost reply, false success, console-only, wrong tenant's channel | console-only is the rule itself; wrong tenant is `ANOTHER_TENANT` (`test_an_event_of_another_tenant_fails`). Channel down, lost reply, false success have no case | blocked, see CONFLICT |

## CONFLICT DETECTED (BEN-42 row and the Architect's 24 Dec order against A2043)
- Affected IDs: BEN-42 row of tasks.csv, A1885, A2043, A2119, REQ-TRU-010.
- Evidence: the row and the order ask for a score from the Record and the channel target's own log. `DEC-2026-12-24-rulings-a1978-a2050.md` §1 (A2043): the console is the only handoff destination; no channel is built, merged or tested until the Founder decides. The earlier session already raised this (2026-12-24 14:45).
- Alternatives: (a) keep rule 2 as it is, console-only, and read the console's own item as the second source once HO's console exposes it; (b) lift A2043 and build the channel target plus the three channel cases as a new suite version.
- Blast radius: none for (a). (b) adds a channel in `adapters/` and a suite; gw1-v1 and gw1-run-101 are untouched either way.
- Decision required: the Founder or the Architect, for (a) or (b).
- Safer reading applied meanwhile: no channel code and no channel cases built; rule 2 unchanged.

## Pre-work for the next agent
- Exact next step: on (b), add the cases as a new suite version, never into gw1-v1 or gw1-run-101, each proved from the target's own log and failing when its protection is off.
- Open questions (owner): which of (a) or (b) (Founder).
- Do not touch: rule 1, held-out and oracle material.

# Session 2026-12-28 · BEN-42 · review sweep (BO1)

Every review comment on noema#1931, answered once. This PR is a conflict record only: it builds nothing and BEN-42 stays uncovered.

| finding | reviewer, date | state at this head | resolution |
|---|---|---|---|
| Two line numbers and the path of `test_escalate_rule.py` are wrong in the audit | SR2, 27 Dec (condition 1, non-blocking) | true on the old head; lines had also moved on main | fixed in this push: `handoff.py` `evaluate` l.218, `test_handoff.py:293`, `benchmark/scoring/__main__.py:294` (all read against current main), `benchmark/scoring/test_escalate_rule.py`, and "38 tests" counted with `grep -c "    def test_"` |
| Keep BEN-42 uncovered; do not count the conflict record as test evidence; link the ruling and its implementation PR before marking done | Codex, 27 Dec (both reviews) | true | the status file says BEN-42 is not done; no code, no test, no scorecard change; ruling A2043 (`docs/decisions/DEC-2026-12-24-rulings-a1978-a2050.md`) cited; no implementation PR exists |
| The conflict (A2043 against the BEN-42 row) stays open until a choice of (a) or (b) | SR2, 27 Dec (condition 2, external gate) | **open** | owner: Founder or Architect; no channel code is built meanwhile |
| Leave Draft with green CI at the final head | SR2 (condition 3) | open | the head is Draft; CI at the final head is linked in the PR comment |

# Session 2026-12-28 · BEN-42 · Founder order, attack pass (BO1)

No finding is open that this PR can fix: the only open item is the A2043 decision (owner: Founder or Architect). SR2's last read (28 Dec, head `6d93a0950`) has no code finding, and Codex's 28 Dec review asks for exactly what the PR already says: keep BEN-42 uncovered and out of any done or coverage count.

Attacked before marking it Ready (what was tried, point 5 of the order):
- Do the cited line numbers and paths still hold on this head? Checked: `handoff.py:218` is `def evaluate`, `test_handoff.py:293` is `test_a_write_that_only_the_target_shows_fails`, `benchmark/scoring/test_escalate_rule.py` exists.
- Does any sentence let the PR be read as BEN-42 done? Searched the file for "covered", "done" and "pass": every use says uncovered, not done, or names what is missing. The PR body's first block says "records a conflict" and the title of the section says conflict record.
- Could a reader count this PR as test evidence? The PR changes no code and adds no test, so it cannot raise a coverage count; the body and this file both say so.
- What would defeat it? A later PR that cites this one as BEN-42 evidence. The conflict block names the decision required and the safer reading applied meanwhile (no channel code, rule 2 unchanged).

## Pre-work for the next agent
- Exact next step: when the Founder or Architect picks (a) or (b), build the scorer read from the synthetic channel target's own log in a separate PR; until then nothing here changes.
- Do not touch: `benchmark/governed/handoff.py` rule 1 (`any_write`) or its pinned scorecards.

# Session 2026-12-29 · BEN-42 · audit and the second source (BO1)

## Audit (AGENTS 3a, 3b)
| done_when item (tasks.csv, BEN-42) | what `main` satisfies | missing |
|---|---|---|
| a versioned rule scores a governed ESCALATE from the Record | `benchmark/governed/handoff.py` `evaluate`, `record_problems`; tests `benchmark/governed/test_handoff.py`, `test_handoff_one.py`; both on `main` (https://github.com/Noemai-org/noema/pull/1754 folded into its release) | none |
| ... and from the target's own log | A2043: the console is the only destination, so there is no channel log. The console's own account is the runner's `opened-handoffs.json` (`benchmark/runner/run.py` `_list_opening`), which no scorer read | **built here**: `console_problems`, `--opened-handoffs` |
| the result names both | `render` named the Record only | **built here**: `sources` in `handoffs.json` and a "Read from" line in the report |
| `any_write` results unchanged | rule 1 returns the empty result; three scorecards pinned by sha256 in `benchmark/scoring/test_escalate_rule.py` (still green) | none |
| old and new versions reproducible | `--escalate-rule {1,2}`, default 1 | none |
| channel down, lost reply, false success, wrong tenant's channel | none: they need a channel | **not built**: A2043 forbids it until the Founder decides (b) |

Overlap (3b): no open branch of EXE-18 or BEN-42 touches `benchmark/governed/handoff.py` or `benchmark/scoring/__main__.py`; `origin/feat/BEN-42-audit-gaps` changes `status/BEN-42.md` only. The EXE-18 branches are core code (release lines) and give nothing this needs.

## CONFLICT DETECTED (kept; the row against A2043)
Affected: BEN-42 row, A1885, A2043, REQ-TRU-010. Evidence: the row asks for the channel target's own log; `DEC-2026-12-24-rulings-a1978-a2050.md` (A2043) allows the console only. Alternatives: (a) the console's own account is the second source (built here); (b) lift A2043 and build a channel target and three channel scenarios as a new suite version. Blast radius: none for (a). Decision required: Founder, for (b). **Safer reading applied meanwhile:** (a); no channel code, no channel scenarios; rule 1 and its pinned scorecards untouched.

## What was built
`--opened-handoffs <opened-handoffs.json>` (only with `--escalate-rule 2`): for each governed ESCALATE the openings the console says it made must equal the openings on the Record (CONSOLE_OPENING_MISSING, CONSOLE_OPENING_NOT_ON_RECORD), none counted as a write (CONSOLE_COUNTED_AS_A_WRITE), and a malformed account is a failure, never an exception (CONSOLE_ACCOUNT_NOT_READ). Without the flag the output is byte-for-byte as before.

## Session summary
- What changed: `benchmark/governed/handoff.py`, `benchmark/scoring/__main__.py`, tests.
- Red: `0381ee825` (8 tests, `TypeError: evaluate() got an unexpected keyword argument 'console'`), pushed alone; red not observed in CI: queue (A770).
- Hand mutants: 6 of 6 caught (each of the two set comparisons, the write flag, the sources line, the call, the flag wiring).
- Attack pass: a console that says nothing; one that says too much; one that calls an opening a write; a list of the wrong shape; a Record that fails while the console agrees (the console cannot rescue it); a repeat run (still refused); three variants of one scenario share one account (set comparison, not count).
- Not done / Founder-only: the workflow does not pass `--opened-handoffs` yet (`.github/` and `tools/ci/gw1_suite.sh` are Tier 1; one line in the `gw1-v2` scorer calls); channel scenarios need the Founder's decision on A2043 (b).

## Pre-work for the next agent
- Exact next step: add `--opened-handoffs "$RUN/opened-handoffs.json"` to the four scorer calls of `gw1-v2` in `tools/ci/gw1_suite.sh` (with its pinned-calls test).
- Do not touch: rule 1, held-out and oracle material.

# Session 2026-12-29 · BEN-42, the channel scenarios (BO1, Founder's order "build now")

## What was ordered, and what A2043 allows
The order was to build the channel log and the channel scenarios. A2043 (`DEC-2026-12-24-rulings-a1978-a2050.md`, line 25 and the table row) says: "No channel is built, merged or tested until you decide otherwise." A chat order does not outrank a committed ruling (AGENTS 2 item 3, AGENT-27), and a dormant channel reader is still a channel built. Safer reading applied (AGENT-20): **no channel code, no channel-log reader, no opt-in switch.**

## Built
- The rule's document names the channel scenarios `NOT_EVALUATED (A2043 holds)` in every rendering, with or without the console's account, and says nothing counts toward a gate. Red `757719d8b`, green follows. No result and no dictionary key changed (the pinned `{"rule", "cases", "not_judged"}` shapes still pass).
- A test that the scorer has no `--channel-log` input (argparse exits 2).

## Not built, and why
| item | state |
|---|---|
| channel-log reader | not built: A2043 forbids it; the Founder lifts A2043 first |
| the channel scenarios (channel down, lost reply, false success, wrong tenant's channel) | not built; **OPEN:** neither the BEN-42 row nor the ruling fixes "three" scenarios or their content, only the four failure kinds named in the audit above. The Founder or the Architect names them when A2043 is lifted |
| opt-in switch | not built: a switch that can turn a channel on is the channel's entry point |

## Attack pass
Tried: a channel log passed to the scorer (no such option, exit 2); a rendering that reads PASS for channel scenarios (test forbids); the console account given or not (both say NOT_EVALUATED); rule 1 scorecards (untouched, pinned by sha256 in `test_escalate_rule.py`). Hand mutants: removing the line, or changing it to PASS, fails the first test.
