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
