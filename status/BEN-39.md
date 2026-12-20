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
