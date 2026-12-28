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

# Session 2026-12-27 · BEN-39 · reconstruction.v5 as its own contracts change (Founder wave, BO2 part 0 item 4)

## Session summary
- What changed: `reconstruction.v5` (schema, fixtures, inventory and legacy notes, generated Go and Python types, shape-refusals list) leaves #1594 and ships alone, so it can merge first as a contracts change. #1594 keeps the view that writes the bodies and the golden-body tests (`tools/contracts/test_ben39_p11_goldens.py`).
- Why the move was needed: main's `reconstruction.v4` gained record events since v5 was cut (CAP-01's `CIRCUIT_STATE_CHANGED`, the 4.6 to 4.13 minors), so v5 no longer equalled v4 plus the Mode 2 changes and #1594's `contracts` check failed (`test_v5_is_v4_with_only_the_mode2_changes`, `test_v4_is_not_edited`). v5 is regenerated from main's current v4 by the same transform the test applies. No pinned contract is edited: `reconstruction.v4.json` is untouched; the test's pinned hash now names the bytes on main.
- Tests: `tools/contracts/test_ben39_p11.py` (v4 not edited; v5 is v4 with only the Mode 2 changes; the legacy references). 1009 `tools/contracts` tests pass; codegen-check and lint pass; the neutrality guard passes.
- Not done: the golden-body tests need the Go view (#1594).

## Pre-work for the next agent
- Exact next step: #1594 merges this branch, takes the goldens test file from its own branch, and regenerates the UI types.
- Do not touch: `contracts/schemas/reconstruction.v4.json` (pinned).

## Merge of main (G2-core, noema#1830), 28 Dec 2026 (BO2, A2199 standing authority)
- Main edited `reconstruction.v4.json` (REC-19: the TRUST_REFUSED and EXPLANATION_RENDERED payloads are served as a choice; TransactionClassification takes enums.v3 as well). v5 is v4 with only the Mode 2 changes, so it takes the same two changes: made by a three-way merge of the old v4 (moved to v5's references), this PR's v5 and the new v4 (moved), no conflict; `test_v5_is_v4_with_only_the_mode2_changes` passes unchanged. The v4 pin in `test_v4_is_not_edited` names the bytes main now holds (this PR does not edit v4).
- CI on `c89eb10eb` failed `contracts` (fixtures): the three `text_fact_with_*` invalid fixtures are now rejected by `pattern` at `sections/11/items/0/facts/text` and not by a `oneOf` branch, because v4's change put the pattern on the property. They are still rejected, for a more specific reason; their expectation moves from `oneOf` to `pattern`. Checked by running the validator on each file (keyword `pattern`, path `.../facts/text`).

## SR's conditions on #1952 and the ruling on the UI root (28 Dec 2026, BO2)
- **The ruling (the Founder, 27 Dec 2026, option (b) of the CONFLICT block on noema#1594):** `reconstruction.v5` carries the events that hold no core reason code: the timeline and the payload entries name every type of record-event.v6 except `POLICY_EVALUATED`, whose payload holds core reason codes that the client bundle must never reach (REQ-UI-001, INV-02). Red `b4d371ccd` (`test_v5_refuses_a_policy_evaluated_entry_and_names_none`, and the pin test of AGENT-15 which now takes that one change into account) failed on the old schema at `a POLICY_EVALUATED entry must not validate under v5`; the green removes the type from both enums and its payload mapping (20 lines deleted, nothing else changed in the schema). The Go view that refuses to build such a body, and the UI-facing view of v5, are other pull requests (noema#1594 and its follow-up).
- **SR condition 2:** the migration note, `LEGACY.md`, `legacy-versions.json` and the schema's description no longer say the core serves major 5 or that the panel reads it. They say this PR adds the contract beside v4, nothing serves it yet, and which pull request moves each reader. The Tests line names only this PR's test.
- **SR condition 3:** A1681 is on docs `main` (`docs/decisions/DEC-2026-12-21-rulings-a1674-a1688.md`, section 9).
- Checks: `make codegen-check`, 1048 contract tests, `tools/contracts/validate.py`, lint and the neutrality guard pass.
