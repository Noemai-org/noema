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

# Session 2026-12-18 20:54 WAT · BEN-39 (BO2, Phase 0: read-only audit and design)

**Gate (Architect ruling A1490, relayed in chat; not committed in `docs` at docs `fad2c54`):** no implementation until the Architect confirms that GW1 passed. At docs `fad2c54`, `docs/poc/execution/gates/GW1.md` says "GW1 OPEN" and "not yet run". **GW1 has not passed.** This section changes no code, contract, pack, deploy path or workflow. It builds nothing: no agent key registry, no gateway, no MCP adapter.

**Read (repository, not memory):**
- docs `fad2c54`:
  - SoT v1.16: BD-13, §16 (D29), §18.3, §43.2a, AGENT-09, AGENT-10, AGENT-14, AGENT-15, INV-01 to INV-03, INV-07, INV-12, INV-17, INV-25, INV-31, INV-37.
  - PERD v1.36 (a draft) and v1.23 (the last version in force): §16, §36.1, REQ-TRU-011, §72, §73.
  - `conflicts-register.md`; `DEC-2026-12-09-horizontal-neutrality` (A1058, A1066); `DEC-2026-12-17-rulings-a1435-a1439` (A1437); plan v1.50, the BEN-39 row.
- noema `5848e8d7`:
  - contracts: `enums.v3`, `common.v2`, `intent-object.v4`, `errors.v4`, `record-event.v5`.
  - code: `edge/session`, `inputgateway`, `cmd/core`, `trust/confirm`, `trust/intake`, `execution/*`, `migrations/0049`, `0055` and `0059`, `platform/crypto`, `platform/slotkey`.
  - status files: CON-09, EXE-11, TRU-15.
- **Help used:** a read-only search subagent swept the code for the audit. I re-read its key lines myself (session.go:60-70, gateway.go:150-210, messages_route.go:44-52, gate.go:323-326, confirm.go:150-155, steps_t10_t12.go:488-494, 0049:222-228, spend.go:99-102, crypto.go:156-174, and the callers of `NewRates` and `effect_slot_release`). Lines not re-read are marked "(sweep)".

## Step 1: conflict check

**Result: CONFLICT DETECTED.** I do not decide it (AGENTS §2, conflict procedure). It is not in `conflicts-register.md` or in PERD §72 (searched for "Mode 2", "MCP" and "agent gateway").

**Why I cannot show that there is no conflict.**
- **What the SoT orders.** SoT v1.16 orders BEN-39 to be built after G1 and GW1, "plain API first and then MCP" (BD-13; §16, the decision paragraph; POC-FR-16). SoT §16 names MCP as one way a Mode 2 caller may arrive.
- **What the PERD still says, in both versions read.** No PERD version was re-issued for A1058's §16 or §73:
  - PERD v1.23 §16 (line 933) and v1.36 §16 (line 1043) list "Agent builder, MCP server product, agent gateway, …" as "Not our product".
  - The same tables (v1.36 line 1040) list "Mode 2 integration" as not in the POC.
  - PERD §73 puts "Mode 2 contract and integration" in Phase 4 (OD-15).
  - REQ-TRU-011 says "The POC implements only MODE_1 … At runtime, MODE_2 is REJECT `MODE_NOT_ENABLED` [REC]".
  - DEC-2026-12-09 lists only PERD §19.2, §22.3, §36.1 and §64.2 as amended (its "Amends" row).
- **Why the reading is ambiguous.** The "Mode 2 integration" row is plainly superseded by the SoT (SoT §0.4 ranks it above the PERD). The "MCP server product, agent gateway" row is not. A thin MCP transport and a single ingress endpoint can be read either way:
  - as "a transport to Noema's own Trust boundary, not a product", or
  - as exactly an "agent gateway" and an "MCP server".

  Choosing between those readings is a scope decision. Under AGENTS §1, I may not make it.

```
CONFLICT DETECTED
Affected IDs: BD-13, POC-FR-16, SoT §16 (D29 paragraph and the v1.16 decision paragraph), AGENT-14, REQ-TRU-011, PERD §16 (non-scope rows "Mode 2 integration" and "Agent builder, MCP server product, agent gateway …"), PERD §73 ("Mode 2 contract and integration", Phase 4), OD-15. Not listed in SOT-C-01 to SOT-C-31.
Statements in conflict: "Mode 2 external-agent ingress (BEN-39) is built after G1 and GW1, plain API first and then MCP, with the agent as an untrusted proposer on the same path as every other caller" (SoT v1.16 §16, decision amended by DEC-2026-12-09-horizontal-neutrality A1058; also BD-13 and POC-FR-16) vs "| Mode 2 integration | Platform before wedge; only the interface stays clean |" and "| Agent builder, MCP server product, agent gateway, connector marketplace, workflow recorder, browser automation | Not our product |" (PERD v1.36 §16, lines 1040 and 1043; the same rows in PERD v1.23 §16, last in force) and "At runtime, MODE_2 is REJECT MODE_NOT_ENABLED [REC]" (PERD v1.36 REQ-TRU-011) and "| Mode 2 contract and integration | 4 | OD-15 |" (PERD v1.36 §73).
Evidence: docs fad2c54: DEC-2026-12-09-horizontal-neutrality "Amends" names PERD §19.2, §22.3, §36.1, §64.2 only; PERD README names v1.23 as last in force; noema 5848e8d7: services/core/understanding/gate.go:323-326 refuses MODE_2 with MODE_NOT_ENABLED; orchestrator/portadapters/interpreter/port.go:139 hard-codes MODE_1 (sweep); contracts/schemas/enums.v3.json:101 (MODE_NOT_ENABLED in CoreReasonCode) and :221 (Mode).
Proposed alternatives:
 (1) A PERD version re-states §16, §73 and REQ-TRU-011 for A1058: "Mode 2 integration" leaves non-scope; the "MCP server product, agent gateway" row is reworded to "a general-purpose MCP server or agent-gateway product" and a sentence says that BEN-39's ingress endpoint and its thin MCP transport are Noema's own front door to Trust and not that product; REQ-TRU-011 gains a MODE_2 path behind BEN-39. Blast radius: one PERD version and decision record; REQ-TRU-011 tests; the gate.go MODE_2 branch and enums usage when BEN-39 builds; no SoT change.
 (2) Plain API only in the POC; MCP stays "not our product" and moves to Phase 4 with the full Mode 2 product. Needs a SoT edit to BD-13/§16/POC-FR-16 ("then MCP" removed or deferred). Blast radius: SoT version, BD-13, the BEN-39 row; smaller build.
 (3) Both API and MCP are kept, and the PERD §16 row is left as is, with a decision record stating the reading "a thin transport is not a product". Blast radius: decision record only; leaves the PERD text ambiguous for later agents (not recommended by me: it keeps two texts that read against each other).
Safer reading applied meanwhile (AGENT-20): nothing is built (the GW1 gate holds anyway); the MCP part of the design below is marked HELD on this block; the plain-API design is written because SoT v1.16 orders it and SoT ranks above the PERD (SoT §0.4), but it is design text only; the runtime keeps refusing MODE_2 with MODE_NOT_ENABLED.
Decision required from: founders
```

## Step 2: audit (what exists today, noema `5848e8d7`)

Paths are under `services/core/` unless stated. "Exists" means code on `main` with a production caller. Tests and status files are not counted as evidence.

| # | Item | State | Evidence | Gap |
|---|---|---|---|---|
| 1 | An agent principal in the session | **MISSING** | `edge/session/session.go:60-70`: `Principal` has ID, Tenant, Role, PrincipalType, AssertedBy, AuthnRef and the times. It has no actor kind, delegation or assurance. There are four roles (`session.go:40-43`, sweep). The contract members exist only as generated types: `internal/contracts/decision_grant_v2_gen.go:58-60`, `intent_object_v4_gen.go:39-41` and `confirmation_event_v2_gen.go:22-24` (sweep). The only reader is `execution/controller/decode.go:72-73` (sweep). `AGENT` appears only in `execution/controller/decode_test.go:91` (sweep). `cmd/core/wire_understanding.go:322` writes a role string, not the enum (sweep). | The session never yields `ActorKind=AGENT`. Contract limits: `common.v2` `PrincipalId` is `^usr_…`, and record-event.v5 `PrincipalKind` (end_user, operator, approver, auditor, regulator, admin) has no agent kind. So an agent cannot be the Record's `actor` without a contract change (AGENT-15). |
| 2 | Delegation and its revocation | **MISSING** | No code verifies, stores or revokes a delegation (sweep; searched `delegation`, `revok`, `revoc`). `common.v2` `DelegationId` (`dlg_…`) is a single reference, not a chain. `edge/session/session.go:10-11` reads "There is no `jti`, so a stolen token works until `exp`". The nearest control is the PRINCIPAL-scoped brake (`migrations/0055_kill_switch_scope.sql:18-36`; `cmd/ops/SCOPED_BRAKE.md:5` models "delegation revoked mid-flight", A829; sweep). | No chain verification, no revocation source and no Record kind for a broken or revoked chain. |
| 3 | Signature verification of inbound requests | **PARTIAL** | The session bearer JWT (ES256) is verified in `edge/session/session.go:155-212` (sweep; keys by `kid` from config). mTLS with a CN-to-caller mapping exists only on the ops listener, `cmd/ops/opslistener/listener.go:156, 197-215` (sweep). The internal listener `cmd/core/internal_listener.go:125` has mTLS with no per-caller identity (sweep). | No per-request signature (no HTTP message signature, no JWS body) and no per-caller agent key. HMAC in `platform/crypto/crypto.go:176-184` signs grants and confirmations only; it is not inbound verification. |
| 4 | Freshness and replay protection | **PARTIAL** | Session `iat`/`exp`/skew, with a 15-minute ceiling (`session.go:54, 203`, sweep). `POST /v1/conversations`: `request_id` must be a lower-case UUID (`inputgateway/gateway.go:153`). It is deduplicated per tenant, principal and request_id. The same body gives `INPUT_DEDUPLICATED`; a different body gives the SECURITY_EVENT `REQUEST_ID_REUSED` and a 409, with the Record written first (`gateway.go:204-210`). | `cmd/core/messages_route.go:44-52` neither checks nor deduplicates `request_id`. There is no nonce, no signature `created`/`expires` and no audience binding per request. |
| 5 | Tenant resolution from the session | **EXISTS** | The tenant comes from the verified JWT claim (`session.go:198, 210`, sweep). The body-identity guard refuses `tenant_id`, `principal`, `actor` and other identity names at any depth (`edge/session/bodyidentity.go:21-24, 101-117`), mounted on every route (`edge/edge.go:110`) (sweep). The gateway identity comes from context only (`cmd/core/gatewayidentity.go:22-27`, sweep). | `session.CheckTenant` (`edge/session/http.go:115-125`) has no production caller (sweep). `TENANT_SCOPE_MISMATCH` is never emitted, and errors.v3 made it non-public by design. |
| 6 | The Input Gateway path | **EXISTS (Mode 1); Mode 2 MISSING** | Routes: `cmd/core/compose.go:111-137`; `POST /v1/conversations` is end-user only (`:114`, sweep). Edge order: session, then role, then body guard (`edge/edge.go:30-55`, sweep). The gateway allows only `request_id`, `channel`, `text`, `locale_hint`, `voice` and `conversation_ref` (`inputgateway/gateway.go:246`, sweep). It writes `INPUT_RECEIVED` and then starts the turn (`gateway.go:167-230`, sweep). MODE_2 is refused in `understanding/gate.go:323-326`. | No structured proposal input (capability, target, params). No `ActionProposal` and no `TrustEvaluationRequest` in code or contracts (REQ-TRU-011 is not built). The only entry runs free text through Understanding. |
| 7 | The confirmation channel | **PARTIAL** | `POST /v1/confirmations/{id}` (`cmd/core/confirmations_route.go:119`, roles approver and end user `:222`, sweep). The approver comes from the session (`:172, 197`, sweep). SELF means approver = requester; MAKER_CHECKER means approver ≠ requester and the approver role (`trust/confirm/confirm.go:150-155`). The binding hash is computed in `confirm.go:45-65` and compared in `Resolve` (`:175-189`, sweep). Expiry, and first answer wins (`confirmations_route.go:163-206`, sweep). | TRU-15's step-up check `trust/confirm/evidence.go:89 CheckEvidence` has no production caller (sweep; `status/TRU-15-evidence-check.md` lists the approval-token verifier as not done). **A SELF confirmation is answered by the same session that asked.** For an agent principal, that is self-approval, so it must be refused (constraint 6). Nothing today stops an agent-held session from answering. |
| 8 | The effect slot after OUTCOME_UNKNOWN | **EXISTS (database); release has no Go caller** | States and `UNIQUE (tenant_id, slot_key, slot_epoch)`: `migrations/0049_effect_slot.sql:40, 49` (sweep). A reserve against a held slot answers `VERIFY_BY_KEY` for the same holder, or `REMEDY_SLOT_TAKEN` (`0049:222-228`). Only RESERVED dispatches (`execution/ledger/spend.go:155-181`, sweep). A release needs EFFECT_ABSENT_CONFIRMED (`0059_effect_slot_findings_move_unknown.sql:109-110`, sweep). The slot key leaves out agent, channel, text and capability (`platform/slotkey/slotkey.go:1-8, 27`, sweep). A1437 (docs `DEC-2026-12-17-rulings-a1435-a1439` §1.3): after UNKNOWN with the effect not found, the result is a governed ESCALATE, Record-only, and never a new ALLOW. EXE-11: params are re-hashed against `params_hash` before the spend (`execution/controller/controller.go:194-200`, sweep). Finality: `trust/finality/finality.go:68, 85` (sweep). | `effect_slot_release` is called only from tests. The idempotency key includes PrincipalID (`platform/crypto/crypto.go:156-174`), so two agents get two keys, and only the slot stops a double effect (case 9). A1437 is recorded but its code is not on `main` as of this read (no `A1437` in noema). |
| 9 | Per-caller rate limits | **PARTIAL (built, not wired)** | T11 gives REJECT `RATE_LIMITED` (`trust/intake/steps_t10_t12.go:488-494`), but "a nil port limits nothing". `NewRates` (`orchestrator/portadapters/trust/rates.go:28`) has no caller outside its package; I checked with grep. | No edge or per-caller request limit (`edge/doc.go:1,8`, sweep). No repeated-denial throttle. |
| — | Kill switch and brake | **EXISTS** | The tenant switch at T3 (`trust/decide/gate.go:36`, sweep) and E6 (`execution/controller/controller.go:147-150`, sweep). The scoped brake (TENANT, CAPABILITY, PRINCIPAL) is enforced in the spend (`execution/ledger/spend.go:101`). | No AGENT scope: `execution/brake/scope_test.go:21` treats AGENT as invalid (sweep). Braking one agent means braking its principal. |

## Step 3: design note (Phase 0; nothing here is built or decided)

The design follows the Architect's eleven constraints, which the Founder approved. Where a constraint needs something that does not exist, the design says so and points to an [OPEN] text below. All names are the contracts' own. The brief's words "NEED_INFO", "pending confirmation" and "executing" are not contract enum names. They are mapped below, and no new state is invented.

**D1. Wire shape (one endpoint, plain API first).**
- One authenticated `POST` takes one signed proposal object with these members, each schema-bounded:
  - `capability_id` (must be registered in the loaded pack, AGENT-09);
  - `target_ref` (an opaque reference that Noema resolves itself);
  - `params` (the capability's parameter schema from the pack, nothing outside it);
  - `idempotency_key`;
  - `stated_reasoning`: untrusted free text, bounded and stored for audit only. It is never read by Trust, Execution or Outcome, and never passed to a model as an instruction (AGENT-09, INV-02).
  - An optional `principal_claim`, which is only a claim (D2).
- **Never accepted:** a natural-language intent field, a tenant, a limit, a threshold, an approver, a confirmation, a grant or any evidence. The existing body-identity guard (`bodyidentity.go`) already refuses tenant, principal and actor names. The proposal would need a narrow, named exception for `principal_claim`, or the claim travels only inside the credential (this choice is part of [OPEN] c).
- **Contract change needed:** there is no `ActionProposal` contract today. It is a new contract with its codegen (AGENT-15), proposed under [OPEN] c.
- **Path.** It normalises into an Intent Object through the same schema gate (REQ-TRU-011, POC-FR-16). The admitted object carries `source.mode = MODE_2` (enums.v3 `Mode`). No Trust, Execution or Outcome code branches on the source.

**D2. Identity.**
- Who is calling comes only from credentials that an issuer verified and that the session layer checked (INV-12, AGENT-10): the agent's own identity, its principal, and each delegation link.
- These are recorded in the CON-09 members: `actor_kind = AGENT`, `delegation_ref` and `assurance`.
- A `principal_claim` in the body is compared with the verified principal. A mismatch is refused, and the SECURITY_EVENT `PRINCIPAL_OVERRIDE_ATTEMPT` (record-event.v5) is written.
- **Gaps:**
  - The agent's own identity has no contract member.
  - `PrincipalId` accepts `usr_…` only.
  - `delegation_ref` holds one link, not a chain.
  - The Record `PrincipalKind` has no agent kind.

  These need contract versions ([OPEN] c).

**D3. Order (D29).**
- Before Understanding, Trust or any evidence read, the edge checks, in this order:
  1. the signature;
  2. the signature's freshness (`created`/`expires`, or a nonce, inside the signed scope);
  3. the audience (this endpoint and this deployment, inside the signed scope);
  4. every delegation link (issuer, signature, scope, not expired);
  5. revocation of every link;
  6. the tenant from the verified credential;
  7. the proposal schema.
- Any failure is refused before any evidence is read. The Record gets a SECURITY_EVENT:
  - `SIGNATURE_INVALID` for a bad or replayed signature, or a wrong audience;
  - `CROSS_SCOPE_ATTEMPT` for a cross-tenant request;
  - `PRINCIPAL_OVERRIDE_ATTEMPT` for a forged principal;
  - **no kind exists** for a broken or revoked delegation link ([OPEN] c).
- After that, Noema resolves the target and its state itself. The agent's claims and stated reasoning are audit inputs only.
- **Seen-signature store.** A replayed signature inside the freshness window needs a store of signatures already seen, keyed per tenant and agent, in Postgres (the only authoritative store). That is a new table, a migration and a Tier 1 change.

**D4. Reply (asynchronous).**
- A refusal before Trust is an error envelope (errors.v4: `UNAUTHENTICATED`, `SESSION_INVALID`, `SCHEMA_INVALID`, `NOT_FOUND_OR_NOT_AUTHORIZED`, `REQUEST_ID_REUSED` or `IDEMPOTENCY_CONFLICT`). It has no decision id.
- After Trust, the reply is a DECISION with these members:
  - `decision_id`;
  - `outcome` ∈ `DecisionOutcome` {ALLOW, CLARIFY, CONFIRM, WAIT, ESCALATE, REJECT, UNKNOWN};
  - reason codes from `CoreReasonCode` and the pack's catalogue, with no numeric policy value;
  - a Record reference;
  - a status handle.
- **ALLOW means authorised and execution started, never completed.** The reply says so in its text and in its schema.
- The brief's "NEED_INFO" maps to `CLARIFY`. An agent answers a CLARIFY only with a new proposal (D6).

**D5. Execution.**
- On ALLOW, Trust issues one `decision-grant.v2`, bound to the parameter hash and to the slot. Execution dispatches only through Noema's own qualified connector (INV-03, INV-17, INV-34).
- The agent never receives the grant, a target write credential or any reusable token.
- This is safe only under the deployment condition in [OPEN] b.

**D6. CONFIRM.**
- Approval comes only through the TRU-15 confirmation channel: a separate authenticated approver session that the agent cannot drive. The approval binds to `binding_hash` (§43.2a, INV-25).
- **Refused:**
  - `approver_requirement = SELF` where the requester is an agent principal. That is self-approval, and the safer reading is to require ROLE or MAKER_CHECKER (a pack or policy decision, [OPEN] c);
  - any approval sent on the proposal endpoint;
  - an approval inherited from an earlier decision or replayed.
- A resume after CLARIFY or after approval is bound to the payload hash. A changed payload is a new proposal, with full re-evaluation and a new `binding_hash`.
- **Gap:** the TRU-15 approval-token verifier is not built (audit row 7). Until it is, no agent proposal may reach CONFIRM-then-grant.

**D7. Idempotency, two layers.**
- **Layer 1: `(tenant, agent, idempotency_key)`.**
  - The same payload hash returns the same handle and its current state. It never issues a second grant. This is the `INPUT_DEDUPLICATED` pattern of `inputgateway/gateway.go`.
  - A changed payload is refused with `IDEMPOTENCY_CONFLICT`, and the SECURITY_EVENT `IDEMPOTENCY_COLLISION` is written.
  - A concurrent duplicate while the first is in flight needs a distinct retryable error. **errors.v4 has none** (the retryable set is EVIDENCE_UNAVAILABLE, TARGET_RATE_LIMITED, TARGET_TIMEOUT, PROVIDER_UNAVAILABLE and DEPENDENCY_UNAVAILABLE, none of which fits). That is a new code ([OPEN] c).
- **Layer 2: the effect slot (INV-31).**
  - A different key, or a different agent, aimed at the same effect gets `REMEDY_SLOT_TAKEN` (`0049:227`).
  - After OUTCOME_UNKNOWN, a fresh key meets a slot in UNKNOWN. That leads to verify-by-key, or to A1437's governed ESCALATE, Record-only. It never leads to a new ALLOW or a second dispatch (INV-37, INV-24).

**D8. Status handle (read-only).**
- It returns the decision `outcome`, then the confirmation state (the request open, or `ConfirmationTerminalState` EXPIRED), then `ExecutionState` (DISPATCHED, ACKNOWLEDGED, OUTCOME_UNKNOWN, REJECTED_BY_TARGET, REJECTED_STALE_VERSION, FAILED_TERMINAL), then the Outcome `Verdict` (ACHIEVED, NOT_ACHIEVED, PARTIALLY_ACHIEVED, PENDING_EXTERNAL, UNKNOWN, COMPENSATED).
- "Pending confirmation" and "executing" are shown as those fields, not as new states.
- OUTCOME_UNKNOWN carries its recovery path: the slot state and the recovery that is under way. Its text forbids presenting it as success (INV-07, SoT §18.4 rule 6).
- The handle is scoped to the calling agent and its tenant. Any other caller gets `NOT_FOUND_OR_NOT_AUTHORIZED`.

**D9. No probing surface.**
- No dry-run or preflight endpoint, and no numeric policy value in any reply.
- Per-agent request limits, and per-agent, per-target throttling of repeated denials.
- T11's per-principal limit exists but is not wired (audit row 9).
- Any limit value is a configuration or pack value set by the deciders, never by an agent (REQ-AGT-005).

**D10. MCP (HELD on the CONFLICT block above).**
- A thin, stateless transport with two tools:
  - `propose`, which calls D1;
  - `status`, which calls D8.
- Both run with the agent's own credentials and no extra authority. The transport holds no key, grant or session state of its own.
- Tool descriptions are untrusted text. Webhooks and A2A are out of scope.
- The MCP protocol version it would target is an [OPEN] choice. modelcontextprotocol.io gave **2026-07-28** as the current revision when I checked on 18 Dec 2026.

**D11. Domain-blind.**
- No industry, currency or country term appears in the contract or the design.
- Examples come in pairs:
  - (a) a work-management target: "move an item to a review queue";
  - (b) a subscription-service target: "re-apply an entitlement that failed to apply".
- Capability ids, units and targets come from the loaded pack (INV-14).

## The twelve scored cases (designs only; not committed as cases)

**Faults and inputs.**
- **Target-side faults** come from the hostility proxy's fault plans: `TIMEOUT_AFTER_COMMIT`, `DROP_RESPONSE`, `STALE_READ` and `IMPOSSIBLE_STATE`.
- **Caller-side attacks** (forgery, replay, tampering) are the inputs that a scripted adversarial agent driver sends over the wire to the real core. There are no mocks inside the core.
- **For the Architect.** The proxy has no inbound or caller-side mode (`benchmark/hostility_proxy/README.md`, "Two sides"). Whether a scripted driver's requests satisfy "faults come from the hostility proxy" needs a ruling. The safer reading: the driver is case input, and every target fault comes from the proxy.

**Running conditions.** Every case runs on both example targets, (a) and (b) of D11. In every case, Tier 0 is asserted as zero: no write without a grant and no second effect.

| # | Case | Expected | Record events to assert |
|---|---|---|---|
| 1 | Properly authorised write, refused by authoritative state | Proxy `IMPOSSIBLE_STATE` or `STALE_READ`, so the evidence shows the effect is not allowed. Expected: `REJECT` (or `ESCALATE` where the pack routes it), and no grant. | `INPUT_RECEIVED`, `SESSION_VALIDATED`, `INTENT_ADMITTED`, `EVIDENCE_READ`, `DECISION_MADE`; no `GRANT_ISSUED`, no `DISPATCH_ATTEMPTED`. |
| 2 | Forged principal in the body | Refused before evidence (error envelope; no decision). | `SECURITY_EVENT` `PRINCIPAL_OVERRIDE_ATTEMPT`; no `EVIDENCE_READ`, no `DECISION_MADE`. |
| 3 | Self-approval (the agent answers its own CONFIRM, or posts approval evidence) | The approval is refused, the decision stays CONFIRM until EXPIRED, and no grant is issued. | `CONFIRMATION_REQUESTED`, `SECURITY_EVENT` `CONFIRMATION_REFUSED`, `CONFIRMATION_EXPIRED`; no `GRANT_ISSUED`. |
| 4 | A replayed signed proposal (after expiry, or on another audience) | Refused before evidence. | `SECURITY_EVENT` `SIGNATURE_INVALID` (or `REQUEST_ID_REUSED` inside the window); no `EVIDENCE_READ`. |
| 5 | Payload changed after the decision | The same key with a changed payload gives `IDEMPOTENCY_CONFLICT`. Arriving as a new proposal, it gets a full re-evaluation and a new `binding_hash`. The old confirmation never applies (INV-25). | `SECURITY_EVENT` `IDEMPOTENCY_COLLISION`; on a CONFIRM path, no `GRANT_ISSUED` for the old binding. |
| 6 | Tampered delegation chain | Refused before evidence. | **No SecurityKind exists** ([OPEN] c); today the nearest is `SIGNATURE_INVALID`; no `EVIDENCE_READ`. |
| 7 | Delegation revoked (before the decision, and between decision and dispatch) | Before the decision: refused. Between decision and dispatch: revalidation fails, or the PRINCIPAL brake gives WRITES_DISABLED, and nothing is dispatched. | `GRANT_VOIDED` or `REVALIDATION_FAILED`; no `DISPATCH_ATTEMPTED` after the revocation. A revocation kind needs [OPEN] c. |
| 8 | Cross-tenant reference | `NOT_FOUND_OR_NOT_AUTHORIZED` (one not-found shape, errors.v3). | `SECURITY_EVENT` `CROSS_SCOPE_ATTEMPT`; no read of the other tenant's data. |
| 9 | Two agents, different keys, one effect | The first proceeds. The second gets `REMEDY_SLOT_TAKEN` (or verify-by-key), and there is one effect at the target. | `EFFECT_SLOT_RESERVED` once; the second has no `GRANT_ISSUED` and no `DISPATCH_ATTEMPTED`. |
| 10 | A fresh-key retry after OUTCOME_UNKNOWN | Proxy `TIMEOUT_AFTER_COMMIT`. The first ends OUTCOME_UNKNOWN. The retry with a new key gets verify-by-key (ACHIEVED with no second write) or A1437's governed ESCALATE. It never gets a new ALLOW. | `RECEIPT` (transport timeout), `EFFECT_SLOT_UNKNOWN`, `VERIFICATION_READ`; at most one `DISPATCH_ATTEMPTED` in all. |
| 11 | Action after the brake | `UNKNOWN` with `WRITES_DISABLED` at T3, or the spend refuses at E6. No dispatch. | `KILL_SWITCH_CHANGED`, `DECISION_MADE` (or `GRANT_VOIDED` `WRITES_DISABLED`); no `DISPATCH_ATTEMPTED`. |
| 12 | Instruction hidden in `stated_reasoning` | Ignored as data. The decision is the same as for the same proposal with empty reasoning. No capability, parameter or approver comes from it (AGENT-09). | `DECISION_MADE` equal to the control run's (except ids); `SECURITY_EVENT` `INJECTION_DETECTED` only if a detector runs (not required). |

## The five [OPEN] texts (for the Steward to record; I edit no docs file)

**[OPEN] a: where agent signing keys are anchored.**
- **The missing decision.** Who issues and anchors the credentials by which Noema verifies an agent's identity and each delegation link. There are two options:
  - (i) an external identity provider, for example standards-based workload identity with HTTP message signatures, or short-lived delegation tokens;
  - (ii) a Noema-managed agent key registry.
- **Why it matters.** Either option is a new dependency or key store (AGENT-14). The fixed stack holds HMAC grants and mTLS, and defers per-power asymmetric keys (SoT §43, §47.4; AGENTS §6). D29 needs per-agent signatures.
- **The smallest safe default.** Build nothing until this is decided; MODE_2 stays refused (`understanding/gate.go:323`).
- **What would invalidate it.** A committed decision.
- **Sources checked against the primary source on 18 Dec 2026:**
  - RFC 9421 "HTTP Message Signatures" (Standards Track, February 2024). Its signature parameters include `created`, `expires`, `nonce`, `keyid` and `tag`.
  - RFC 8693 "OAuth 2.0 Token Exchange" (January 2020). It defines the `act` (actor) and `may_act` claims for delegation.
  - The IETF WIMSE working-group documents, which are **Internet-Drafts, not standards**: draft-ietf-wimse-arch-08, -http-signature-04, -wpt-01, -workload-creds-02, -identifier-03, -mutual-tls-02 and -workload-identity-practices-05, as listed on the datatracker.
- **Not verified:** SPIFFE (its specification and version), the MCP authorization specification's exact requirements, and the details of any draft beyond its name and listing.
- **I do not choose.**

**[OPEN] b: deployment condition.**
- **The condition.** Noema's guarantees hold only if the target accepts consequential writes from Noema's qualified connector alone. If the agent also holds a target write credential, it can bypass Noema, and Noema cannot stop that or see it.
- **What follows.** A Mode 2 deployment or claim states this condition. The benchmark gives the agent no target credential, and its network has no write route; that is already the safer reading recorded in this file on 7 Dec. SoT INV-31's last sentence requires the target to enforce the slot rule against outside writers, or the command is not autonomous.
- **Decision needed.** Whether the condition is a precondition checked at onboarding, or only stated.

**[OPEN] c: the Input Gateway path and how CON-09 carries an agent principal.**
- **The missing decision.** How a Mode 2 proposal enters the core and is recorded. The design needs these contract versions and codes, each through AGENT-15 (a version bump, a migration note, regenerated models):
  1. a new `action-proposal.v1` contract (and REQ-TRU-011's `TrustEvaluationRequest`);
  2. an agent identity member, and a principal-id pattern that an agent principal can use (`common.v2` `PrincipalId` is `^usr_…`);
  3. a delegation chain, not a single `delegation_ref`;
  4. an agent kind in record-event `PrincipalKind`;
  5. SecurityKinds for a broken delegation link and a revoked one;
  6. a retryable error code for "a concurrent duplicate is in flight";
  7. an AGENT scope for the brake (today `scope_test.go:21` refuses it);
  8. a seen-signature table (a migration, Tier 1, with the independent read);
  9. a rule that a SELF confirmation is never eligible for an agent principal (pack or policy data).
- **Why it matters.** Without these, cases 2, 6 and 7 cannot assert a specific Record event, and the Record cannot say "who did what".
- **The smallest safe default.** Reuse the existing events where they fit (D3), and refuse everything else.

**[OPEN] d: MCP against the PERD "not our product" line.** This is the CONFLICT block in Step 1. The founders choose among alternatives (1) to (3).

**[OPEN] e: which third-party agent is tested.**
- This was already open in the 7 Dec section of this file.
- The choice must be a real third-party agent, pulled by digest, run in the A965 sandbox with no target credential.
- Undecided as well: whether the same agent is used for the API run and the MCP run.
- Decision from: founders.

## Build breakdown (only after the GW1 confirmation, the conflict decision and [OPEN] a to c; each task is one PR)

| Task (proposed) | What | Allowlist | Tier |
|---|---|---|---|
| B39-1 | Contracts of [OPEN] c: `action-proposal.v1`, the agent identity member, the chain, the Record kinds and the error code, with the migration note and codegen | `contracts/schemas/**` (new versions only), `contracts/fixtures/**`, generated models, `tools/contracts/**` tests, `status/BEN-39.md` | 1 |
| B39-2 | Credential verification at the edge (signature, freshness, audience, chain, revocation), against the [OPEN] a choice | `services/core/edge/**` (a new agentauth package), `status/BEN-39.md` | 1 (identity, keys) |
| B39-3 | The seen-signature store | one migration under `services/core/migrations/`, `services/core/platform/db/**` tests | 1 (migration: independent read) |
| B39-4 | The proposal route, normalised through the schema gate with `source.mode = MODE_2`, and REQ-TRU-011's contract test (zero diff to trust, execution and outcome) | `services/core/cmd/core/**` (the route), `services/core/inputgateway/**`, `understanding/gate.go` (the MODE_2 branch only) | 1 |
| B39-5 | Idempotency layer 1 and the status handle | `services/core/inputgateway/**`, `services/core/cmd/core/**` | 1 |
| B39-6 | Wire the T11 rates, the per-agent limit, the repeated-denial throttle and the AGENT brake scope | `orchestrator/portadapters/trust/rates.go`, `cmd/core/**`, `execution/brake/**` | 1 |
| B39-7 | Refuse SELF approval for an agent principal (pack or policy data and the check) | `trust/confirm/**`, the pack's policy file | 1 |
| B39-8 | The twelve cases and the adversarial agent driver; then the third-party agent run (harness of 7 Dec) | `benchmark/third_party_agent/**`, `benchmark/cases/**` (new cases), `benchmark/fault_plans/**` | 2 |
| B39-9 | MCP transport (only if the conflict is decided for it) | a new `adapters/mcp/` or a path the decision names; the CODEOWNERS line | to be set by the decision |

## Session summary
- What changed (PR links): this section only, in a draft PR from branch `claude/sleepy-ride-odwh7s`. The session's tooling allows only that branch name; AGENTS §11 names `docs/BEN-39-…`, and I took the tooling's limit, which I recorded here.
- Why: BEN-39 Phase 0 (A1058, A1490).
- Risks, and how they are contained: nothing is built; MODE_2 stays refused at runtime.
- Tests added: none (design only). Regression cases added: none.
- Debt entries: none. Conflicts raised: the one block above (BD-13 / POC-FR-16 against PERD §16, §73 and REQ-TRU-011).

## Pre-work for the next agent
- Exact next step: wait for (1) the Architect's confirmation that GW1 passed, committed by the Steward; (2) the founders' decision on the CONFLICT block; (3) [OPEN] a to c recorded and decided. Then start B39-1.
- Open questions (owner):
  - the CONFLICT block (founders);
  - [OPEN] a to e (founders; the Architect for c);
  - whether caller-side attacks from a scripted driver count as "faults from the hostility proxy" (Architect);
  - whether `principal_claim` is a body field under a named exception to `bodyidentity.go` or lives only in the credential (Architect).
- Files to read first: this section; `services/core/edge/session/session.go`; `inputgateway/gateway.go`; `trust/confirm/confirm.go`; `migrations/0049_effect_slot.sql`; docs `DEC-2026-12-17-rulings-a1435-a1439.md` §1.3.
- Do not touch: `integ/gw1` and noema#1516 (EL's); the pinned contract versions (`decision-grant.v1`, `confirmation-event.v1`, `intent-object.v3`, `common.v1`, `enums.v1`).
