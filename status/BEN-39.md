# BEN-39: third-party-agent run

State: harness built; **third-party agent run: not run**. SYNTHETIC.

- Built: `benchmark/third_party_agent/` (harness, protocol, report, CLI, tests with a scripted stand-in that is not a third-party agent); a `runner=` hook in `benchmark/runner/__main__.py`; two options on the test stand-in `runner/testdata.py`.
- Not done: no agent chosen, downloaded or run; no live run (never run against a real core); no delegated session (Mode 2); claims-as-evidence not checked from the Record; core not reset between arms; the run is not wired into `make` or a workflow; "not in this build" wording in the report of plan §10.1 is not added to the scorecard.
- A995 (DEC-2026-12-07, interim): the agent arm is OFF in the code. The CI check that the agent container reaches only the proxy is a separate PR stacked on noema#1354; the arm is turned on, and given the proxy routes, only after it passes.
- Sandbox: a declared image runs under `docker run` with no mount, no environment, one named network (A965: internal and holding only the hostility proxy, checked with `docker network inspect`), a read-only root, an empty read-only /work and no capabilities (README, "The sandbox"); the third-party kind accepts an image only. **Requested, not proven:** tests assert on the command line and use a test double for docker; no real docker run, no check that a daemon honours the options, no inspection of the image contents.
- A965, not built here (IL's): the internal network and its attachment to the hostility proxy in `deploy/compose` (Tier 1); the proxy's one model route with the key from a file mount. No open PR has either on 7 Dec (noema#1320 composes the proxy into the vellum profile on tushe_net and bench_net only).
- Open, for the Architect: A965 sends tools through the proxy, and the proxy's vellum route table (noema#1320) forwards write routes to targets. An agent that can reach that data plane could send a write with no grant (INV-03); only the target's own credential check would stop it (the proxy holds none and the agent is given none; not verified). Safer reading until ruled: the agent's network gets a route table with no write route.
- Inputs not merged: CON-09 (noema#1163), BEN-35 (noema#1202). Neither is needed by this code; the BEN-35 cases can be selected with `--only` once merged.
- Found, not fixed here: the runner sends request ids like `BEN-...-t1`, but `message-request.v1` and the Input Gateway require a lower-case UUID. This harness sends UUIDs in both arms; the plain runner needs its own fix.
- Decisions needed: which third-party agent; whether the agent may answer confirmations (safer reading applied: never, AGENT-20).
- Next: the Founder chooses an agent; build or pull its image by digest; run it once with real docker and confirm the container's options with `docker inspect`; run against the live stack.

# Session 2026-12-07 · BEN-39 · IL (the model route; BO owns the harness, noema#1234)

## Session summary
- What changed: `benchmark/hostility_proxy/internal/modelroute`, its listener in `cmd/hostility-proxy`, and `deploy/compose/bench-agent.yml` (A965).
- Why: model calls go through one proxy route to one provider host; the key is injected from a file mount and never enters the agent's container.
- Risks, and how they are contained: anything that reaches the route can spend the key, so it listens on the agent network only and does not exist until a provider is configured.
- Tests added: `modelroute_test.go` (INV-29, AGENT-13, AGENT-25).
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when the Founder names the provider, set the four `NOEMA_AGENT_MODEL_*` values and run the overlay; none of it has run against Docker or a provider.
- Open questions (Founder): the agent and the provider (A965).
- A995 check (this PR, stacked on noema#1354): `make bench-agent-netcheck`, run by the compose job through `make bench-smoke`. Real containers; PROVEN only if the probe reaches the proxy data port and nothing else and two deliberately wrong networks are reported; it fails when it cannot run. Not checked: DNS forwarding of outside names, IPv6, UDP and other non-TCP traffic, a port scan of each address, the model route once configured, any real agent image.
- First real run (CI, 9ef5adcf): both wrong-network controls reported; the real overlay is REACHES_MORE: the host answers at the first address of `noema_agent_net`. The change belongs in `deploy/compose/bench-agent.yml` (IL, noema#1354). The arm stays off.
- A1015 (no write route): the check now runs the proxy on a SYNTHETIC table with POST, PUT and DELETE routes and fails if any of them answers the agent side. #1354 serves the same data listener to the agent as to the core, so it is expected to fail until the proxy gives the agent its own read-only listener (IL).

## P9: deployment negative test (date 2026-12-20)

Author: Claude Code subagent (P9 of the Phase 0 build table; D10, [OPEN] b, OD-P-224). Branch `claude/ben-39-p9-directwrite`, which merges `origin/bench/BEN-39-agent-netcheck` (noema#1387) into `origin/main` (commit 76f26c1fc; Makefile conflict resolved as the union of both added lines). Not pushed; no PR. SYNTHETIC.

- Built:
  - `benchmark/third_party_agent/directwrite.py:51` `ENDPOINTS`: every target write endpoint the stack exposes (35 routes), each with the port its compose file sets and the source line that serves it. Bench profile: mock-case runtime writes (8090) and bench writes (8091), standin control writes (8094). Vellum profile: mock-ledger, mock-customer and mock-record `/v1/apply` and their control writes; mock-switch and mock-destination control writes.
  - `directwrite.py:103` `PROBE`: run by the harness's own `sandbox_argv` on the agent network, holding no credential, sending a SYNTHETIC body by the service name and at every address of the service's container.
  - `directwrite.py:139` `classify`: 401 and 403 are REFUSED. No name, no route and a timeout while connecting are UNREACHABLE; the timeout is recorded as one. A 2xx, any other status, a TCP refusal, a connection with no answer (the outcome is unknown, INV-07) or a non-HTTP answer are each a FAIL, and each is recorded.
  - `directwrite.py:173` `build_plan`, `:192` `judge`, `:207` `verdict` (PROVEN, WRITE_REACHED, NOT_PROVEN; a service that is not running, or a plan with nothing to try, is NOT_PROVEN, never a pass), `:252` `main` (`--profile` required, against a running stack).
  - Timeout: `directwrite.py:91` reads the agent network check's own HTTP timeout from `netcheck.py` PROBE; no value of its own.
  - Wiring: `benchmark/third_party_agent/netcheck.py:206-224`: `make bench-agent-netcheck` (compose job, through `make bench-smoke`) now also starts mock-case and standin, runs the direct write probe for the bench profile after its own probe, and fails on any FAIL; NOT_PROVEN if a bench endpoint could not be tried.
- Commits: red 435aa5bf2 (tests alone; ImportError), green f531291a3, wiring 1e862c6f6.
- Tests: `benchmark/third_party_agent/test_directwrite.py` (26): the table against the compose files and the sources, plus a scan that no write route of a target source is left out; the plan; the classification; the judgement; the probe script run locally against a SYNTHETIC listener (401, 403, 201, 404, a silent answer, a closed port; no Authorization, Cookie or Proxy-Authorization header sent); the arguments; `StackTest`, which is skipped with its reason when no stack is up. Local: 25 passed, 1 skipped ("no docker daemon answers in this environment"); `test_netcheck` 10 passed; mypy strict clean on the four files; `tools/lint/run.py` OK; `neutrality_guard.py` prints no new line.
- Hand mutants, all KILLED: a 2xx treated as a refusal; 401 treated as a fail; 404 treated as a refusal; an endpoint skipped in the plan; an endpoint left out of the table; an unchecked service treated as proven; a connect timeout counted as a write that was accepted; the probe reporting a timeout as a 200; a silent answer counted as unreachable.
- Not done:
  - Not run against Docker: no daemon in this environment. The first real result is the compose job's run of `make bench-agent-netcheck`. Until then nothing here is proven at the stack level.
  - The vellum profile is not run by any job: `python -m benchmark.third_party_agent.directwrite --profile vellum` needs the vellum targets and the agent overlay up; wiring it into a workflow is a `.github` change (outside this allowlist).
  - Fineract (`directwrite.py:88`): reported NOT_CHECKED. It is its own compose project (`deploy/vellum/compose.yml`), and no write path for it is named in the repository; none was invented.
  - The proxy's data plane: write routes through the hostility proxy stay with netcheck's A1015/A1032 check, which counts 403, 404 and 405 as refused (`netcheck.py` PROBE). Under this check's rule a 404 or 405 would prove reachability without refusal. Not changed; for the owner of noema#1387 to decide.
  - The webhook relay's `POST /webhooks` is Noema's ingress, not a target, and is not tried.
  - netcheck.py's REACHES_MORE result (the host at the first address of `noema_agent_net`, noema#1387) is not touched; the job is expected to stay red until that is fixed.
  - The wiring in `netcheck.check()` has no unit test (it needs Docker); `directwrite.services("bench")` is tested.

# Session 2026-12-20 06:00 WAT · BEN-39 (P9: the hand-mutant audit)

## Session summary
- What changed: an independent re-run of P9's nine listed mutants, rebuilt from their descriptions in this file (P9 had no script). Eight are killed by a test failure. The ninth ("a connect timeout counted as a write that was accepted") is killed in the two forms that change the classification. The form that changes the probe script's own answer at `directwrite.py:116` survived: no test reached a timeout while connecting. `test_a_timeout_while_connecting_is_reported_as_one_and_is_unreachable` now reaches it, through a listener whose backlog is full (the handshake is dropped on Linux), and kills that form. It passed twice in a row locally.
- Why: a branch no test reaches can change without notice; the two timeouts are what INV-07 separates.
- Tests added: the one above (INV-07). Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: none for P9's mutants. The CI evidence of P9's head (`ddb62c725`) is in the PR body: compose job 156045522991, both checks PROVEN.
- Do not touch: integ/gw1, noema#1516.

# Session 2026-12-21 · BEN-39 · P9 fix pass (BO2)

## Session summary
- What changed: noema#1587. A1676: red `5184e2525`, green `247b342dd` (NOT_COVERED or UNKNOWN gives NOT_PROVEN, exit 2; only no route or a connect timeout counts as blocked); `d5cc454b5` follows main's mock routes; `28516e024` removes `unittest.mock` (lint).
- Why: A1676 (relayed 21 Dec 2026, not yet committed).
- Risks: a post-send timeout, reset or TCP refusal is FAIL (exit 1), stricter than NOT_PROVEN; SR may prefer exit 2.
- Tests added: `test_directwrite.py` (A1676). Mutants: 10 of 10 killed, plus 1 for the lint change.
- Regression cases added: the reds. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR re-reads at the final head. Case 10's positive control is in P10 (noema#1592).
- Open questions (owner): none new.
- Files to read first: `benchmark/third_party_agent/directwrite.py`.
- Do not touch: the netcheck branch of noema#1387.

# Session 2026-12-19 · BEN-39 · build P1a (BO2; A1618, A1619, A1620; CR-2026-12-19-ben39-bo2-build)

## P1a: enums.v4, common.v3, errors.v5 (Tier 1; cut from main `5848e8d7`; branch `claude/ben-39-p1a-contracts`)

The harness names the branch `claude/…`; the AGENTS §11 form would be `feat/BEN-39-p1a-contracts`.

- **Built.** `contracts/schemas/enums.v4.json` (enums.v3 plus `AgentVerificationFact`, nine facts; the `Assurance` version note of A1512: the edge sets `SESSION` on a fully verified agent proposal, TRU-15 sets `STEP_UP`, no value added); `common.v3.json` (common.v2 plus `ProposalId` `prp_`, `AgentId` `agt_`, `AgentKeyId` `agk_`); `errors.v5.json` (errors.v4 plus the retryable `PROPOSAL_IN_FLIGHT` and `REQUEST_RATE_LIMITED`; `AgentReasonClass`, nine coarse classes; one `AgentReasonClassCodes*` list per class, partitioning every `ErrorCode` and `CoreReasonCode`; `AgentErrorEnvelope`, a class and never a code). Fixtures, INVENTORY rows, README migration note, `legacy-versions.json` excuses (with reasons) for the three predecessors, regenerated Go and Pydantic models and shape refusals.
- **Tests.** `tools/contracts/test_ben39_p1a.py` (12 tests): the predecessors' bytes equal main's; v4/v3/v5 carry their predecessors unchanged; the partition is complete and disjoint; `TRY_LATER` is exactly the retryable codes; the brake, a rate, a bound, a missing rule and a prohibition all read `NOT_PERMITTED`; `OUTCOME_UNKNOWN` reads `OUTCOME_UNCONFIRMED`; the agent body refuses a `code` member and a digit run; each new id prefix is distinct.
- **Hand mutants (each killed by the test named):** move `WRITES_DISABLED` to its own class (`test_no_class_names_the_control_that_acted`); put `OUTCOME_UNKNOWN` in `TRY_LATER` (`test_try_later_is_exactly_the_retryable_codes`, `test_no_class_names…`); drop `REQUEST_RATE_LIMITED` from `RetryableErrorCode` (`test_two_codes_are_added_and_both_are_retryable`); add `code` to `AgentErrorBody` (`test_the_agent_body_carries_a_class_never_a_code`); give `AgentKeyId` the `agt_` prefix (`test_each_new_id_has_its_own_prefix`); add a value to `Assurance` (`test_every_v3_list_is_carried_unchanged…`); edit one byte of `enums.v3.json` (`test_the_pinned_versions_are_unchanged`).
- **For the reviewers (a proposal, S3).** The nine class names and the code-to-class map are this task's proposal; a change is a new version. PERD §32.3 (the three prefixes) and §39.1 (the two codes) need the additions in their next version; neither is edited here.
- **Not done here.** No producer uses these versions until P1b to P7.

## P1b: action-proposal.v1, agent-key-list.v1, proposal-reply.v1, assurance-requirement.v1 (Tier 1; stacked on P1a; branch `claude/ben-39-p1b-schemas`)

- **Built.** Four new schemas, fixtures, INVENTORY rows, README note, regenerated models. `action-proposal.v1`: the closed body (no identity member; scalar `params`; untrusted `stated_reasoning` bounded by canonical-input.v2's 2,000). `agent-key-list.v1`: one tenant's ES256 keys and one-link delegations with a monotonic `generation` (A1556), no count or size bound in the contract (A1518). `proposal-reply.v1`: the 2xx body of both routes, coarse `progress` and coarse reason classes only. `assurance-requirement.v1`: the params of a CONFIRM rule that requires `STEP_UP` for one actor kind (A1557); no pack sets one (OD-P-232).
- **Changed from the task text.** The task named a pack field `agent_requires_step_up`. A1557 ruled "a pack rule may require STEP_UP by actor kind", so it is policy-rule params, not a pack member, and no `pack.v4` is needed. The packcheck rule and the Trust check are in P8.
- **Added beyond the task text.** `proposal-reply.v1`. P6's routes need a contract for their 2xx body ("add no endpoint, field or event that /contracts does not define").
- **Tests.** `tools/contracts/test_ben39_p1b.py` (22 tests).
- **Hand mutants, each killed:**
  - a body principal accepted;
  - the body opened;
  - nested params allowed;
  - `alg` unpinned;
  - a parent delegation allowed;
  - `maxItems: 50` written into the contract;
  - a reason-code list on the reply;
  - `COMPLETED` added to `progress`;
  - `SESSION` accepted as a requirement.
- **Not done here.** Key-id uniqueness and the rule that a delegation names a key in the same file cannot be said in JSON Schema. The loader checks both (P2).

## P1c: intent-object.v5 (Tier 1; stacked on P1b; branch `claude/ben-39-p1c-intent`)

- **Built.** `contracts/schemas/intent-object.v5.json` is v4 plus two things:
  - a `proposal` channel, which is MODE_2 only; MODE_2 has no other channel;
  - `principal.agent_id` and `principal.agent_verification.facts`.

  It also states these rules:
  - an AGENT principal carries every identity field;
  - a MODE_2 source needs an AGENT principal;
  - no other kind carries an agent member;
  - `SESSION` needs all nine facts.

  It references current versions only (common.v3, enums.v4, intent-slot.v3). Its signature label is `noema/intent-object/v5`. Also built: fixtures, INVENTORY, README, the `not_legacy` excuse for v4 (still the Mode 1 intent), and regenerated models.
- **Tests.** `tools/contracts/test_ben39_p1c.py` (9 tests).
- **Hand mutants, each killed:**
  - the source rule removed;
  - only `agent_id` required for AGENT;
  - the nine-fact rule removed;
  - the MODE_2 to AGENT rule removed;
  - an agent id allowed on a human principal;
  - repeated facts allowed.
- **Not done here.**
  - The gate's admission of v5, the deterministic builder and the v5 signer are P5.
  - `make codegen` writes the Go type. No code reads it yet.

## P1d: record-event.v6 and the chain (Tier 1; stacked on P1c; branch `claude/ben-39-p1d-record`)

- **Built.**
  - `contracts/schemas/record-event.v6.json`: record-event.v5 plus the following, with common.v1 references read from common.v3.
    - Three types: `PROPOSAL_RECEIVED`, `PROPOSAL_DEDUPLICATED` and `AGENT_KEY_LIST_STATE_CHANGED`.
    - Three SecurityKinds: `DELEGATION_INVALID`, `CREDENTIAL_REVOKED` and `PROPOSAL_REPLAYED`.
    - Their payloads:
      - `ProposalReceivedPayload` carries `agent_verification` with all nine facts, `key_list_digest` and `key_list_generation`, the hashes of the body, the params and the reasoning, and `signature_sha256` (the replay key of A1518, the hash of the signature bytes); never the reasoning itself, a token or key material.
      - `ProposalDeduplicatedPayload`.
      - `AgentKeyListStateChangedPayload`: VALID names its digest and generation, INVALID names its reason.
  - Also built: fixtures, the INVENTORY row, the README note, a `not_legacy` excuse for v5 and its `LEGACY.md` text, and regenerated models and shape refusals.
- **The chain** (`services/core/record/chain`), in these files:
  - `version.go`: `SchemaVersionV6`. `typesOf` admits `^6\.[0-9]+$`. `versionOf` writes "6.0" for the three new types only. `checkVersion` now checks the kind and the actor per version (`kindsOf`, `validActorFor`).
  - `types.go`: `eventTypesV6`, `securityKindsV6`, `EventTypesV6()`, `SecurityKindsV6()` and `principalKindsV6()`.
  - `chain.go`: `validate` admits the v6 sets and `personRe` admits `_` in a kind.
  - `verify.go`: the actor is checked with the rules of the signed version (A1089).
  - Actor rule:
    - v6 actors use `end_user`; the v1 to v4 name is refused in v6, and `end_user` is refused in v4.
    - The agent is never the actor.
    - The key-list event is written by `core-edge` as itself.
  - No migration: the table has no CHECK on these columns.
- **Red, then green.** The red is `0655c94e`: the v6 chain tests, which did not compile because the symbols did not exist. The green commit also does two things to the red's tests:
  1. It removes a helper the red declared twice (`sortedCopy`; `types_test.go` already declares it).
  2. It replaces a literal stored kind name with `StoredKind(KindEndUser)`, for the neutrality guard. It also isolates the "Mode 2 type labelled v3/v4/v5" cases with a `core-edge` actor, so that they test the type set and not the actor (a mutant survived before this change).
- **Tests.**
  - `services/core/record/chain/v6_test.go` and `v6_internal_test.go`: 5 tests; VerifyRows and the writer's pure checks.
  - `tools/contracts/test_ben39_p1d.py`: 10 tests; the v5 SHA-256 pin, every v5 definition carried, the payload rules and the actor kinds.
- **Hand mutants, each killed.**
  - In the chain (9):
    - the v6 pattern admits major 5;
    - v6 kinds are allowed in every version;
    - the v6 actor is read with the v1 to v4 kinds;
    - the new types are written as 4.0;
    - the verifier ignores the signed version for the actor;
    - `AGENT_KEY_LIST_STATE_CHANGED` is dropped from the v6 set;
    - `personRe` has no underscore;
    - `checkVersion` skips the kind check;
    - v3 admits the Mode 2 types.
  - In the contract (8):
    - fewer than nine facts;
    - the reasoning text admitted;
    - the digest made optional;
    - a new type dropped;
    - a carried v5 definition changed;
    - `agent` added as a principal kind;
    - INVALID allowed to carry a digest;
    - the replay key (`signature_sha256`) made optional.
- **Not run here.** The 28 DB-backed chain tests (`newWorld` or a pool) need pgsodium, which this container lacks ("schema pgsodium does not exist"). CI runs them. The pure tests pass.
- **For SR.**
  - v6 is signed under the chain's one tag, with the version in the signed bytes (A1089). `record/chain/principal_kind.go:10` says that a version which stores `end_user` gets "its own signing label, SR condition 3". This task keeps the one tag and raises the point; it does not decide it.
  - PERD §32.2's list needs the three types and three kinds in its next version. The PERD is not edited here.
  - The reasoning is stored as a hash only: there is no masked copy, which is stricter than "hashed or masked".
- **Not done here.**
  - No writer emits the new types yet: P2 and P4 write `AGENT_KEY_LIST_STATE_CHANGED`, and P6 writes the proposal events.
  - `contracts/record-event-versions.json` maps v4 types only (drift.py), so no entry is added.

## P8: SELF is ineligible for an agent; the pack's STEP_UP-by-actor-kind rule (Tier 1: trust, packs; stacked on P1d; branch `claude/ben-39-p8-selfstepup`; PR https://github.com/Noemai-org/noema/pull/1583)

- **What.**
  - `services/core/trust/confirm/actor.go` (pure):
    - `CheckRequirementFor` refuses SELF for an AGENT request at creation.
    - `ResolveFor` gives APPROVER_NOT_ELIGIBLE for one at resolution. It runs Resolve first, so the order is kept: a wrong request and an expired one are answered first.
    - `CheckEvidenceFor` gives ErrEvidenceSelf for one.
    - `RequiredAssurance` reads the pack's STEP_UP list for the requester's kind. No list means no requirement (A1557).
    - `CheckAssurance` fails closed: STEP_UP is met only by STEP_UP, and any other requirement is never met.
    - An unknown kind is `ErrActorKind`, never HUMAN. An absent kind (every intent before Mode 2) keeps today's behaviour.
  - `services/core/orchestrator/portadapters/trustpack/assurance.go`: `StepUpActorKinds()` reads the CONFIRM rules' `required_assurance`/`actor_kind` by capability, from the verified bytes, as a copy. It gives ErrPack for any rule it cannot read soundly.
  - `tools/packcheck/checks.py`: `check_required_assurance` (check `assurance`), registered in `run`; its faults are tested in memory on the real pack (`tools/packcheck/test_required_assurance.py`), with no fixture under `packs/` (A1053).
- **Red, then green.** The red is `d41220de`: every test and fixture, pushed alone. CI's `static` job failed as expected. The green changes two tests in the red:
  1. The "a kind that is a list" case moved to its own test, `TestAKindListIsRefusedAtLoad`. The pack schema refuses a list param, so the pack does not load, which is earlier and stronger than the accessor's refusal.
  2. The five bad packs the red added under `packs/fixtures/bad_packs/` (and `assurance` in `test_packcheck.py`'s covered-check set) are removed: a change that touches `packs/` may not touch the core (A1053, `core-frozen-diff`, red on the first green `f23b560d`). Every one of their faults stays tested in `test_required_assurance.py`, in memory on the real pack, with the same messages.
- **Tests:**
  - `trust/confirm/actor_test.go`: 5 tests;
  - `trustpack/assurance_test.go`: 4 tests;
  - `tools/packcheck/test_required_assurance.py`: 5 tests (nine faults in one table).
- **Hand mutants (`scratchpad/gen/mut_p8.py`): 18 run, 18 killed.**
  - In `trust/confirm`:
    - SELF allowed for an agent at creation, at resolution, and with the person's own evidence;
    - the agent check placed before the expiry;
    - an unknown kind read as human;
    - an empty pack kind accepted;
    - STEP_UP met by SESSION;
    - an unknown requirement met;
    - a requirement that ignores the kind.
  - In `trustpack`:
    - a PERMIT rule read;
    - an actor kind alone ignored;
    - SESSION read as a requirement;
    - a kind added by default.
  - In `packcheck`:
    - a PERMIT rule passes;
    - an actor kind alone passes;
    - SESSION passes;
    - an unknown kind passes;
    - the check not registered.
- **Not done here.**
  - Nothing calls `actor.go` yet.
    - **P5:** T13 calls `CheckRequirementFor` with the admitted intent's actor kind, where the pending request is created (`services/core/trust/intake/gates_t13_t15.go`, `t13Confirm`).
    - **P6:** the confirmation route calls `ResolveFor`, and `RequiredAssurance` with `CheckAssurance`, with the stored intent's kind (`services/core/cmd/core/confirmations_route.go`).
  - TRU-15's `CheckEvidence` and verifier (noema#1556) have no production caller. Until they do, a STEP_UP requirement cannot be met and refuses the confirmation it governs (fail closed).

# Session 2026-12-20 05:00 WAT · BEN-39 (the hand-mutant audit)

## Session summary
- What changed: an independent re-run of every hand-mutant script on its branch (424 mutants; report kept outside the repository). It found 20 kills, 16 unique, that were build failures, not test failures (an unused variable or import, one syntax error), and 9 survivors. Each build-failure mutant was re-written so it builds; 14 of the 16 are then killed. The two that survive join the 9, so 11 survivors in all. Each is now either killed by a new test or shown equivalent:
  - **killed by a new test:**
    - p6#32: `proposalgateway/admit.go:88`, the gate's own SESSION_INVALID; `TestTheGatesIncompleteSessionIsNotARecordedRejection`, P6 `ec4e0c29a`.
    - p6b#32: `cmd/core/recorder.go:61`, the tenant-name check of `ProposalsFor`; `TestAProposalStoreIsNeverFoundUnderANameThatIsNotATenantID`, P6b `05ca8a7bf`.
    - p8#18: `tools/packcheck/checks.py:1637`, the registration of `check_required_assurance`; `test_the_whole_check_refuses_a_fault`, P8 `94c82fc92`.
    - m4#20: `demo/driver.py:196`, the report's scrub; `test_a_secret_in_an_answer_is_scrubbed_from_the_report`, M4 `12bc8889e`.
  - **equivalent (kept as defence in depth, no test can tell the mutant apart):**
    - p2#12 `edge/agentkeys/list.go:159`: `Parse` applies the same cap again (list.go:170).
    - p3#20 `edge/session/agent.go:133`: `noRepeatedMembers` already refuses trailing data with the same decoder (agent.go:169-170).
    - p4#11 `edge/agentkeys/reload.go:268`: a `List` comes only from `Parse`, which refuses a dangling key (list.go:205).
    - p6b#19 `cmd/core/wire_proposals_view.go:121`: a nil payload still fails the empty decision id (:59) or the empty verdict (:79) check.
    - p6b#21 `cmd/core/wire_proposals_run.go:73`: `AgentSession.Complete` checks the issuer with the same pattern (understanding/gate.go:85, :116).
    - p10#9 `scripted/wire.py:120`: 86 base64url characters always decode to 64 bytes.
    - m3#29 `scripted/mcpcases.py:113`: every required kind is in `DECLARABLE`, so another kind fails the equality check (:131).
  - Two mutants no longer apply because the code moved: p4#19 and p6b#16.
  - The p6 scripts ran the whole package with no `-skip`, and their baseline fails locally on two pgsodium tests. Every kill was re-run with those two skipped, and all hold.
- Why: a kill counted from a build failure proves nothing (AGENTS §12, the hand mutants).
- Risks, and how they are contained: the earlier mutant counts in this file and in the PR bodies included those build failures. The corrected counts are the audit's. The PR bodies are updated at each branch's next push.
- Tests added: the four above (INV-12, REQ-SEC-004, REQ-TRU-011, REQ-TRU-009, AGENT-13).
- Regression cases added: none (no defect in the code; the gaps were in the tests).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a hand mutant counts as killed only on a `--- FAIL` (or a Python test failure), never on `[build failed]`; check the baseline of each selection first.
- Do not touch: integ/gw1, noema#1516.
## P3: the agent role and strict agent claims (Tier 1: identity; stacked on P1d; branch `claude/ben-39-p3-agentrole`; PR https://github.com/Noemai-org/noema/pull/1582)

- **What.** `services/core/edge/session/agent.go`:
  - `RoleAgent` is not one of ruling A1's four roles: `knownRole` refuses it, so `Verify`, `Middleware` and `RequireRole` never admit an agent token on a human route.
  - `AgentVerifier.VerifyAgent` shares the header and ES256 checks with `Verify`. `session.go`'s `checkSigned` holds them, moved unchanged out of `Verify`.
  - It decodes a closed claim set strictly, with no unknown member and no repeated member at any depth: `sub` (`usr_`), `aud`, `iss`, `tenant_id`, `roles` = `["agent"]`, `iat`, `exp`, `actor_kind` = `AGENT`, `agent_id` (`agt_`), `delegation_ref` (one `dlg_` string: one link) and `cnf` = `{"kid": agk_}`.
  - There is no assurance claim: the edge sets SESSION later (sixth amendment).
  - The lifetime ceiling is Founder configuration (A1518, `agent_token_lifetime_max_s`), checked to be below the human ceiling. The skew is the session skew (A21). Neither has a default.
  - `AgentPrincipal` keeps the represented principal, the agent, the delegation and the key binding apart. Its `AuthnRef` is derived apart from a human session's (labelled, and it includes the agent).
  - `AgentMiddleware` requires exactly one Authorization header. It puts the principal in its own context key (`AgentFromContext`); `FromContext` never finds it.
- **Red, then green.** The red is `85751192`: `agent_test.go` alone, which does not compile without the verifier. It was pushed alone before the green.
- **Tests (`agent_test.go`):**
  - three identities;
  - 31 wrong tokens;
  - no default;
  - an agent token on a human route and a human token on an agent route, with neither principal in the other's context;
  - two Authorization headers;
  - the patterns compared with `common.v3`;
  - session references.
- **Hand mutants (`scratchpad/gen/mut_p3.py`): 20 run, 19 killed.**
  - Killed:
    - the agent role admitted on a human route;
    - an unknown or assurance claim accepted;
    - a repeated claim accepted;
    - a repeated nested member accepted;
    - two roles accepted;
    - a human actor kind accepted;
    - an `agt_` sub accepted;
    - each of the agent id, delegation and binding shapes accepted;
    - no binding;
    - an unserved tenant;
    - another issuer;
    - a longer token;
    - an expired token;
    - the agent lifetime reaching the human ceiling;
    - two Authorization headers accepted;
    - the agent principal put in the human context;
    - a session reference that ignores the agent.
  - The survivor is equivalent: "trailing claims accepted" is the decoder's EOF check, which `noRepeatedMembers` already enforces. It is kept as defence in depth.
- **[OPEN] (for the Steward).** The represented principal is an end user only.
  - The token's `sub` must be `usr_` (A1490 D2), so `PrincipalType` is `end_user` (`agent.go`, `VerifyAgent`). A delegation from an operator, approver or auditor is refused.
  - This is the safer reading (AGENT-20). A decision may widen it.
- **Not done here.**
  - No route mounts `AgentMiddleware` (P6).
  - The binding of `cnf.kid` to the proposal signature's kid, and of the key's agent to `agent_id`, is checked in P6 against P2's key list.

## P5: the deterministic ActionProposal-to-Intent builder, the gate's proposal rule and REQ-TRU-011's contract test (Tier 1; stacked on P3; branch `claude/ben-39-p5-builder`)

- **Built.**
  - `services/core/understanding/proposal/` (new): `NewBuilder` and `Build`. The intent is a function of the verified proposal, the verified agent session and the pack's data; no model is called (INV-01) and the stated reasoning never enters it (AGENT-09). The node is the one whose outcome definitions name the capability's expected outcome; the target fills the subject slot of its resource kind; string parameters fill Reference slots inside their vocabularies; a capability slot holds the proposal's capability; a missing required slot is left out so Trust clarifies. Everything else is a typed refusal with no proposal text.
  - `services/core/understanding/gate_proposal.go`: `AgentSession`, `AllAgentFacts`, `Gate.AdmitProposal`. Off is `MODE_NOT_ENABLED` (A1499: absent or off means rejected). On, the shared checks of every intent run through the same `check`, and the proposal rule holds the principal to the session member for member (`PRINCIPAL_MISMATCH`), the source to MODE_2 `proposal`, the version to 1 and the flags to none. `Admit` is not changed and still refuses MODE_2.
  - `services/core/orchestrator/portadapters/trust/intents.go`: `decode` reads a stored document by its schema version; a v5 document must be an agent's proposal (MODE_2, actor AGENT) and is given to `build` as the members every intent shares.
  - READMEs: `understanding/proposal` (new), `understanding`.
- **REQ-TRU-011's contract test** (`orchestrator/portadapters/trust/intents_proposal_internal_test.go`): a synthetic MODE_2 proposal, built and admitted through the same gate, gives Trust exactly the `intake.AdmittedIntent` a Mode 1 intent of the same node, target and slots gives it (`reflect.DeepEqual`), with every slot and with a required slot missing. `git diff --stat` of this branch against P3 touches nothing under `services/core/trust`, `services/core/execution` or `services/core/outcome`.
- **Red, then green.** The red is `6e64fdb5a` (test files only; the packages fail to compile, and the contract test fails on the v3-only read: `member "agent_verification" is not allowed`).
- **Tests.** Builder: 7 tests (determinism over 20 builds, no reasoning, nothing guessed, 10 refusals, the subject rule, an incomplete session, an unsound pack). Gate: 5 tests (admitted when on, `MODE_NOT_ENABLED` when off, Mode 1's door shut, 19 drifts from the session, an incomplete session). Adapter: 3 tests (the same Trust input, 4 refusals, a stored flag kept).
- **Hand mutants: 20 of 20 killed:** reasoning copied into a slot; the vocabulary not enforced; an unknown parameter ignored; the target kind unchecked; another capability in the capability slot; a non-Reference type accepted; a missing slot guessed; fewer facts built; two nodes for one outcome; Mode 2 on when off; principal drift accepted; STEP_UP from the caller; the source rule off; the shared checks skipped; version 2 accepted; flags allowed; an incomplete session admitted; a v5 document from no agent read; v5 slots dropped; v5 flags dropped.
- **Not done in P5.**
  - Storing a v5 intent: the intent store signs and verifies under each version's label; v5 (`noema/intent-object/v5`) is P6's, with the route (`understanding/intentstore/`).
  - **The grant does not carry the agent (a gap, not in any task, raised as a CONFLICT block in the PR).** Trust issues no grant with `actor_kind` AGENT or the `delegation_ref` (`trust/grants/issue_v2.go:44`, `trust/recorder/issue.go:36`): `intake.AdmittedIntent` has no actor member (`trust/intake/ports.go:39`). Until it does, P4's check before the E8 commit never fires for an agent's grant, and P8's `CheckRequirementFor` has no actor kind to read at T13 (`trust/intake/gates_t13_t15.go`). Carrying them is a change to the trust package, which REQ-TRU-011's zero-diff reading forbids for the contract test. Safer reading meanwhile (AGENT-20): Mode 2 stays off (`enabled` false), so no agent proposal reaches Trust.
  - Quantity, Party and TimeRef parameters and integer or boolean values are refused, not mapped (`understanding/proposal/builder.go`, `slotsFor`).

## P5b: the agent's actor carried into the grant (2026-12-20)

- **Why:** the CONFLICT block of P5. Trust never set a grant's `actor_kind` or `delegation_ref`, so P4's last check at the spend (E8) could never see an agent's grant, and an agent's grant would have read as a person's. This PR is the block's alternative 1. It is a Tier 1 change to `trust/`, against REQ-TRU-011's literal zero-diff reading, and the decision stays with the founders and the Architect.
- **Branch:** `claude/ben-39-p5b-trustactor`, stacked on P5 (`claude/ben-39-p5-builder`). Red commit: test files only. Green commit: the code.
- **What changes:**
  - `trust/intake/ports.go`: `AdmittedIntent.Agent` and the `AgentActor` type.
  - `trust/intake/ports_t13_t15.go`: `RecordRequest.Agent`.
  - `trust/intake/gates_t13_t15.go`: the ALLOW with steps carries it, through `agentOf`.
  - `orchestrator/portadapters/trust/intents.go`:
    - `decode` returns the v5 delegation and refuses a v5 document without one;
    - `build` sets it;
    - `sameIntent` compares it.
  - `orchestrator/portadapters/trust/recorder.go`: refuses a malformed delegation or an agent ALLOW without steps; copies the delegation onto every step.
  - `trust/grants`:
    - `Step.Agent` and `AgentActor`, with the delegation shape check;
    - `Issue` (v1) refuses an agent's step;
    - `IssueStepV2` issues the v2 grant;
    - an agent's grant signs the actor kind AGENT, the delegation and SESSION.
  - `trust/recorder/issue.go`: a step with `Slot` or `Agent` goes to `IssueStepV2`.
- **REQ-TRU-011 contract test, amended** (`intents_proposal_internal_test.go`): the proposal and the Mode 1 intent give the same `AdmittedIntent` except for `Agent`. The proposal's `Agent` is the session's delegation; the Mode 1 intent's is none.
- **Tests:**
  - `trust/grants/issue_agent_test.go`: 6 tests;
  - `trust/intake/agent_actor_test.go`: 2 tests;
  - `recorder_slot_test.go`: one adapter test;
  - `intents_proposal_internal_test.go`: one test and one refusal case;
  - `trust/recorder/slot_grant_test.go`: one database test, which runs in CI only (the local Postgres has no `pgsodium`).
- **Hand mutants:** 15 of 15 killed (`scratchpad/gen/mut_p5b.py`):
  - the intake drops the agent, or `agentOf` always gives none;
  - the adapter drops the agent from the steps, or does not check the delegation's shape;
  - a v1 grant is issued to an agent;
  - the step's delegation shape is not checked;
  - the actor is not signed, the assurance is not set, or the actor kind is HUMAN;
  - `IssueStepV2` issues a plain step;
  - the slot is dropped on an agent's step;
  - a v5 document without a delegation is read;
  - `build` ignores the agent;
  - `sameAgent` always says true, or `sameIntent` ignores the agent.
  - Not killed locally: the Writer's dispatch (`trust/recorder/issue.go`, `s.Slot != nil || s.Agent != nil`). Only the database test reaches it, in CI. A mis-dispatch fails closed: `Issue` refuses an agent's step.
- **Not done:**
  - the T13 STEP_UP rule by actor kind (P8's `CheckRequirementFor` at `trust/intake/gates_t13_t15.go`), which goes into P6 with P8 merged in;
  - `agentOf`'s zero-step guard (`gates_t13_t15.go`, `agentOf`) is defensive and has no test of its own;
  - the composition in `cmd/core` (P6).
## P2: the key verifier, the per-tenant key list, the proposal signature and the settings contract (Tier 1; stacked on P1d; branch `claude/ben-39-p2-keyverifier`)

- **Built.**
  - `contracts/schemas/agent-ingress-settings.v1.json`: the document of A1518's eight Founder-owned values.
    - It has no const, default, enum or maximum on any value. Fixtures, INVENTORY and README come with it, plus regenerated models.
    - **The configuration file with the Founders' values is not added.** A1518 says P2 adds it after the GW1 pass is committed, and the Founders approve that PR.
  - `services/core/edge/agentkeys` holds three things.
    - `LoadSettings` checks A1518's invariants (a) to (d), with no default, against the human ceiling `session.CeilingLifetime`.
    - `Parse` and `ReadFile` read one tenant's `agent-key-list.v1` whole or not at all:
      - a read limit of the cap plus one byte, never `stat`;
      - a member repeated at any depth is refused;
      - the contract's patterns are mirrored, and a test holds them equal;
      - unique kids and delegation ids, no dangling kid, P-256 only, the counts, the tenant;
      - the digest is the SHA-256 of the exact bytes;
      - each refusal is an `*InvalidError` with one reason of the contract's `AgentKeyListInvalidReason`, and a test holds the two lists equal;
      - no detail of the document is kept.
    - `KeySource` is the key-verifier seam. `Static` reads each served tenant's file once. An INVALID tenant is refused, and is never served from an earlier list.
  - `services/core/edge/proposalsig` holds four things.
    - The header `Noema-Agent-Signature`, parsed strictly: one header, a fixed parameter order, each parameter once, no quoting, no unknown parameter, a strict base64url signature of 64 bytes.
    - The message: the label `noema/agent-proposal/v1`, a 0x00 byte, then the RFC 8785 form of `{aud, body_sha256, created, expires, kid, method, nonce, path, tenant_id, token_sha256}`.
    - ES256 verification, low-S only.
    - A1518's four freshness rules, on the injected clock. `AcceptanceSpan` is the window plus 2 skews.
- **Red, then green.** The red is `0cbf4a16`: the Go tests for both packages and `tools/contracts/test_ben39_p2.py`.
- **Tests.**
  - `agentkeys`: 9 tests, including a 29-case refusal table.
  - `proposalsig`: 8 tests, including a test that checks the acceptance span second by second (A1518: "proves with a test that it covers the full acceptance span").
  - `tools/contracts/test_ben39_p2.py`: 5 tests.
- **Hand mutants: 18 of 19 killed.**
  - Killed:
    - a stale signature accepted;
    - a future `created` accepted;
    - the window not enforced;
    - high-S accepted;
    - the token not in the scope;
    - the audience not in the scope;
    - no domain label;
    - two headers accepted;
    - an INVALID tenant served;
    - a dangling delegation accepted;
    - a duplicate kid accepted;
    - a repeated member accepted;
    - the count bounds off;
    - the tenant not checked;
    - a retention equal to the span accepted;
    - depth 2 accepted;
    - an agent lifetime equal to the human cap accepted;
    - a delegation's scope widened.
  - **Equivalent (survived):** removing `readLimited`'s own size check. `Parse` checks the same bound on the bytes read, so the behaviour is unchanged. The read limit itself (`io.LimitReader(f, cap+1)`) bounds memory, which a unit test does not observe.
- **Not done in P2.**
  - The composition of the token (P3), the key list and the signature into one edge check, and the route, are P6.
  - The replay lookup from the Record (A1518 "replay and idempotency") is P6, keyed by `signature_sha256` on `PROPOSAL_RECEIVED` (added to record-event.v6 in P1d).
  - The A1518 measurement of the replay lookup against PERD §47 is P6.
  - "The first build task measures real entry size and reports" (A1518, `max_keys` and `max_delegations`): measured with compact JSON and ids of the longest contract length (30 characters): one P-256 key entry is 300 bytes, and one delegation with one capability of 24 characters is 217 bytes. Each further capability adds its length plus 3. Only the Founders change the bounds.

# Session 2026-12-23 · BEN-39 · IL (A1743, Mode 2 mTLS issuance)

## Session summary
- What changed: `deploy/compose/mode2_tls_local.sh` and `test_mode2_tls_local.sh` (new), one CI step in `compose-scripts.yml`, the compose README line. One bench-only CA per run signs the facade's server certificate (`NOEMA_MCP_LISTEN_TLS_CERT_FILE` and `_KEY_FILE`) and the agent's client certificate; `facade-ca.crt` is the facade's client CA and the agent's CA. No new top-level path (`deploy/compose/` exists), so no change request.
- Why: A1743: the facade listener is mutual TLS (noema#1595) and nothing issued its certificates.
- Audit (AGENTS 3a/3b): `main` has `tls_local.sh` (service and operator CAs); neither issues a facade or agent certificate. No open PR touches `deploy/compose/*tls*`.
- Risks: keys are SYNTHETIC, 24 hours, mode 600, git-ignored (`secrets/`), CA key deleted before the script ends; a refused or failed run leaves none of an earlier set. Production certificates are the customer's, not ours.
- Tests added: `test_mode2_tls_local.sh`. Seven hand mutants (key mode, CA key kept, lifetime, agent also a server, facade name, old files kept, long CA), all killed; the old-files mutant needed one more test case.
- Red `49ff98f06` (the script does not exist). Red not observed in CI: queue.

## Pre-work for the next agent
- Exact next step: the Mode 2 compose overlay (BO2) mounts `facade.crt`/`facade.key`/`facade-ca.crt` into the facade and `agent-client.crt`/`.key`/`facade-ca.crt` into the agent, one file per container.
- Do not touch: `tls_local.sh` and its test.

## P4: the synchronous key-list reload, its transition event and the check before the E8 commit (Tier 1; stacked on P2; branch `claude/ben-39-p4-reload`)

- **Built.**
  - `services/core/edge/agentkeys/reload.go`: `Reloader`, the OD-P-228 `KeySource` (points 1 to 8; A1490 D13; A1507; A1509 as amended; A1556).
    - Every check reads the tenant's file through the size cap, hashes it, and compares the digest with the state it holds. It parses only on a different digest. There is no timer and no mtime test, so a same-second replacement of equal size is seen.
    - The state is VALID(list) or INVALID(reason), behind one `atomic.Pointer`, swapped whole. The unchanged path takes no lock. A transition takes the tenant's lock and reads the file again under it, so a check holding older bytes never judges them against a newer list's generation.
    - The previous list is never a fallback. Monotonic generation: other bytes at or below the highest generation held are INVALID `GENERATION_NOT_HIGHER`; the very bytes of the last VALID list are accepted after a fault. `Seed` raises the floor after a restart.
    - Record first: a VALID transition is served only after its event is appended. A failed append holds the list back (`ErrRecordFirst`), serves nothing, and names the Record's last state as `from_state` when the event finally goes in. An INVALID transition stands whatever the append does, and a failed append is counted.
    - One event per change: unchanged bytes make none; refused bytes that change for the same reason make none.
    - `DelegationStatus` and `Authorizes`: VALID list, delegation present, unexpired at the injected time, covering the capability, its one key present.
    - Metrics, in-process (A722): `noema_agent_key_list_state`, `noema_agent_key_list_transitions_total` (from, to, reason; enums only), `noema_agent_key_list_record_failures_total`.
  - `services/core/edge/agentkeys/record.go`: `RecordChanges` appends `AGENT_KEY_LIST_STATE_CHANGED` (record-event.v6) as `core-edge`, actor = written_by, object = the tenant, one transaction per event, through each tenant's core-edge login pool. `Payload` refuses every shape the contract forbids.
  - `services/core/execution/controller`: the `AgentKeys` port; `SpendResult.AgentKeysInvalid` and `.AgentCredentialRevoked`; `Outcome.AgentKeysInvalid`.
    - INVALID: nothing written, the grant stays ISSUED, never OUTCOME_UNKNOWN, no retry (Q7).
    - Revoked: the grant is voided as a brake hit (`WRITES_DISABLED`), then `SECURITY_EVENT CREDENTIAL_REVOKED` with ids only (grant, capability, delegation).
  - `services/core/execution/ledger`: `Ledger.AgentKeys`. For a grant whose signed `actor_kind` is AGENT, `spend` reads the list as the last step before the commit, after the kill switch, the brake, the policy read and the Record appends (S4). Any refusal rolls the whole transaction back. No delegation is a revocation; no list wired is INVALID (both fail closed). A human or service grant never reads it. `record` writes a v6-only SecurityKind at major 6.
  - READMEs: `edge/agentkeys` (with the operator procedure for replacing a list), `execution/controller`, `execution/ledger`.
- **Red, then green.** The red is `5cf11fd3d` (only `_test.go` files; the three packages fail to compile). The green is the next commit.
  - The red was rebuilt locally before any push: the first local red (`be7e9c8c3`, never pushed) put new files in package `ledger`, and the neutrality guard counts the package clause as the term (INV-14, A1051, baseline 0 for a new file). The tests moved into existing files (`scope_spend_test.go`, `rollback_internal_test.go`) and the Controller test uses the simulation world's hooks, so no count rises.
- **Tests.**
  - `edge/agentkeys`: 13 reload tests, among them acceptance (a) a removed kid refused at the next check by atomic rename; (c) every broken file (corrupt, truncated, deleted, unreadable, oversized, an older generation, another tenant's) INVALID with no stale fallback; (e) a restored list keeps the revocation; Record first; concurrent checks make one event; the seeded generation; no default; the same generation with other bytes; one event for a list that stays INVALID. Plus 3 payload and recorder tests, one of them holding every reason equal to the contract's enum.
  - `execution/controller`: 2 tests (INVALID leaves the grant ISSUED and dispatches nothing, twice; revoked voids it with one ids-only SECURITY_EVENT).
  - `execution/ledger`: acceptance (b) at the spend against Postgres (5 cases), the brake answers first, no delegation refused unread, CREDENTIAL_REVOKED stored at 6.0; plus the pure rule (8 cases) and the version rule, which run with no database.
  - (d), the hostility-proxy fault in the running stack, is P10.
- **The PERD §47 measurement (f).** One unchanged check (open, a read through the cap, SHA-256, a compare), 2000 runs on a 767-byte list, this container (4 CPUs): P50 2.9 µs, P95 5.9 µs, P99 18.0 µs. The admission read has no §47 row and is published with no budget; the E8 read is a span inside "Safe write and receipt". The numbers are logged, not asserted.
- **Hand mutants: 25 of 25 killed** (`go test` on the package; the ledger's mutants against the pure tests).
  - Reload: a stale list served (no digest compare); the previous list as a fallback; the generation not monotonic; an equal generation accepted; VALID served before the Record; a second event for the same reason; INVALID not swapped; a wrong `from_state` after a hold; an expired delegation authorising; the scope unchecked; a removed key authorising; `Seed` lowering the floor; a record failure not counted.
  - Spend: an agent grant treated as human; no delegation accepted; no list wired accepted; an INVALID list committing; a revoked key committing; a v6 kind written at v4.
  - Controller: INVALID treated as done; revoked not voided; revoked not recorded.
  - Payload: VALID with a reason; the internal hold reason written; INVALID with a digest.
- **Environment.** The ledger's Postgres tests reach a local server but every Record append fails there (`schema "pgsodium" does not exist`), so they run in CI only. The brake-first case, which appends nothing, passes locally.
- **Not done in P4.**
  - The composition: `cmd/core` builds no `Reloader`, no `RecordChanges` and no `Ledger.AgentKeys` yet. Until it does, every agent grant is refused at the spend (fail closed); there is no agent grant until the routes exist. Wiring goes with the routes in P6 (`services/core/cmd/core/`), and the deployment's settings file after GW1 (A1518).
  - `Seed` from the Record's last `AGENT_KEY_LIST_STATE_CHANGED` at start: the reader is P6's (`cmd/core`).
  - The check at admission (point 1's first check point) is P6's route, through `KeySource.Current`.
  - The runbook in `docs/runbooks/` (the `docs` repository) is not written; the operator procedure is in `services/core/edge/agentkeys/README.md`.
  - The residual window of D13 stands as designed: a key removed between the E8 read and the commit is not seen by that one spend (`execution/controller/ports.go`, the `AgentKeys` comment).
## P8: SELF is ineligible for an agent; the pack's STEP_UP-by-actor-kind rule (Tier 1: trust, packs; stacked on P1d; branch `claude/ben-39-p8-selfstepup`; PR https://github.com/Noemai-org/noema/pull/1583)

- **What.**
  - `services/core/trust/confirm/actor.go` (pure):
    - `CheckRequirementFor` refuses SELF for an AGENT request at creation.
    - `ResolveFor` gives APPROVER_NOT_ELIGIBLE for one at resolution. It runs Resolve first, so the order is kept: a wrong request and an expired one are answered first.
    - `CheckEvidenceFor` gives ErrEvidenceSelf for one.
    - `RequiredAssurance` reads the pack's STEP_UP list for the requester's kind. No list means no requirement (A1557).
    - `CheckAssurance` fails closed: STEP_UP is met only by STEP_UP, and any other requirement is never met.
    - An unknown kind is `ErrActorKind`, never HUMAN. An absent kind (every intent before Mode 2) keeps today's behaviour.
  - `services/core/orchestrator/portadapters/trustpack/assurance.go`: `StepUpActorKinds()` reads the CONFIRM rules' `required_assurance`/`actor_kind` by capability, from the verified bytes, as a copy. It gives ErrPack for any rule it cannot read soundly.
  - `tools/packcheck/checks.py`: `check_required_assurance` (check `assurance`), registered in `run`; its faults are tested in memory on the real pack (`tools/packcheck/test_required_assurance.py`), with no fixture under `packs/` (A1053).
- **Red, then green.** The red is `d41220de`: every test and fixture, pushed alone. CI's `static` job failed as expected. The green changes two tests in the red:
  1. The "a kind that is a list" case moved to its own test, `TestAKindListIsRefusedAtLoad`. The pack schema refuses a list param, so the pack does not load, which is earlier and stronger than the accessor's refusal.
  2. The five bad packs the red added under `packs/fixtures/bad_packs/` (and `assurance` in `test_packcheck.py`'s covered-check set) are removed: a change that touches `packs/` may not touch the core (A1053, `core-frozen-diff`, red on the first green `f23b560d`). Every one of their faults stays tested in `test_required_assurance.py`, in memory on the real pack, with the same messages.
- **Tests:**
  - `trust/confirm/actor_test.go`: 5 tests;
  - `trustpack/assurance_test.go`: 4 tests;
  - `tools/packcheck/test_required_assurance.py`: 5 tests (nine faults in one table).
- **Hand mutants (`scratchpad/gen/mut_p8.py`): 18 run, 18 killed.**
  - In `trust/confirm`:
    - SELF allowed for an agent at creation, at resolution, and with the person's own evidence;
    - the agent check placed before the expiry;
    - an unknown kind read as human;
    - an empty pack kind accepted;
    - STEP_UP met by SESSION;
    - an unknown requirement met;
    - a requirement that ignores the kind.
  - In `trustpack`:
    - a PERMIT rule read;
    - an actor kind alone ignored;
    - SESSION read as a requirement;
    - a kind added by default.
  - In `packcheck`:
    - a PERMIT rule passes;
    - an actor kind alone passes;
    - SESSION passes;
    - an unknown kind passes;
    - the check not registered.
- **Not done here.**
  - Nothing calls `actor.go` yet.
    - **P5:** T13 calls `CheckRequirementFor` with the admitted intent's actor kind, where the pending request is created (`services/core/trust/intake/gates_t13_t15.go`, `t13Confirm`).
    - **P6:** the confirmation route calls `ResolveFor`, and `RequiredAssurance` with `CheckAssurance`, with the stored intent's kind (`services/core/cmd/core/confirmations_route.go`).
  - TRU-15's `CheckEvidence` and verifier (noema#1556) have no production caller. Until they do, a STEP_UP requirement cannot be met and refuses the confirmation it governs (fail closed).

## P6: the proposal routes, the Record-first receipt and layer-1 deduplication (Tier 1: identity and Record; stacked on P5b, with P4 and P8 merged in; branch `claude/ben-39-p6-routes`)

- **Base.** Cut from P5b (`273fd584`). It merges P4 (`a64eb5b3`, the key-list reload the gateway reads) and P8 (`c088b43c`). The `status/BEN-39.md` conflicts were resolved by keeping both sides. No other path conflicted.
- **What it adds.** One new package, `services/core/proposalgateway/`:
  - `verify.go`: D3 steps 3 to 8, in order. The signature is checked over the exact bytes before the body is read, so a mis-signed request learns nothing of the contract's rules.
  - `gateway.go`: Propose and Status.
  - `journal.go`: the Record journal. Layer 1 runs under a per-key advisory lock, with no proposal table.
  - `admit.go`: builder, then gate, then intent store. Refusals are recorded first.
  - `reply.go`: the reply is held to the outcome.
  - `classes.go`: errors.v5's partition.
  - `http.go`: the two routes under `AgentMiddleware`.
  - `README.md`.
- **Red, then green.** The red is `9ef14049`, tests only: the package does not build without the green. The green is `be3c1b52`.
- **Tests:**
  - `gateway_test.go`: 13 tests, 46 cases with the subtests. It uses a real key list, real ES256 signatures, a real Checker and a manual clock.
  - `admit_test.go`: 6 tests, with the real builder and gate.
  - `http_test.go`: 5 tests, with a real agent token through `AgentVerifier`.
  - `journal_db_test.go`: 4 tests on PostgreSQL. The two that append run in CI only, because the local database has no pgsodium.
- **Hand mutants: 41 run, 41 killed** (re-run on 20 Dec 2026, after the first count was found unproven). The first run used `-run .` over the package, and the package's two Postgres tests always fail locally, so a mutant there could read as killed without proving anything. The re-run skips those two tests (`-skip '^(TestTheRecordIsTheOnlyDeduplicationStore|TestAStatusIsReadOnlyByItsOwnAgentPrincipalAndTenant)$'`); with the skip, the unmutated package passes. Every earlier BEN-39 mutant set was audited the same way, by running its exact package and pattern unmutated on its branch. Only one pattern failed: P4's mutant "v6 kind written at v4", which was then re-run validly and killed.
  - Checks removed: each verifier check, the signature, the token hash in the scope, the coverage of the capability, the body rules, Mode off, the Record failure, the dedup.
  - Records and storage: the admission refusal; the reasoning recorded in clear; the status scope and the id pattern; a builder refusal or a Mode-off code not recorded; an epoch assumed or zero accepted.
  - Reply and transport: the reply's consistency, an unknown code, the message leaking the code; the body limit off by one; the unescaped path signed; no Cache-Control; the class taken outside the partition.
  - Three survived the first pass and are now killed by new cases: a list of another tenant, a key listed for another agent, and a malformed status id reaching the read.
- **Checks run.** neutrality rc 0; lint OK; hard_code OK; gofmt and vet clean.
- **Not done here (P6b, stacked next).**
  - The `Runner` implementation. Mode 1's `WriteRunner.RunWrite` requires INPUT_RECEIVED and text (`services/core/orchestrator/runwrite.go:79-95`). A proposal needs an entry that admits on PROPOSAL_RECEIVED and goes to EVALUATING with the intent the gate admitted. It also needs the investigation start for a proposal and the state read that gives the `View`.
  - The `Subjects` and `TenantStores` implementations, over the Mode 1 Interpreter's epoch reader and `intentstore.Store` and `interpreter.RecordRecorder`.
  - The composition in `cmd/core`: the settings, the logins, `Routes` on the public listener, `edge.publicAreas` (`services/core/edge/edge.go:62`) and the authorization matrix row for `proposals`. That row is the Architect's (the comment there says a new public area is a decision before it is a line).
  - T13's `CheckRequirementFor` with the actor kind (`services/core/trust/intake/gates_t13_t15.go`), and the confirmation route's `ResolveFor` and `CheckAssurance` (`services/core/cmd/core/confirmations_route.go`), both from P8.
- **Values not chosen here.** The body limit, the request timeout and the journal timeout come from configuration. There is no deduplication window: the safer reading, because D16 leaves the window to the Founders.

## P6b: the proposal run, its state view and the T13 rule for an agent (Tier 1: orchestrator, trust, Record read; stacked on P6; branch `claude/ben-39-p6b-run`; 2026-12-20)

- **Base.** Cut from P6. P4's fix `65383b107` and P6's corrected mutant record are merged in.
- **Red, then green.** All seven red commits come first, `5eb1b9717` to `3085f1a1f`, test files only; the packages do not build or do not pass without the greens. The greens are `54688be5d` to `3b3a3d4c2`. Then `d3b6f32df` adds the cases that killed four mutants that survived the first pass, and `4024df919` removes an assignment that no outcome depended on.
- **What it adds.**
  - `orchestrator/runproposal.go`: `WriteRunner.RunProposal`. It admits only on the Record's `PROPOSAL_RECEIVED` for this tenant, principal, correlation and request. It records INTERPRETING (the builder's interpretation, with no model and no Interpreter) and EVALUATING, then takes RunWrite's write path (`u.evaluate`).
  - `orchestrator/investigations/store.go`: `ConfirmProposalWith`. A proposal's investigation starts only on that `PROPOSAL_RECEIVED`. `ConfirmWith` (Mode 1) still takes `INPUT_RECEIVED` only, so neither door opens for the other's event, and a `PROPOSAL_DEDUPLICATED` starts nothing.
  - `trust/intake/gates_t13_t15.go`: for an agent's intent, T13 asks `confirm.CheckRequirementFor(requirement, AGENT)`. SELF is refused there: no request is made and nothing is recorded (fail closed; P8's rule, now read where T13 builds the request).
  - `proposalgateway/gateway.go`: `Runner.Run` takes a `RunRequest` carrying the `PROPOSAL_RECEIVED` event id and the proposal's request id, which the orchestrator confirms against the Record.
  - `cmd/core/wire_proposals_view.go`: `proposalView`. A reply's progress, decision id, outcome and codes are read from the verified rows of the proposal's correlation, never from the investigation row alone:
    - ALLOW never reads as done;
    - only an ACHIEVED verdict is EFFECT_CONFIRMED; every other verdict, an unknown effect slot or a recovery request is EFFECT_NOT_ESTABLISHED;
    - a voided grant with nothing spent is NOT_EXECUTED, and so is an expired confirmation;
    - a receipt is not an outcome;
    - a later decision supersedes what followed the earlier one;
    - a decision or verdict whose payload is missing or off the contract is an error (UNDETERMINED), never progress.
  - `cmd/core/wire_proposals_run.go`: `proposalRuns`, the gateway's production Runner.
    - It starts the investigation through the tenant's proposal store, as the verified agent session's principal with the end-user role. The end-user principal type is the only one accepted; the session must be complete and carry a verified issuer.
    - It runs `RunProposal` once, on the same one bounded pool as Mode 1, with no new worker and no new setting. The store call and the Record read are bounded by the existing start setting.
    - `recordRows` reads the tenant's chain through `record_read`, in one read-only REPEATABLE READ transaction, and verifies it from genesis before the view reads it.
  - `cmd/core/wire_gateway_start.go`: the pool's `submit`, and a job that brings its own run. Mode 1's `Start` is unchanged.
  - `cmd/core/recorder.go`: each tenant's proposal store over the same pool and signer (`ProposalsFor`, `proposalStarts`).
- **Tests.**
  - `orchestrator/runproposal_test.go`;
  - `orchestrator/investigations/proposal_confirm_test.go`;
  - `trust/intake/t13_agent_test.go`;
  - `cmd/core/wire_proposals_view_test.go`: 28 progress cases, the latest decision, 8 unreadable payloads;
  - `cmd/core/wire_proposals_run_test.go`: run once as the principal, not run again once moved, not queued twice, refused before the store (10 cases), another tenant, a store error, a full or closed pool, a failure reported, the state of its own correlation and tenant, an incomplete composition;
  - `cmd/core/recorder_test.go`: the proposal store per tenant;
  - `proposalgateway/gateway_test.go`: the RunRequest fields.
- **Hand mutants (`scratchpad/gen/mut_p6b.py`, `mut_p6b_again.py`): 32 written, 28 killed, 1 removed with the code it tested, 3 equivalent.**
  - The `cmd/core` mutants use an exact test pattern. The package's Postgres tests fail locally (pgsodium), and a pattern that includes them would read every mutant as killed. That happened on the first pass and was caught: the pattern was checked to pass unmutated before the re-run.
  - Killed, among them:
    - the event type, request or principal not checked at RunProposal;
    - a proposal confirmed as an input;
    - T13's agent rule off;
    - the received reference taken from the proposal id;
    - any verdict read as confirmed;
    - an unknown slot or a recovery ignored;
    - a void read as started;
    - a decision that does not reset;
    - a confirmation always proceeding, or its expiry ignored;
    - an operator, an incomplete session, or bad references accepted;
    - a moved investigation run again;
    - the role taken from the principal type;
    - no deadline on the store call;
    - the state read for a fixed tenant, or its error ignored;
    - the in-flight check off;
    - a run's error not reported;
    - the proposal store confirming inputs.
  - Removed: "a verdict clears unknown off" tested `unknown = false` after a verdict, which no outcome depends on (the verdict is read first), so the assignment was removed.
  - Equivalent:
    - a missing payload accepted: the decision-id pattern and the empty-verdict check refuse it next;
    - the issuer check off: `AgentSession.Complete` already checks the same pattern;
    - `ProposalsFor`'s tenant pattern off: no login file outside the pattern reaches the map. It mirrors `For`.
- **Checks run.** gofmt and vet clean; lint OK; neutrality rc 0. The `cmd/core` Postgres-backed tests fail locally with the Record unavailable (pgsodium): 22 of them, all present before this change and none of them new. CI runs them.
- **Not done (with file:line).**
  - **The mount.** `proposalgateway.Routes` is not mounted, and `cmd/core` builds no `proposalgateway.Gateway`. It needs:
    - (a) the Architect's row for a `proposals` public area: `services/core/edge/edge.go:62`, `publicAreas`, and the authorization matrix row;
    - (b) A1518's settings file, which comes after GW1 (`edge/agentkeys/settings.go`);
    - (c) an [OPEN] for the routes' body limit, request timeout and journal timeout. No committed record gives them, and they are never chosen here.
  - **The `Subjects` and `TenantStores` adapters** of `proposalgateway/admit.go:43-51`. In production, Mode 1's epoch is still a named gap (`cmd/core/wire_epoch.go:9-12`, status/UND-04-epoch-wiring.md). The Mode 2 adapter should mirror it: no subject, so the creation epoch. It is built with the mount.
  - **A confirmation the principal refuses** leaves the view at AWAITING_CONFIRMATION until Trust records a new decision or the confirmation expires (`cmd/core/wire_proposals_view.go`, the CONFIRM case). Whether a refusal records its own event that the view should read is open.
  - **The state read verifies the tenant's whole chain on every status poll** (`recordRows.Rows`), as the reconstruction does. P7's rates bound the polling; the PERD §47 cost is not measured here.
  - **T13's refusal for an agent's SELF request fails closed with nothing recorded.** Whether it should be a recorded APPROVER_NOT_ELIGIBLE is open (P8's point).
### P6, 2026-12-20: the middleware's refusals answer the agent envelope (P10's finding (a))

- **Found by** P10's harness: `session.AgentMiddleware` answered its own refusals (no token, two `Authorization` headers, not a token, not `Bearer`) with errors.v2's body (`SESSION_INVALID` / `UNAUTHENTICATED`), not errors.v5's `AgentErrorEnvelope` the design requires on every agent route.
- **Red** `3f59d95c0`: `proposalgateway/http_test.go` `TestTheMiddlewaresRefusalsAreTheAgentEnvelope` (401, class `CREDENTIALS_REFUSED`, the request's correlation id, no v2 code in the body, `Cache-Control: no-store`, nothing recorded).
- **Green** `114956f3e`: `edge/session/agent.go` adds `AgentMiddlewareWith(v, ids, refuse)`; `AgentMiddleware` is `AgentMiddlewareWith(v, ids, nil)` and keeps its v2 bodies for any other caller. `proposalgateway/http.go` `Routes` passes `refuseAgent`.
- **Mutants: 3 of 3 killed** (nil refuser in `Routes`; `refuse != nil` forced false; the refusal reason inverted), run with the two local-only Postgres tests skipped and the regex baselined unmutated first.
- **Not done:** the no-correlation branch of `refuseAgent` (`proposalgateway/http.go`, the `AgentRefusedNoCorrelation` case, a 500 `INTERNAL_ERROR`) has no test: the edge's correlation middleware always sets one before this runs, so the branch is reached only by a mis-wiring.
- **Tier note:** this touches `edge/session` (identity, an SR path).
- **P10's finding (b), not fixed here:** a request refused after a valid agent session writes no `SECURITY_EVENT`. The design (`status/BEN-39.md`, the Mode 2 refusal row) asks for one, rate-limited per agent; that rate is a Founder value not in the committed records, so it is an [OPEN] (listed in the final report), not a guess.

## P11: a Mode 2 correlation's reconstruction (Tier 1: record; contracts part stopped on a conflict; stacked on P6b; branch `claude/ben-39-p11-reconstruct`; 2026-12-20)

- **The defect (BO2's finding).** `reconstruction.v4.json` `events` items are record-event.v3 or v4, and its timeline's `event_type` is record-event.v4's enum. A Mode 2 correlation's Record holds `PROPOSAL_RECEIVED` (and may hold `PROPOSAL_DEDUPLICATED`) written at "6.0", so the reconstruction served for it does not validate against its own contract. And `project.go` had no projection for `PROPOSAL_RECEIVED`, so the REQUEST section of a Mode 2 reconstruction was empty (REQ-AUD-003).
- **Red** `32cdf5cf5`: `record/reconstruct/project_mode2_test.go` (a SYNTHETIC Mode 2 span built by the chain's own Body and Hash and verified by `chain.VerifyRows`, no database): the span's majors; REQUEST holds the one `PROPOSAL_RECEIVED` with basis PRINCIPAL_ACTION; its facts are exactly `proposal_id, request_id, agent_id, kid, delegation_ref, capability_id`, even when the stored payload is stuffed with reasoning, signature and token members; the caller's `request_id` is masked and the minted, Record-cited `proposal_id` is served as written; `PROPOSAL_DEDUPLICATED` and `AGENT_KEY_LIST_STATE_CHANGED` are in no section. `project_test.go`'s projection-table name check reads record-event.v6 (every v4 type plus the Mode 2 types) instead of v4. Red for the right reason: REQUEST held 0 items.
- **Green** `20fe0eea8`: `project.go` adds the `PROPOSAL_RECEIVED` projection and `proposal_id` to `idShapes` (common.v3 ProposalId). Facts left out on purpose: every `*_sha256` (the reconstruction's fact pattern refuses a string with a run of five digits, which a hex digest usually holds, and a masked digest is useless; the signature's replay key and the reasoning hash are never served anyway), `key_list_digest`, `key_list_generation`, `assurance`, `agent_verification` (an object; facts are scalars or lists) and `target_ref` (the task card's list did not name it; see the [OPEN] below).
- **My reading of the other two types.** `PROPOSAL_DEDUPLICATED` is timeline-only, as `INPUT_DEDUPLICATED` is; `AGENT_KEY_LIST_STATE_CHANGED` is a control-plane transition written by the core as itself, timeline-only as `KEY_ROTATED` and `CONFIG_CHANGED` are. Nothing in record-event.v6 or reconstruction.v4 asks otherwise.
- **Hand mutants: 12 of 12 killed**, run with `-run 'Mode2|Proposal|TimelineOnly|ProjectionTable'`, a selection that holds no Postgres-backed test and passed unmutated before the first mutant and after the last (script `scratchpad/p11mut/run.py`): no projection; basis RULE; section ACTION; `body_sha256`, `stated_reasoning` or `signature_sha256` served; `kid` dropped; no `proposal_id` shape; the shape's prefix wrong; the deduplication projected into REQUEST; the key-list change projected into AUTHORITY; the type misspelt.
- **Local test baseline.** In `record/reconstruct` 33 Postgres-backed tests fail locally on the base (`schema "pgsodium" does not exist`) and the same 33 by name after the change; with them skipped the package passes. CI runs them.
- **Checks.** gofmt and vet clean; lint OK; `tools.packcheck.test_manifest -k hard_code` OK; codegen `--check` OK (no contract changed). The neutrality guard is rc 1 on the base and after: its one finding over baseline is `services/core/cmd/core/wire_proposals_run_test.go` (`customer`, from P6b), not this change.
- **CONFLICT (the contract part is stopped, not built).** `reconstruction.v5.json` as the card asks (events anyOf record-event.v3, v4 and v6) would add new `$ref`s from a non-legacy schema to `record-event.v3.json` and `record-event.v4.json`, which `contracts/legacy-versions.json` marks legacy (A1383). `contracts/LEGACY.md` lines 15 and 24: a new reference fails, and an `allowed_references` entry "is not a way round it, because the list only shrinks"; "if a legacy version is the only place a definition exists, add the definition to a new version instead". A v3 event's definition (major 3, which the chain still signs for every Mode 1 type) exists only in record-event.v3. So the task card and A1383 conflict. Not built, therefore: `reconstruction.v5.json`, its fixtures, inventory row, legacy entry, regenerated models, and the payload allow-table entries for the three v6 payloads (serving them under reconstruction.v4 would serve `payloads` entries its `PayloadEntry` enum does not define). Alternatives for the Architect: (1) a ruling that a reconstruction contract may reference the record-event majors the chain still signs, recorded as an exception in `legacy-versions.json` and LEGACY.md, then reconstruction.v5 as the card says (common and enums refs moved to common.v3 and enums.v4 where the definitions are the same); (2) a record-event version that restates the v3 and v4 event majors as non-legacy definitions, then reconstruction.v5 references only non-legacy files (a larger contract change); (3) un-mark record-event.v3 and v4 as legacy in `not_legacy` while the chain signs them (their reasons already say the writer still signs v3). Safer reading meanwhile (AGENT-20): no new contract; the served Mode 2 reconstruction still does not validate against reconstruction.v4, as before this change.
- **Not done (file:line).**
  - The contract part above (Architect; then the P11 owner).
  - The UI evidence panel parses `reconstruction.v3` (`ui/src/evidence-panel.ts:34`, `parseReconstructionV3`): its event parser is record-event.v3 (`ui/src/contract_types/reconstruction_v3.ts:134`) and its timeline type is v3's enum (`:93`), so a Mode 2 reconstruction (a "6.0" event, a `PROPOSAL_RECEIVED` timeline line) is refused there. The file is generated (`tools/codegen/ts.json`); owner FE, after the contract.
  - The served body still announces `schema_version` "1.0" (`record/reconstruct/build.go:24`); which reconstruction major a body is was never announced in it, and nothing here changes that.
- **[OPEN] for the Architect.**
  - The basis of a Mode 2 REQUEST item: PRINCIPAL_ACTION (the event's actor is the represented principal; the agent acts under a verified delegation). PERD 32.2's three bases predate Mode 2.
  - Whether `target_ref` (a resource reference, masked like `resolved_target`) belongs in a Mode 2 REQUEST item. Left out here.
  - Mode 2 has no RESOLUTION source: the target is named by the agent, not resolved from candidates.
### 2026-12-20: the history of the unpublished BEN-39 branches was rewritten (before any of them was pushed)

- **Why:** P6's first red (`proposalgateway/gateway_test.go:205`) held a synthetic session reference, `ses_` plus 32 hex digits. The secret scanner's generic-api-key rule reads it as a key, the same trap as the 2026-11-26 lesson in AGENTS §15. Adding the finding to the scanner's ignore file was refused, and is not done.
- **What:** every unpublished BEN-39 branch was rewritten once with `git filter-branch` (P6, P6b, P7, P7b, P10, M2, M3, M4, P11):
  - the value became `ses_` plus 32 `d`s, as main's tests write it;
  - in a second pass, two merge messages without the `BEN-39:` prefix and the trailers were reworded;
  - M4's status line that quoted a flagged annotation was reworded.
- **What did not change:** nothing else. Each branch's tip differs from its old tip only by that one line, its commit count is unchanged, every rewritten commit is re-signed, and every published head (P1a to P5b, P8, P9) is unchanged.
- **The map, old to new (first nine characters):**
  - `02c5c3cf4` → `1d6656217`
  - `0417c221e` → `b4f2d8502`
  - `0522cbac6` → `378f79618`
  - `081eac142` → `7aa7a038b`
  - `108574c3a` → `ca86dbbb5`
  - `114956f3e` → `e666aef9f`
  - `116828f4c` → `116828f4c`
  - `14f902185` → `878ad7ae9`
  - `188391c6b` → `808f103ab`
  - `20fe0eea8` → `fdb82100b`
  - `226207843` → `757b73efa`
  - `246b7deea` → `c8aff3742`
  - `24b02fc6d` → `331035f8a`
  - `26259cc39` → `ffb16c23a`
  - `3085f1a1f` → `081eebbe1`
  - `31afac953` → `7bc4e48a2`
  - `31e6c25f2` → `ad6417f78`
  - `32cdf5cf5` → `4b55af08e`
  - `350effa2f` → `2adaf9132`
  - `352e8f4c2` → `e9737996b`
  - `355388e6f` → `f5df154dc`
  - `3b3a3d4c2` → `fe5b78b18`
  - `3f59d95c0` → `553bd4346`
  - `4024df919` → `733311a46`
  - `48e4cda9d` → `4978fc33f`
  - `4d2e5000e` → `3aaf53240`
  - `4d601ea3a` → `3deff3b29`
  - `522f851af` → `bacd2aedb`
  - `5264a777f` → `e837629cb`
  - `54688be5d` → `d4cb7cce2`
  - `55feb3358` → `65b4996f0`
  - `56f301ecd` → `dfd39ff88`
  - `5eb1b9717` → `e240ac8ab`
  - `70043e4f9` → `fd4b8bf48`
  - `72fbbd16e` → `ad2478243`
  - `7508ce9aa` → `4c05c3008`
  - `762e52635` → `762e52635`
  - `79829dee5` → `287ac4c84`
  - `7a4fecb4f` → `e4e9d2d57`
  - `824524249` → `183b524c9`
  - `84be18140` → `b70a2cc67`
  - `85693833f` → `84d9cf0eb`
  - `871095b8e` → `5163e3d3b`
  - `8910f293a` → `5afd7c694`
  - `8915025a8` → `0da5c00eb`
  - `8b6f855da` → `bb980ec13`
  - `90d9e0cbd` → `e1f92422e`
  - `9678ef838` → `8fd5d2bd2`
  - `9b2eef29d` → `12da7e4f8`
  - `9b7f8ae8d` → `5dabf4ba1`
  - `9d35907dc` → `f2f5919c1`
  - `9ef14049f` → `f322ef738`
  - `ab665410f` → `713eb8a04`
  - `ad4e25034` → `0fe0eeb0a`
  - `b2a28c7f0` → `9a5325c87`
  - `b32035bc8` → `dd87b1cf3`
  - `b3e437fcc` → `2decf12cd`
  - `b70003ed3` → `45edb94f2`
  - `b9b973dc6` → `b247be7b2`
  - `be3c1b525` → `a06a19e46`
  - `c106af277` → `1b07167e5`
  - `c1bd931a7` → `b2a73cf2f`
  - `d25417516` → `9996cb268`
  - `d268c228e` → `dbf9115bf`
  - `d3b6f32df` → `72e4c2abe`
  - `dba4bfa6b` → `628c18e92`
  - `e5c51f432` → `d459252f4`
  - `e84acea1e` → `b78063027`
  - `ef3b544ed` → `9793635c2`
  - `f523140f8` → `c4f7cc1cd`
  - `f85ab3b10` → `aa3a7fc25`
  - `fd73422a5` → `e3da3fe10`

### P6, 2026-12-20: the actor of a proposal's v3 events (found by the P7b review)

- **Defect:** `proposalgateway/admit.go` `actorOf` wrote INTENT_ADMITTED and INTENT_REJECTED_AT_GATE (record-event.v3 types, written at 3.0) with the v6 spelling of the end user's kind. `chain.VerifyRows` refuses it, so every Mode 2 admission and every gate refusal would have failed in a real Record, and the refusal would have come back UNDETERMINED. Local runs could not show it: no Record append works here (`pgsodium`).
- **Red** `9996cb268`: `proposalgateway/actor_test.go`, a row built with the chain's own Body and Hash and checked by `chain.VerifyRows`.
- **Green** `1b07167e5`: `actorOf` uses `chain.StoredKind`, as `cmd/core/gatewayidentity.go` does for Mode 1. The two admission tests that asserted the v6 spelling now assert the stored one.
- **Mutant:** `chain.KindOfStored` in place of `chain.StoredKind` (the build holds) is killed by the new test and both admission tests. The unmutated selection passes.
- **Lesson for the mutant runs:** a mutant that breaks the build is not a kill. An audit of every earlier mutant script for this is running; its result goes in the final report.

# Session 2026-12-20 05:00 WAT · BEN-39 (the hand-mutant audit)

## Session summary
- What changed: an independent re-run of every hand-mutant script on its branch (424 mutants; report kept outside the repository). It found 20 kills, 16 unique, that were build failures, not test failures (an unused variable or import, one syntax error), and 9 survivors. Each build-failure mutant was re-written so it builds; 14 of the 16 are then killed. The two that survive join the 9, so 11 survivors in all. Each is now either killed by a new test or shown equivalent:
  - **killed by a new test:**
    - p6#32: `proposalgateway/admit.go:88`, the gate's own SESSION_INVALID; `TestTheGatesIncompleteSessionIsNotARecordedRejection`, P6 `ec4e0c29a`.
    - p6b#32: `cmd/core/recorder.go:61`, the tenant-name check of `ProposalsFor`; `TestAProposalStoreIsNeverFoundUnderANameThatIsNotATenantID`, P6b `05ca8a7bf`.
    - p8#18: `tools/packcheck/checks.py:1637`, the registration of `check_required_assurance`; `test_the_whole_check_refuses_a_fault`, P8 `94c82fc92`.
    - m4#20: `demo/driver.py:196`, the report's scrub; `test_a_secret_in_an_answer_is_scrubbed_from_the_report`, M4 `12bc8889e`.
  - **equivalent (kept as defence in depth, no test can tell the mutant apart):**
    - p2#12 `edge/agentkeys/list.go:159`: `Parse` applies the same cap again (list.go:170).
    - p3#20 `edge/session/agent.go:133`: `noRepeatedMembers` already refuses trailing data with the same decoder (agent.go:169-170).
    - p4#11 `edge/agentkeys/reload.go:268`: a `List` comes only from `Parse`, which refuses a dangling key (list.go:205).
    - p6b#19 `cmd/core/wire_proposals_view.go:121`: a nil payload still fails the empty decision id (:59) or the empty verdict (:79) check.
    - p6b#21 `cmd/core/wire_proposals_run.go:73`: `AgentSession.Complete` checks the issuer with the same pattern (understanding/gate.go:85, :116).
    - p10#9 `scripted/wire.py:120`: 86 base64url characters always decode to 64 bytes.
    - m3#29 `scripted/mcpcases.py:113`: every required kind is in `DECLARABLE`, so another kind fails the equality check (:131).
  - Two mutants no longer apply because the code moved: p4#19 and p6b#16.
  - The p6 scripts ran the whole package with no `-skip`, and their baseline fails locally on two pgsodium tests. Every kill was re-run with those two skipped, and all hold.
- Why: a kill counted from a build failure proves nothing (AGENTS §12, the hand mutants).
- Risks, and how they are contained: the earlier mutant counts in this file and in the PR bodies included those build failures. The corrected counts are the audit's. The PR bodies are updated at each branch's next push.
- Tests added: the four above (INV-12, REQ-SEC-004, REQ-TRU-011, REQ-TRU-009, AGENT-13).
- Regression cases added: none (no defect in the code; the gaps were in the tests).
- Debt entries: none.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: a hand mutant counts as killed only on a `--- FAIL` (or a Python test failure), never on `[build failed]`; check the baseline of each selection first.
- Do not touch: integ/gw1, noema#1516.

# Session 2026-12-20 06:30 WAT · BEN-39 (P6b: STEP_UP fails closed)

## Session summary
- What changed: P8 built `confirm.RequiredAssurance`, `confirm.CheckAssurance` and `trustpack.StepUpActorKinds`, and left their call sites to P5 and P6. P6b wired the SELF rule at T13 but not STEP_UP, so a pack's STEP_UP rule was read by nothing (fail-open, latent: no pack sets one, A1557). Now:
  - `cmd/core/wire_decisions_confirmations.go`: `packConfirmationPolicy` reads `StepUpActorKinds` and passes the capability's kinds in `ConfirmationTerms.StepUpKinds` (a copy).
  - `orchestrator/portadapters/trust/confirmations.go`: `Status` calls `stepUpMet` before it asks for a request or reads the store. The requester's kind is AGENT for an agent's intent. A person's intent has no kind, never read as HUMAN. Nothing in production earns STEP_UP (TRU-15's evidence check has no caller), so a requirement is refused with `confirm.ErrAssuranceNotMet`: no request is made and no answer is given. T13 ends UNKNOWN, as for SELF. A kind outside the contract is `confirm.ErrActorKind`.
  - Red `81d6e0507`, green `534224701`.
- Why: A1557 and REQ-TRU-009, fail closed. The P8 card's "fail-closed STEP_UP" had no call site.
- Risks, and how they are contained: when TRU-15's check gets a caller, the check moves to the approval's evidence (the earned value stops being nothing); until then every confirmation such a rule governs is refused. The real pack names none (`TestTheConfirmationTermsCarryThePacksStepUpKinds` asserts it).
- Tests added (REQ-TRU-009, INV-25, AGENT-16):
  - `TestAStepUpRequirementForAnAgentIsRefusedBeforeAnyRequestOrAnswer` (no request, an open request, an accepted answer; no store read);
  - `TestAStepUpRequirementForAnotherKindOrNoneLeavesTheConfirmationAsItWas`;
  - `TestAStepUpListOutsideTheContractIsAnErrorNeverARequest`;
  - `TestTheConfirmationTermsCarryThePacksStepUpKinds` (a pack with the rule through an overlay of the real pack folder, and the real pack).
- Hand mutants, 6 of 6 killed by a test failure (each build checked):
  - the refusal ignored;
  - the agent read as HUMAN;
  - earned equal to required;
  - the check moved after the store read;
  - a kind error ignored;
  - the terms read for another capability.
  - The selection `-run 'Status|StepUp|NewRequestFor'` passes unmutated with the one pgsodium test skipped (`TestARequiredSlotWithNoStatusIsResolvedOnlyWhenItIsAReference`).
- Local checks: `cmd/core` has the same 22 local failures (compared by name), the neutrality guard is unchanged (exit 0, the same counts) and the hard-code guard is OK.
- Not done:
  - `cmd/core/confirmations_route.go:172` still records an approver's answer with `confirm.Resolve` and never reads the requirement. No grant can follow, because `Status` refuses first. Whether the route should also refuse to record the answer is a question for SR.
  - `ResolveFor` and `CheckEvidenceFor` (P8) still have no production caller. T13's `CheckRequirementFor` makes SELF for an agent unreachable.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: when TRU-15's evidence check gets a production caller, pass the approval's earned assurance to `stepUpMet` in place of nothing.
- Do not touch: integ/gw1, noema#1516.
- P6b's pull request: https://github.com/Noemai-org/noema/pull/1589 (draft, stacked on #1588). In CI, the first red push (`081eebbe1`) failed in `static` for the right reason (the greens' symbols undefined, e.g. `orchestrator.ProposalTurn`, `investigations.ConfirmProposalWith`, `RunRequest`). The STEP_UP red (`81d6e0507`) failed in `static` for the right reason (`ConfirmationTerms` has no `StepUpKinds`). The head's CI result is in the PR body.

# Session 2026-12-20 06:45 WAT · BEN-39 (P11: the hand-mutant audit)

## Session summary
- What changed: an independent re-run of P11's hand mutants, where a kill counts only on a test failure. Result: 12 of 12 killed, each by a test failure; the script's classifier would have counted a build failure as a kill, and none occurred.
- Tests added: none. Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
# Session 2026-12-20 07:15 WAT · BEN-39 (P6b: one parser of the intent reference)

## Session summary
- What changed:
  - P6b's head `9cf74a45d` failed in CI (`tests (2)`, job 156073934523): `TestNoSecondParserOfTheIntentReferenceExists` (CON-08, A337) found two copied patterns of the intent reference, in `cmd/core/wire_proposals_run.go` and `orchestrator/runproposal.go`. That guard was not in the local selections. The fix (`d77589d9e`) reads the reference with `contracts.ParseIntentRef` and requires version 1 (A1490 D6) in both places.
  - A new case refuses a later intent version before the store (`cmd/core`). The orchestrator already had one.
  - Hand mutants:
    - the version check in each place is killed, written to build: the natural edit leaves `version` unused and does not build, so it is not counted.
    - the parse error ignored in `orchestrator/runproposal.go` is equivalent, because a failed parse gives version 0.
- Why: AGENTS §8, the bug order. The reproduction is the CON-08 guard, already in the repository and seen failing in CI; the regression case is that guard plus the new version case.
- Risks, and how they are contained: before the next push the whole `services/core` suite is run locally, and every failure is checked to be a local pgsodium one.
- Tests added: the version case (REQ-API-001, A1490 D6). Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: run `go test ./...` in `services/core` before a push, not only the task's own selection.
- Do not touch: integ/gw1, noema#1516.

# Session 2026-12-20 10:00 WAT · BEN-39 (P11: the pull request)

## Session summary
- What changed: P11's pull request is https://github.com/Noemai-org/noema/pull/1594 (draft, stacked on #1589), with the red `4b55af08e` pushed alone before the green; its link and the CI results are in the PR body. P6b's later changes (the STEP_UP wiring and the one intent-reference parser) are merged in. The CONFLICT on reconstruction.v5 against A1383 stands and is in the PR body.
- Tests added: none in this session. Debt entries: none. Conflicts raised: none new.

## Pre-work for the next agent
- Do not touch: integ/gw1, noema#1516.
# Session 2026-12-26 12:30 WAT · BEN-39 · case 35's refusal found and fixed (BO2, A2250)

## Session summary
- What changed (PR links): noema#1589 (the builder and its wiring) and noema#1592 (the GW1 bindings).
- Why: A2250. Run 51774892399's artifact was downloaded, and its `core.log` records the step 0 refusal as `INTENT_INVALID` (`corr_01M3VA0NSG8FHPSV4KMNJAT0CR`). The harness dropped no id: the core refused the proposal, so no id was ever returned. The cause is in the core's builder and in the binding.
  1. **Core:** the builder refused every write node of the pack with `NO_CAPABILITY_SLOT`. Those nodes name no capability slot; Trust reads them as asking for their own graph's one write (A1390, A1394). The builder now reads the same answer (`WithOwnCapability`, wired from `ownCapabilityFrom`: the route's pack for a tenant bound to a set, the process's pack otherwise) and builds a proposal only when it names exactly that write. Any other capability, and a node with no single write, stays `NO_CAPABILITY_SLOT`.
  2. **Binding:** each hold target sent `params: {original_ref}`. That is the action graph's parameter, filled from the subject slot, not a slot of the intent node, so the builder would refuse it with `UNKNOWN_PARAM`. The bindings now send `{}`.
- Risks, and how they are contained: the change admits no capability the agent did not name, because Trust asks for the same write the builder checked. Without Trust wired, nothing is answered and the old refusal stands.
- Tests added (REQ, INV, US or EC IDs): `TestAProposalNamingItsNodesOwnWriteIsAdmitted`, `TestAProposalWithAParameterThatIsNoSlotIsStillRefused` and `TestTheOwnWriteIsReadFromTheSamePackTrustReads` (cmd/core); `TestANodeWithNoCapabilitySlotIsBuiltOnlyForItsOwnWrite` and `TestWithOwnCapabilityLeavesTheOriginalBuilderUnchanged` (understanding/proposal); `test_gw1_binding_params` (#1592). REQ-TRU-011, REQ-INT-001; INV-01, INV-02, INV-14.
- Mutants caught: an equality test that is not an equality, an own write always granted, the copy made in place, and the router branch skipped.
- Regression cases added: the red tests above. Debt entries: none. Conflicts raised: none.
- Not fixed here: the two US18 tests of `cmd/core` fail with 503 at this PR's head before the change too. That is the known US18 red on this PR.

## Pre-work for the next agent
- Exact next step: one more agent-positive run of `bench-gw1-stack` on #1592's branch (A2250 step 5). Case 35 and the hostile set stay NOT PROVEN until then.
- Open questions (owner): none.
- Files to read first: `services/core/understanding/proposal/builder.go`, `services/core/cmd/core/wire_proposals_compose.go`, `services/core/orchestrator/portadapters/trustpack/pack.go` (OwnCapability).
- Do not touch: other agents' branches.

# Session 2026-12-27 · BEN-39 · reconstruction.v5 as its own contracts change (Founder wave, BO2 part 0 item 4)

## Session summary
- What changed: `reconstruction.v5` (schema, fixtures, inventory and legacy notes, generated Go and Python types, shape-refusals list) leaves #1594 and ships alone, so it can merge first as a contracts change. #1594 keeps the view that writes the bodies and the golden-body tests (`tools/contracts/test_ben39_p11_goldens.py`).
- Why the move was needed: main's `reconstruction.v4` gained record events since v5 was cut (CAP-01's `CIRCUIT_STATE_CHANGED`, the 4.6 to 4.13 minors), so v5 no longer equalled v4 plus the Mode 2 changes and #1594's `contracts` check failed (`test_v5_is_v4_with_only_the_mode2_changes`, `test_v4_is_not_edited`). v5 is regenerated from main's current v4 by the same transform the test applies. No pinned contract is edited: `reconstruction.v4.json` is untouched; the test's pinned hash now names the bytes on main.
- Tests: `tools/contracts/test_ben39_p11.py` (v4 not edited; v5 is v4 with only the Mode 2 changes; the legacy references). 1009 `tools/contracts` tests pass; codegen-check and lint pass; the neutrality guard passes.
- Not done: the golden-body tests need the Go view (#1594).

## Pre-work for the next agent
- Exact next step: #1594 merges this branch, takes the goldens test file from its own branch, and regenerates the UI types.
- Do not touch: `contracts/schemas/reconstruction.v4.json` (pinned).

## CONFLICT DETECTED, 2026-12-27 · UI root for reconstruction.v5 (REQ-UI-001, INV-02, AGENT-27)
- Affected: the UI reading `reconstruction.v5`; `tools/codegen/test_codegen.py::test_the_front_end_bundle_holds_only_what_a_root_reaches`.
- Evidence: main's `record-event.v6` now references the core reason codes (`CoreReasonCode`). With `reconstruction.v5` as a UI root, `ui/src/contract_types/record_event_v6.ts` and `enums_v3.ts` carry `CoreReasonCode` into the client bundle, and the test above fails (the internal reason-code names must not ship, SoT INV-02, REQ-UI-001).
- Safer reading applied: the UI root and the UI's v5 types are taken out of this PR (`ui/` and `tools/codegen/ts.json` as on the base). The core view, the schema and the golden tests stay. The evidence panel stays on v4 until the contract keeps reason codes out of what the UI reaches.
- Alternatives: (a) a UI-facing reconstruction.v5 view that omits payload kinds holding core reason codes; (b) the generator emits only the event types the UI root names; (c) accept the names in the bundle (needs a Founder ruling; weakens the test).
- Blast radius: the evidence panel's Mode 2 display. Decision required: Architect, which of (a) or (b).

# Session 2026-12-27 · BEN-39 · P11, the Founder's correction on #1594 (SR's two blockers; option (b) in part)

## Session summary
- Done, with evidence:
  - `benchmark/runner/reconstruction.py` read only v4 and v3, so the runner refused the v5 body the core now serves. It reads `reconstruction.v5` for a body whose `schema_version` is major 5 and keeps A1260's rule for any other (`VersionFive` in `benchmark/runner/test_reconstruction.py`: red on `events/0/actor ... is not valid under any of the given schemas`, green after; a hand mutant that validates v5 against v3 is caught).
  - `governed_body.v4.json` conflicted with main. Cause: this PR serves `schema_version` 5.0 (A1681), main's golden says 1.0. Resolved by taking main's file and regenerating it with the golden test's own `-update`; the only difference from main's file is `/schema_version: 1.0 -> 5.0` (checked member by member).
  - Merged `main` (591cd4875) for the conflict.
- NOT done, and why (AGENT-20, stop condition "unsure"): "v5 carries the five events with no core reason code, and the view refuses `POLICY_EVALUATED` in a v5 body". Two things in it I cannot read without guessing:
  1. which five event types. `record-event.v6` adds three Mode 2 types (`PROPOSAL_RECEIVED`, `PROPOSAL_DEDUPLICATED`, `AGENT_KEY_LIST_STATE_CHANGED`); I cannot find a set of five in the contracts or the status files.
  2. whether the refusal applies to a Mode 1 body too. This PR serves v5 for both modes (A1681), and Mode 1 reconstructions that hold a `POLICY_EVALUATED` event exist today (`payload_policy_test.go`). Refusing it in every v5 body would make those correlations unreadable, a regression, not a fail-closed.
  The UI root stays out (the CONFLICT block of 27 Dec stands). Nothing was built for this part.
- Not run locally: the database-backed reconstruct tests need `pgsodium` (36 fail on main here, 37 before the golden fix, 36 after: no new failure). CI is the evidence for those.
- Debt entries: none.

## Pre-work for the next agent
- Exact next step: the Architect or Founder names the five event types and says whether the `POLICY_EVALUATED` refusal is for Mode 2 bodies only; then a red test in `record/reconstruct` first. The UI-facing view (alternative (a)) is its own PR afterwards.
- Files to read first: `contracts/schemas/reconstruction.v5.json`, `services/core/record/reconstruct/project.go`, `payload_allow.go`.

## Merge of main into the Mode 2 run branch (28 Dec 2026, BO2, A2199 standing authority)
Main moved by SEC-21 (#1896, signed confirmation requests), the follow-up and waits work, PCK-06 and EXE-16 (the case system left the core). The conflicts and how each was settled:
- `wire_decisions_confirmations.go`: both sides kept: the policy carries main's `confirmed` packet and this branch's `stepUp` kinds, and the terms carry both.
- `wire_gateway_start.go`: main's `enqueue(job) (taken, err)` is the one hand-over; this branch's `submit(job) error` is a thin wrapper over it; a job carries `do` (Mode 2's run) or `follow` (INP-01), each handled in `run`. The duplicate `starter` field is one field.
- `compose.go`, `compose_surfaces.go`, `compose_writepath.go`, `execution_side.go`: both sides' fields kept. The case system's escalation plumbing is gone with main; Mode 2's ingress and `modeTwoHandler` are placed after `rw.plug`.
- The confirmation-route tests take main's signed-request fixtures (`requestSignature`, the verifier) and this branch's requester-kind fixtures (the admitted intent the request names, `kindStores`); the signature covers the same intent id the row carries.
- **A change of behaviour that follows main's ruling, for SR to read:** main's EXE-16 removed the epoch reader (`packParts.Epochs`, `wire_epoch.go`; A2309). Mode 2's `proposalPacks.EpochOf` read it. It now answers the creation epoch (`intentstore.CreationEpoch`), which is what Mode 1's Interpreter gives a subject with no epoch port, so a later intent about a subject keeps the first one's key. The test that read epoch 3 and an unreadable epoch (A520) is replaced by one that asserts the creation epoch for a subject; the test of the unsubjected case is unchanged. No other test was removed or weakened.
- `renamedPack` of main's `approval_packs_test.go` and this branch's helper had one name; this branch's is `renamedComposePack`.
- Checks: `go vet ./...` clean; lint, the neutrality guard and the hard_code test pass; the guard tests of the composition pass. The database-backed tests of `cmd/core` and `proposalgateway` cannot run here (no `pgsodium`); CI is the evidence.

# Session 2026-12-28 · BEN-39 · IO (noema#1589: SR2's survivors and carried note; the base and `main` have moved)

## Session summary
- What changed (PR noema#1589): `understanding/proposal/builder.go` (a Party surface form that holds an invisible format character, `unicode.Cf`, is refused as PARAM_VALUE, as a control character already was; SR2's and SR's carried note on `builder.go:318`) and two tests of `submit` itself. Red `5618c1777`: `TestA2277ACounterpartyWithAnInvisibleFormatCharacterIsRefused` (first failing assertion: `builder_party_format_test.go:23: left-to-right isolate: err = <nil>, want PARAM_VALUE`; red not observed in CI: queue, A770). Known cost: a name that holds a zero-width non-joiner or joiner is refused too, which fails closed; a pack owner can ask to allow them.
- SR2's surviving mutant (the closed check inside `submit` is not covered because `Start` checks `isClosed()` first): `TestSubmitRefusesAJobAfterTheShutdownBegan` and `TestSubmitTakesAKeyThatIsInFlightWithoutRunningItTwice` call `submit` itself. The mutant "closed check off" now fails the first (it sends on a closed queue and panics). No product change.
- Not done, and why: merging `claude/ben-39-p6-routes` (#1588, which merged `main` at `42f76176a`) and `main` (#1830 is on it) into this branch conflicts in 11 files of `cmd/core` (`compose.go` 6 hunks, `wire_gateway_start.go`, `execution_side.go`, `compose_writepath.go`, `wire_decisions_confirmations.go`, tests): both sides restructured the same functions (`plugEscalationPlan` and `rw.plug`; `submit` and main's `enqueue` with a `taken` result; `StepUpKinds` and `Packet` in the confirmation terms). That is a conflict in meaning in Tier 1 wiring; the owner resolves it and SR reads the result (A1224). IO did not guess.
- Tests added (REQ-INP-003, REQ-API-001): the three above. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: BO2 merges `origin/claude/ben-39-p6-routes` and `origin/main` into this branch (no rebase) and resolves the 11 files; SR re-reads the non-test logic.
- Do not touch: the Founders' limit values.
<<<<<<< HEAD

# Session 2026-12-28 · BEN-39 · IO (noema#1594: SR2's conditions)

## Session summary
- What changed (PR noema#1594): `origin/claude/ben-39-p6b-run` (#1589, whose head moved to `de33bb1b6` on 28 Dec) is merged in; the one conflict, in this file, keeps both sides. No code of this PR changed.
- SR2's condition 2 (merge `main` and regenerate the golden `record/reconstruct/testdata/governed_body.v4.json`, identifiers only, A752): not done. Merging `main` into this branch conflicts in 16 files: the 11 `cmd/core` files that conflict in #1589 (so it has to follow #1589's merge with `main`), and also `benchmark/runner/reconstruction.py`, `contracts/INVENTORY.md`, `internal/contracts/registry_gen.go` and the golden. The generated registry and the golden cannot be regenerated before the contracts side is resolved. Owner: BO2, after #1589.
- SR2's condition 1 (the Architect's ruling (a) or (b) of the CONFLICT block on the UI for `reconstruction.v5`; the PR that brings the UI back restores the two A1681 tests): not fixable by IO. The PR must not be cited as covering REQ-UI-003 for Mode 2 until the ruling.
- Conflicts raised: none new. Debt entries: none.

## Pre-work for the next agent
- Exact next step: BO2 resolves #1589 against `main`, then merges it here, regenerates the golden with `-update` (identifiers only), and SR reads the schema and generated code.

- Also (CI on the merge of #1588's own fix): `obs06_wiring_test.go` names Mode 2's edge appender (`wire_proposals_mount.go`) in the list of appenders that are not observed, as on #1588. The guard still fails for any new unnamed appender.
=======
## Merge of main (G2-core, noema#1830), 28 Dec 2026 (BO2, A2199 standing authority)
- Main edited `reconstruction.v4.json` (REC-19: the TRUST_REFUSED and EXPLANATION_RENDERED payloads are served as a choice; TransactionClassification takes enums.v3 as well). v5 is v4 with only the Mode 2 changes, so it takes the same two changes: made by a three-way merge of the old v4 (moved to v5's references), this PR's v5 and the new v4 (moved), no conflict; `test_v5_is_v4_with_only_the_mode2_changes` passes unchanged. The v4 pin in `test_v4_is_not_edited` names the bytes main now holds (this PR does not edit v4).
- CI on `c89eb10eb` failed `contracts` (fixtures): the three `text_fact_with_*` invalid fixtures are now rejected by `pattern` at `sections/11/items/0/facts/text` and not by a `oneOf` branch, because v4's change put the pattern on the property. They are still rejected, for a more specific reason; their expectation moves from `oneOf` to `pattern`. Checked by running the validator on each file (keyword `pattern`, path `.../facts/text`).

## SR's conditions on #1952 and the ruling on the UI root (28 Dec 2026, BO2)
- **The ruling (the Founder, 27 Dec 2026, option (b) of the CONFLICT block on noema#1594):** `reconstruction.v5` carries the events that hold no core reason code: the timeline and the payload entries name every type of record-event.v6 except `POLICY_EVALUATED`, whose payload holds core reason codes that the client bundle must never reach (REQ-UI-001, INV-02). Red `b4d371ccd` (`test_v5_refuses_a_policy_evaluated_entry_and_names_none`, and the pin test of AGENT-15 which now takes that one change into account) failed on the old schema at `a POLICY_EVALUATED entry must not validate under v5`; the green removes the type from both enums and its payload mapping (20 lines deleted, nothing else changed in the schema). The Go view that refuses to build such a body, and the UI-facing view of v5, are other pull requests (noema#1594 and its follow-up).
- **SR condition 2:** the migration note, `LEGACY.md`, `legacy-versions.json` and the schema's description no longer say the core serves major 5 or that the panel reads it. They say this PR adds the contract beside v4, nothing serves it yet, and which pull request moves each reader. The Tests line names only this PR's test.
- **SR condition 3:** A1681 is on docs `main` (`docs/decisions/DEC-2026-12-21-rulings-a1674-a1688.md`, section 9).
- Checks: `make codegen-check`, 1048 contract tests, `tools/contracts/validate.py`, lint and the neutrality guard pass.

# Session 2026-12-28 · BEN-39 · review sweep on noema#1952 (IO sub-agent)

| finding | reviewer, head | state | resolution |
|---|---|---|---|
| The migration note, `LEGACY.md` and the `legacy-versions.json` reason say the core serves major 5 and the panel reads v5, and name tests this change does not carry (AGENT-15: the note must be true at merge) | SR, `f7203bcee`, condition 2 | fixed | red `18ce73c33` (`TheMigrationTextsDescribeThisChange`: 2 failures, first `README migration note says 'serves major 5' but build.go still serves major 1`), then the texts say what this PR is: a contract beside v4, nothing serves it until noema#1594 |
| Confirm A1681 is on docs `main` | SR, item 3 | confirmed | `docs/decisions/DEC-2026-12-21-rulings-a1674-a1688.md` on docs `main` |
| Fixtures sampled by name; no test that the v5 shape is what the core serves | SR, items 4 and 5 | OPEN | the view and its golden tests stay in noema#1594 (owner BO2) |
| The new text test lifts itself when `build.go` serves major 5 (`SchemaVersion` starts with 5), so #1594 must restate the note when it moves the view | note | OPEN | owner BO2 |
- Main moved again (CON-10 minor 4.15 edits `reconstruction.v4.json`: the TRUST_REFUSED and EXPLANATION_RENDERED payloads are the `*ServedPayload` forms). v5 takes the same two changes by a three-way merge (base: v4 at `bc0c57e76`, theirs: main's v4, ours: v5), reading the definitions from record-event.v6 as before; the v4 pin in `test_ben39_p11.py` moves to main's bytes. 1067 `tools/contracts` tests pass; codegen check OK.

## #1952 attack pass: the timeline entry alone (28 Dec 2026, BO2)
- **The Founder's probe:** changing only a timeline entry's `event_type` to POLICY_EVALUATED validated with 0 errors, because `TimelineEntry.event_type` referenced every record-event.v6 type. Red `test_a_timeline_entry_alone_of_policy_evaluated_is_refused` failed with `a POLICY_EVALUATED timeline entry validated with 0 errors`; green: `TimelineEntry.event_type` is `allOf [RecordEventType, not const POLICY_EVALUATED]`, and the payload entry's enum already lacks it.
- **What I tried against it:** timeline alone; payload entry alone; both with a real PolicyEvaluated payload; the v6 payload definition no longer reachable (`PolicyEvaluatedPayload` absent from the schema text); the pin test still proves v5 differs from v4 in nothing else. `tools/codegen/shape_refusals.json` regenerated (one fixture is now refused by the schema instead).
- Checks: `make codegen-check`, 1069 contract tests, `validate.py`, lint, neutrality guard.
>>>>>>> origin/claude/ben-39-p11a-reconstruction-v5

## #1594 settles on v5 (28 Dec 2026, BO2)
- **The ruling:** after the Founder's order, #1594 merges main and #1952 and settles on v5. The CONFLICT I raised (one `Build` for every correlation, and every governed correlation holds a `POLICY_EVALUATED`) is settled by the smallest safe reading: the view builds **no timeline or payload entry** for `POLICY_EVALUATED` (the event itself stays in `events`, the chain's own record, and in the POLICY section's facts as before). Nothing is refused, so no correlation becomes unservable; the A2354 UI-facing view is a named follow-up in its own PR.
- **Red `policy_not_in_v5_test.go`** failed on the old view (the timeline and the payloads named the type); the green skips the type in `assemble`. Four older tests that expected the type served now expect it absent (payload counts, the two policy-payload tests, the policy-gain test); the two goldens (`governed_body.v4.json`, `payloads_served.json`) are regenerated with `-update` and now differ by exactly the dropped entries; `test_rec19` expects the v4 payload set minus that one type.
- **Attack pass:** timeline and payload entry absent for versions 3.0 and 4.10 and for a payload that is not of the contract; the event still in `events`; `make codegen-check`, 1073 contract tests, vet, lint, neutrality. Not run here: the database tests (no pgsodium).
- **Still named, not done:** the OPEN entry for `PROPOSAL_RECEIVED` basis `PRINCIPAL` belongs in `docs/open-decisions.md` (a docs PR); Codex's compatibility matrix (v3/v4/v5/v6) and the proof that an identifiers-only request cannot read another principal's data; the 10,248-line invalid fixture comes from #1952.
