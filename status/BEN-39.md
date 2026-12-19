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
