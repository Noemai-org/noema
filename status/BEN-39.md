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

# Session 2026-12-18 20:54 WAT · BEN-39 (BO2, Phase 0: read-only audit and design; updated 23:25 WAT for the Architect's two amendments)

**Gate (Architect ruling A1490, relayed in chat; not committed in `docs` at docs `fad2c54`):** nothing is built until the Architect confirms GW1 passed and the Steward commits it. At docs `fad2c54`, `docs/poc/execution/gates/GW1.md` says "GW1 OPEN" and "not yet run". **GW1 has not passed.**
- This section changes no code, contract, migration, pack, deploy path or workflow.
- It builds nothing: no agent key verifier, no route, no MCP adapter.
- The amendments (rulings A1490 and A1491, relayed in chat as Founder-approved) are **design inputs, not committed decisions** (AGENTS §2.3). The Architect labels their five [OPEN] items as proposals awaiting the Founders and the Steward.

**What changed in this update:**
- The design moves the credentials out of the body (amendment 1, correction).
- It adds the eleven items of amendment 1 Part A and the five points of amendment 2.
- It designs to the five Architect proposals.
- It answers the four "verify, do not assume" checks and the Assurance question.
- It adds two cases, for fourteen in all.
- The build breakdown is revised.
- The conflict block gains two SoT lines (§34.5 and OD-15).
- Two new stop items are reported (S1 and S2 below).

**Read (repository, not memory):**
- docs `fad2c54`:
  - SoT v1.16: BD-13, §16 (D29), §18.3, §34.5, §43.2a, §46 (OD-15, OD-17), AGENT-09, AGENT-10, AGENT-14, AGENT-15, INV-01 to INV-03, INV-07, INV-12, INV-17, INV-25, INV-31, INV-37.
  - PERD v1.36 (a draft) and v1.23 (the last version in force): §16, §36.1, §40.1, line 1057, REQ-TRU-011, EC-E16, §72, §73.
  - `conflicts-register.md`; `DEC-2026-12-09-horizontal-neutrality` (A1058, A1066); `DEC-2026-12-17-rulings-a1435-a1439` (A1437); plan v1.50, the BEN-39 row.
- noema `5848e8d7`:
  - contracts: `enums.v2`, `enums.v3`, `common.v2`, `intent-object.v4`, `errors.v4`, `record-event.v5`.
  - code: `edge/load.go`, `edge/edge.go`, `edge/session/*`, `inputgateway/*`, `understanding/gate.go`, `cmd/core/*`, `trust/confirm/*`, `trust/intake/*`, `orchestrator/portadapters/trust/rates.go`, `execution/*`, `migrations/0049`, `0055` and `0059`, `platform/crypto`, `platform/clock`, `platform/redaction`, `platform/slotkey`, `synthetic/mock_ledger`.
  - status files: CON-09, EXE-11, TRU-15.
- **Help used:** a read-only search subagent swept the code for the first audit. I re-read its key lines myself. Lines that came from it alone are marked "(sweep)". All lines cited in this update's "Verify" section were read by me.

## Step 1: conflict check

**Result: CONFLICT DETECTED. It stays open.**
- The Architect's proposal (d) reads PERD line 1043 as "not a product we ship or sell". That proposal is not a committed decision.
- **I cannot confirm that reading from the repository. The text contradicts it.**
  - The PERD row's source is SoT §34.5, line 1467: "| Generic agent builder, MCP server product, agent gateway | Noema sits in front of these; it does not become one |".
  - The SoT's own reason is "it does not become one", which is broader than "ship or sell".
  - A Noema endpoint that speaks MCP to agents can be read as Noema becoming an MCP server.
- **A second SoT line conflicts with BD-13 v1.16 inside the SoT itself.**
  - OD-15 (§46, line 2433) is "DECIDED … Closed". It says the exact Mode 2 contract is "Not defined or implemented in the POC … derived from Mode 1 production evidence".
  - v1.16's change log does not name OD-15.
  - By SoT §0.4, the later founder decision (A1058, 9 Dec) ranks first, but the SoT text still says both.
- Neither conflict is in `conflicts-register.md` or PERD §72. I do not decide either.

```
CONFLICT DETECTED
Affected IDs: BD-13, POC-FR-16, SoT §16 (D29 paragraph and the v1.16 decision paragraph), SoT §34.5, OD-15, OD-17, AGENT-14, REQ-TRU-011, PERD §16 (non-scope rows "Mode 2 integration" and "Agent builder, MCP server product, agent gateway …"), PERD §73 ("Mode 2 contract and integration", Phase 4). Not listed in SOT-C-01 to SOT-C-31.
Statements in conflict: "Mode 2 external-agent ingress (BEN-39) is built after G1 and GW1, plain API first and then MCP, with the agent as an untrusted proposer on the same path as every other caller" (SoT v1.16 §16, decision amended by DEC-2026-12-09-horizontal-neutrality A1058; also BD-13 and POC-FR-16) vs "| Generic agent builder, MCP server product, agent gateway | Noema sits in front of these; it does not become one |" (SoT §34.5, line 1467) and "OD-15 | The exact Mode 2 contract | DECIDED 17 Oct 2026 … Not defined or implemented in the POC … the exact contract is derived from Mode 1 production evidence. | Closed" (SoT §46, line 2433) and "| Mode 2 integration | Platform before wedge; only the interface stays clean |" and "| Agent builder, MCP server product, agent gateway, connector marketplace, workflow recorder, browser automation | Not our product |" (PERD v1.36 §16, lines 1040 and 1043; the same rows in PERD v1.23 §16, last in force) and "At runtime, MODE_2 is REJECT MODE_NOT_ENABLED [REC]" (PERD v1.36 REQ-TRU-011) and "| Mode 2 contract and integration | 4 | OD-15 |" (PERD v1.36 §73).
Evidence: docs fad2c54: SoT Appendix D v1.16 row names BD-13, §16 and POC-FR-16 but not §34.5 or OD-15; DEC-2026-12-09-horizontal-neutrality "Amends" names PERD §19.2, §22.3, §36.1, §64.2 only; PERD README names v1.23 as last in force; noema 5848e8d7: services/core/understanding/gate.go:323-326 refuses MODE_2 with MODE_NOT_ENABLED; contracts/schemas/enums.v3.json:101 and :221. Architect proposal (d) (chat, not committed) reads PERD line 1043 as "not a product we ship or sell"; the SoT reason at line 1467 says "does not become one".
Proposed alternatives: (1) A SoT version re-states §34.5 (for example: "a general-purpose MCP server, agent gateway or agent builder sold or run as a product; BEN-39's ingress endpoint and its thin MCP transport into Noema's own Trust are not that") and OD-15 (re-opened or amended for BEN-39), with a PERD version that follows for §16, §73 and REQ-TRU-011; blast radius: one SoT version with an Appendix D line, one PERD version, one decision record, REQ-TRU-011 tests; the MODE_2 branch when BEN-39 builds. (2) Plain API only in the POC; MCP deferred to Phase 4; blast radius: SoT edit to BD-13, §16 and POC-FR-16 ("then MCP" removed), OD-15 amended for the plain API only, BEN-39 row. (3) A decision record giving the reading only, with no text change; blast radius: one record; leaves SoT §34.5 and OD-15 reading against BD-13 for every later agent (not recommended).
Safer reading applied meanwhile (AGENT-20): nothing is built (the GW1 gate holds anyway); the MCP part of the design is HELD on this block; the plain-API design is text only; the runtime keeps refusing MODE_2.
Decision required from: founders
```

## Stop items reported with this update (not decided; the safer reading is applied meanwhile)

**S1. The agent denylist and "no new table".**
- **The two statements.** Amendment 2 asks for "a local agent denylist/brake so a revoked agent is blocked while its key is still valid". Proposal (a) says "no registry service, no new table".
- **What the repository has.**
  - The brake table admits only `CAPABILITY` and `PRINCIPAL` (`services/core/migrations/0055_kill_switch_scope.sql:20`). Its header records "no AGENT scope, A866" (`0055:11`).
  - The brake parser has `TENANT`, `CAPABILITY` and `PRINCIPAL` only (`execution/brake/scope.go:18-20`).
- **What follows.** A denylist that takes effect at the next grant use needs either:
  - (i) a migration: an AGENT kind in `kill_switch_scope` (Tier 1, with the independent read; it changes A866); or
  - (ii) a file-mounted list, which takes effect only when the core re-reads it (a restart, or a reload that does not exist today); or
  - (iii) braking the delegating principal with the existing PRINCIPAL scope (no change, but it stops every agent and the human acting for that principal).
- **Safer reading meanwhile:** (iii) is the only control that exists. (i) and (ii) wait for a decision. This is [OPEN] f below.

**S2. "A revocation takes effect at the next grant use (step E3)".**
- **What step E3 is in the code.** E3 is "the intent is still the latest admitted one" (`execution/controller/controller.go:85`; PERD REQ-INT-004 uses E3 for `INTENT_SUPERSEDED`).
- **Where the existing controls sit.** The tenant kill switch is read at E6 (`controller.go:147`). The scoped brake is read inside the E8 spend (`execution/ledger/spend.go:101`).
- **What follows.** A revocation check at E3 would be a new check at a step that means something else.
- **Safer reading meanwhile:** the design puts the revocation read next to the brake, in the E8 spend transaction. That is the last point before the write, and it fails closed like the brake. The Architect should confirm the step name.

**S3. Smaller discrepancies.** These are facts against the amendment's wording; none is a source conflict.
- **"Per-tenant PEM list like the session keys".** The session keys are not per tenant. The core reads one public key file and one kid for the whole deployment: `edge/load.go:18-19` (`NOEMA_SESSION_PUBLIC_KEY_FILE`, `NOEMA_SESSION_KID`) and `:69` (`Keys: map[string]*ecdsa.PublicKey{getenv(EnvKid): pub}`). A per-tenant list of agent keys is a new configuration shape, though it uses the same parser (`edge/session/keys.go:14`).
- **Reason codes in replies.** PERD §40.1 "Never shown" (v1.36 line 5002) lists "internal reason codes (mapped to plain language instead)". It is a UI rule. Whether `CoreReasonCode` values count as internal codes in a machine reply needs a ruling.
  - **Safer reading meanwhile:** the reply carries only the public `errors.v4` codes and reason codes the pack's reason catalogue marks public. It never carries a threshold or a number.

## Step 2: audit (what exists today, noema `5848e8d7`)

Paths are under `services/core/` unless stated. "Exists" means code on `main` with a production caller.

| # | Item | State | Evidence | Gap |
|---|---|---|---|---|
| 1 | An agent principal in the session | **MISSING** | `edge/session/session.go:60-70`: `Principal` has no actor kind, delegation or assurance. There are four roles (`session.go:40-43`, `knownRole` `:46-47`). The `claims` struct (`:124-132`) has no actor, delegation, assurance or key-binding claim. It is decoded with plain `json.Unmarshal` (`:195`), so **an unknown claim is ignored, not refused**. The contract members exist only as generated types (`internal/contracts/*_gen.go`, sweep). The only reader is `execution/controller/decode.go:72-73` (sweep). | The session never yields `actor_kind = AGENT`. `common.v2` `PrincipalId` is `^usr_…`, and the gate's session regex is the same (`understanding/gate.go:81`). The Record `Principal` pattern allows only `end_user\|operator\|approver\|auditor\|regulator\|admin` (record-event.v5 `$defs/Principal`). |
| 2 | Delegation and its revocation | **MISSING** | No code verifies, stores or revokes a delegation (sweep). `edge/session/session.go:10-11`: "There is no `jti`, so a stolen token works until `exp`". The PRINCIPAL brake (`migrations/0055_kill_switch_scope.sql:18-36`) is the POC's model of "delegation revoked mid-flight" (`cmd/ops/SCOPED_BRAKE.md:5`, A829, sweep). | No revocation of an agent, key or delegation separate from the principal (S1). |
| 3 | Signature verification of inbound requests | **PARTIAL** | Session JWT, ES256, keys by kid, low-S, and only `alg`, `kid` and `typ` in the header (`session.go:155-212`). mTLS with a caller mapping only on the ops listener (`cmd/ops/opslistener/listener.go:156, 197-215`, sweep). | No per-request or per-agent signature. |
| 4 | Freshness and replay protection | **PARTIAL** | Session `iat`/`exp`, the clock interface and the 15-minute ceiling (`session.go:198-205`). The gateway's `request_id` is a lower-case UUID (`inputgateway/gateway.go:153`). It is deduplicated **by reading the Record's own INPUT_RECEIVED events, with no table** (`inputgateway/record.go:97-110`), within a configured window (`:103`). A different body gives `REQUEST_ID_REUSED`, with the Record written first (`gateway.go:204-210`). | `cmd/core/messages_route.go:44-52` neither checks nor deduplicates `request_id`. No per-request freshness or audience. |
| 5 | Tenant resolution from the session | **EXISTS** | The tenant comes from the verified claim and the configured tenant set (`session.go:198`). The body guard refuses identity names at any depth (`edge/session/bodyidentity.go:21-24`) and is mounted on every route (`edge/edge.go:110`, sweep). | `TENANT_SCOPE_MISMATCH` is never emitted (by design since errors.v3). |
| 6 | The Input Gateway path | **EXISTS (Mode 1); Mode 2 MISSING** | `POST /v1/conversations` (`inputgateway/handler.go:15`), end user only (`cmd/core/compose.go:114`). The gateway allows only `request_id`, `channel`, `text`, `locale_hint`, `voice` and `conversation_ref` (`inputgateway/gateway.go:246`, sweep). MODE_2 is refused at `understanding/gate.go:323-326`. | No proposal route, no `ActionProposal`, no `TrustEvaluationRequest`. |
| 7 | The confirmation channel | **PARTIAL** | `POST /v1/confirmations/{confirmation_request_id}` (`cmd/core/confirmations_route.go:119`, sweep). Its roles are approver and end user only (`:222`, `rolesConfirmers`). SELF and MAKER_CHECKER eligibility: `trust/confirm/confirm.go:150-155`. | TRU-15's `CheckEvidence` (`trust/confirm/evidence.go:89`) has no production caller (sweep). A **new agent role is refused here by RequireRole's deny-by-default**, which is what constraint 6 needs. An agent can still drive an end-user session if it holds one; that is outside Noema's control (see [OPEN] b). |
| 8 | The effect slot after OUTCOME_UNKNOWN | **EXISTS (database)** | `UNIQUE (tenant_id, slot_key, slot_epoch)` (`migrations/0049_effect_slot.sql:49`, sweep). A held slot answers `VERIFY_BY_KEY` or `REMEDY_SLOT_TAKEN` (`0049:222-228`). The slot key leaves out the agent and the caller (`platform/slotkey/slotkey.go:1-8`, sweep). A1437: docs `DEC-2026-12-17-rulings-a1435-a1439` §1.3. | `effect_slot_release` has test callers only (checked with grep). A1437's code is not on `main` (no `A1437` in noema). |
| 9 | Per-caller rate limits | **PARTIAL (built, not wired)** | T11: `trust/intake/steps_t10_t12.go:488-494` ("a nil port limits nothing"). The adapter counts grants by `principal_id` and `capability_id` (`orchestrator/portadapters/trust/rates.go:59`). `NewRates` (`:28`) has no caller outside its package. | No tenant-wide limit, no edge limit, no repeated-denial throttle. The window uses the database's `now()` (`rates.go:59`), not the clock interface. |
| — | Kill switch and brake | **EXISTS** | Tenant switch at E6 (`execution/controller/controller.go:147`). Scoped brake in the E8 spend (`execution/ledger/spend.go:101`). | No AGENT scope (`0055:11, 20`; A866). |

## Verify, do not assume (amendment 1)

**(i) Do agent keys need a migration, or only a file-mounted configuration? VERIFIED: configuration only, for the keys themselves.**
- The session's public key is a file read at start (`edge/load.go:18`, `:44-48`) and parsed by `session.ParsePublicKeyPEM` (`edge/session/keys.go:14-31`). That function accepts only a single P-256 PKIX key and refuses trailing data.
- ES256 verification is standard library only (`crypto/ecdsa`, `session.go:187`).
- The JCS form and the domain-label message already exist (`platform/crypto/crypto.go:25` `CanonicalJSON`, `:273` `SigningMessage(label, canon)`).
- `go.mod` needs no new module (its requires are `pgx`, Temporal, `x/text` and `rapid`).
- **Two caveats:**
  - The per-tenant list shape is new (S3).
  - The denylist (S1) and the agent role's Record kind (iv) are **not** configuration. The first needs a migration or a decision. The second needs a contract version.
- **Replay inside the freshness window needs no new table.** The proposal's signed bytes include its `request_id`, and deduplication reads the Record, as `inputgateway/record.go:97-110` does. So a replay inside the window returns the same handle, and a replay after `expires` is refused.
  - This holds only if the deduplication window is at least as long as the freshness window. Both are Founder values.

**(ii) The path from ActionProposal to Intent Object v4 through the schema gate, with no model. NOT VERIFIED: no such path exists today, and building one needs contract and gate changes.**
- **What holds today.**
  - The gate itself calls no model; its only import outside the standard library is `internal/contracts` (`understanding/gate.go:3-14`).
  - Today a model output reaches it through the interpreter: `understanding/interpreter/interpreter.go:242` (`Gate.Admit(compiled.IntentObject, …)`).
  - A proposal path would build the document in the core, deterministically, and call `Gate.Admit` directly. That part is possible.
- **What blocks it.**
  - `Gate.Admit` decodes **`IntentObjectV3`**, not v4 (`understanding/gate.go:187`; `AdmittedIntent.Object()` returns v3, `:159`). No production code reads or writes `IntentObjectV4` (only the signing label, `platform/crypto/crypto.go:287`).
  - The gate's `Session` has no actor kind, delegation or assurance (`gate.go:102-108`).
  - intent-object.v4 `source` requires `channel` ∈ {`text`, `voice`}, `locale_detected`, `asr_confidence` and `raw_ref`, which are conversation-shaped. A proposal has no honest value for `channel`. Using `text` would misstate the source.
  - The Intent Object needs `intent_node`, but the proposal names a capability. The map from a capability to a pack intent node is not defined in pack data.
- **Each of those is a contract or pack change ([OPEN] c).** PERD v1.36 line 1057 names the path ("normalised to an Intent Object through the same schema gate"), but no code or contract builds it.

**(iii) What a new agent role does to the session verifier and to RequireRole. VERIFIED.**
- **The verifier.** `Verify` takes exactly one role (`session.go:198`, `len(c.Roles) != 1`) and refuses an unknown one (`:206-208`, `knownRole` `:46-47`). An `agent` role needs:
  - a constant and an entry in `knownRole`;
  - an entry in `principalTypes` (`:216`) and in `ParseRole`/`PrincipalTypeOf` (`keys.go:34`, `principaltype.go:5`);
  - new claims (`actor_kind`, `delegation_ref`, `assurance` and an agent-key binding) in `claims` (`:124-132`), **decoded strictly for the agent role**. Today an unknown claim is silently ignored, so a token for an agent that says `roles: ["customer"]` would be accepted as a customer. Only the issuer's discipline prevents that.
- **RequireRole.** It is deny by default (`edge/session/http.go:85-106`). Every existing route lists its roles (`cmd/core/compose.go:108-136`; confirmations `confirmations_route.go:222`). An `agent` role therefore reaches only the routes that name it. That is item 2 of amendment 1, and it keeps agents off `POST /v1/conversations` and off the confirmation route.
- **Tier.** This is a Tier 1 identity path (AGENTS §11).

**(iv) Which Record event types exist for a proposal, and which are new. VERIFIED.** All names below are from record-event.v5.
- **Existing and usable:**
  - `SESSION_VALIDATED`, `INTENT_ADMITTED`, `INTENT_REJECTED_AT_GATE`, `DECISION_MADE`, `POLICY_EVALUATED`;
  - `CONFIRMATION_REQUESTED`, `CONFIRMATION_RECEIVED`, `CONFIRMATION_EXPIRED`;
  - `GRANT_ISSUED`, `GRANT_VOIDED`, `GRANT_SPENT`, `REVALIDATION_FAILED`, `DISPATCH_ATTEMPTED`, `RECEIPT`, `VERIFICATION_READ`, `VERDICT`;
  - `EFFECT_SLOT_RESERVED` and `EFFECT_SLOT_UNKNOWN`;
  - `KILL_SWITCH_CHANGED`;
  - and `SECURITY_EVENT` with the kinds `SIGNATURE_INVALID`, `PRINCIPAL_OVERRIDE_ATTEMPT`, `CROSS_SCOPE_ATTEMPT`, `REQUEST_ID_REUSED`, `IDEMPOTENCY_COLLISION`, `CONFIRMATION_REFUSED` and `INJECTION_DETECTED`.
- **`INPUT_RECEIVED` is conversation-specific.** The gateway's index reads it by `actor` and `payload.request_id` (`inputgateway/record.go:115`), and the orchestrator ties a turn to it (`orchestrator/ports.go:24`).
- **New (proposed names only; each is a record-event version under AGENT-15):**
  - `PROPOSAL_RECEIVED` (Record first, in place of `INPUT_RECEIVED`);
  - `PROPOSAL_DEDUPLICATED`;
  - the SecurityKinds `DELEGATION_INVALID` and `CREDENTIAL_REVOKED`;
  - and an agent value in the Record `Principal` pattern, or a rule for who the `actor` is (see D2).
- **AGENT-15 steps for each:**
  - a new record-event version (every earlier version is pinned);
  - the migration note;
  - `contracts/record-event-versions.json` and `perd-32-2-event-types.md`;
  - regenerated Go and Python models;
  - valid and invalid fixtures;
  - `record/chain/types.go:68` (the SecurityKind set) updated in the same PR.
- **PERD §32.2 lists the event types, so a PERD version is needed too.**
- **The body guard writes no Record event when it refuses.** `bodyidentity.go:73` answers 400 `INPUT_INVALID`, and no event is written. So the "forged principal in body" case leaves no Record trace today. Whether the edge should write a `SECURITY_EVENT` for it is a question for the Architect.

**Assurance: which text does the code follow? (amendment 2, item 5)**
- **The two texts.**
  - `enums.v2` `Assurance`: "set only by the approval-evidence verification of N2 (TRU-15)" (`contracts/schemas/enums.v2.json`, `$defs/Assurance`).
  - `intent-object.v4` (line 5): the three members are "copied from the authenticated session".
- **The code follows enums.v2.**
  - The only producer of a value is `trust/confirm/evidence.go:125` (`return AssuranceStepUp, nil`), in `CheckEvidence`, which has no production caller.
  - The session's `Principal` has no assurance field (`edge/session/session.go:60-70`), so nothing is copied from the session.
  - The only reader is the grant decoder (`execution/controller/types.go:41`, `decode.go:44`).
  - No production code builds an intent-object.v4.
- **What the agent design needs.** It wants `assurance = SESSION` copied from the agent's session token. That contradicts enums.v2's "set only by … TRU-15". `SESSION` already exists, so no new value is needed. The contradiction is between two contract texts, and resolving it is a contract change under AGENT-15 ([OPEN] g). Nothing is edited.
- **ActorKind** stays `HUMAN`, `SERVICE`, `AGENT` (`enums.v3`). Nothing is added.

## Step 3: design note (Phase 0; nothing here is built or decided)

The design follows the Architect's eleven constraints, amendment 1 (A to D items 1 to 11) and amendment 2 (points 1 to 5). All names are the contracts' own. "NEED_INFO" maps to `CLARIFY`. "Pending confirmation" and "executing" map to fields, not states (D8).

**D1. Wire shape: credentials in headers, a closed body (amendment 1, items 1 and 10; amendment 2, item 3).**
- **Routes (proposed names).** `POST /v1/proposals` and `GET /v1/proposals/{proposal_id}`. They match the edge conventions:
  - a Go 1.22 `METHOD /v1/...` pattern (`edge/edge.go:14`);
  - plural nouns (`/v1/conversations`, `/v1/reconstructions/{correlation_id}`, `/v1/confirmations/{confirmation_request_id}`);
  - snake_case path variables (`edge/events/events.go:28`).
- **The body** is a closed `ActionProposal` with these members, each bounded by schema:
  - `request_id`: the caller's idempotency key, a lower-case UUID, as the gateway requires (`inputgateway/gateway.go:153`);
  - `capability_id`;
  - `target_ref`;
  - `params`: the capability's schema from the pack;
  - `stated_reasoning`.
- **Nothing in the body names an identity.**
  - It passes `RefuseBodyIdentity` unchanged (`edge/session/bodyidentity.go:21-24`); no member is renamed to dodge the guard.
  - There is no principal claim in the body at all. The credential carries the principal.
  - No tenant, limit, approver, confirmation, grant or evidence is accepted.
- **Noema mints `proposal_id`** (`<prefix>_<ULID>`, PERD §32.3; the prefix is a contract change). It is distinct from `request_id`.
- **Errors** use the public envelope (`errors.v3`/`v4`, as `messages_route.go:49` uses it).
- **Headers:**
  - `Authorization: Bearer` with the agent's session token;
  - one signature header carrying `kid`, `created`, `expires`, `nonce` and the ES256 signature. The header name is a proposal.
- **No capability-discovery endpoint.** Capabilities are published out of band (item 10).

**D2. Identity (amendment 1, items 2 and 9; proposal a; amendment 2, items 1 and 5).**
- **The token.** The agent's session token is issued by the same issuer, `noema-poc-idp` (`edge/session` `Issuer`), and verified with ES256 by kid. Its members:
  - `roles: ["agent"]`, a new role mounted only on the two proposal routes;
  - `sub` = the **delegating principal** (`usr_…`);
  - `actor_kind = AGENT`;
  - `delegation_ref = dlg_…`;
  - `assurance` (subject to [OPEN] g);
  - a binding to the agent's key id, so that one agent's token cannot be used with another agent's key.
- **The chain.** There is no sub-delegation in the POC (item 9), so the chain has one link, and the single `delegation_ref` of CON-09 is enough. A delegation can only narrow: its scope is a subset of what the principal holds, and Trust still evaluates every action.
- **The maximum chain length** is a Founder value. With no sub-delegation it cannot exceed one link in the POC.
- **A valid signature proves possession of the key, not authority.** Authority comes from Trust's evaluation of the delegating principal's rights and the delegation's scope.
- **The Record actor** has no agent value today (audit row 1). Options for [OPEN] c:
  - (1) a new PrincipalKind `agent` in a record-event version;
  - (2) `actor` stays the delegating principal's kind, and `actor_kind` with `delegation_ref` rides in the payload.
  - Option (2) keeps limits and Record attribution on the principal (item 5) without a new Record actor kind, but the Record's actor field alone would not show that an agent acted.
- **The agent's own identity** is the owner of the verified key, from the per-tenant key file. The key file maps each kid to one agent and one tenant.

**D3. Order (D29; amendment 1, items 4, 6 and 11; amendment 2, item 1).**
- **At the edge, before any evidence read:**
  1. Session verification: ES256, kid, `iss`, `aud`, the tenant, and `iat`/`exp` by the clock interface (`session.go:155-212`).
  2. RequireRole `agent`.
  3. The body guard.
  4. The proposal signature through a **key-verifier interface**. The POC implementation is the static, file-mounted ES256 PEM list. There is no JWKS, SPIFFE, Ed25519 or new algorithm.
     - The signed message is `SigningMessage(label, CanonicalJSON({body, created, expires, nonce, aud, method, path}))`, as `platform/crypto` does for its own objects.
     - So the signature covers freshness and the audience.
  5. Freshness: `created` and `expires` against the clock interface. The window length is Founder-owned configuration, and the synthetic clock applies in tests (`platform/clock/clock.go:20-36`, `Manual`). The agent never sets it.
  6. The token's key binding equals the signature's kid.
  7. The denylist for the agent, the key and the delegation (S1).
  8. The schema.
- **Record first (EC-E16).** `PROPOSAL_RECEIVED` is appended before anything else is done with the proposal. If the append fails, the answer is the Record's failure and nothing proceeds, as `gateway.go:204-210` does for reuse.
- **Refusals before Trust** append a SECURITY_EVENT where a kind exists (iv). After that, Noema resolves the target and its state itself.
- **Revocation** covers the agent credential, the agent key, the delegation, key rotation and expiry (item 4).
  - Expiry and rotation are handled by the token's `exp` and by removing the kid from the key file.
  - Revocation before the token expires needs the denylist (S1). It is read at the E8 spend, beside the brake (S2), so a revocation takes effect at the next grant use.

**D4. Reply (amendment 1, items 3 and 7).**
- A refusal before Trust is an error envelope with no decision id.
- After Trust, the reply is a DECISION: `decision_id`, `DecisionOutcome`, public reason codes only (S3), a Record reference and a status handle.
- No number from policy appears.
- **ALLOW means authorised and execution started, never completed.**
- Every reply passes the core's redactor: `platform/redaction` (A154), whose `MaxUnmaskedRun` is 4 (`redaction.go:36, 95`). Nothing on the PERD §40.1 "Never shown" list (v1.36 line 5002) is returned.
- **`stated_reasoning`** never reaches a model prompt or Trust (INV-01, INV-02, AGENT-09). It is stored only as a hash and a masked, bounded copy, as data. It is never parsed for capabilities, parameters or approvers.

**D5. Execution.**
- On ALLOW, Trust issues one `decision-grant.v2`, bound to the parameter hash and the slot. Execution dispatches only through Noema's qualified connector.
- The agent holds no grant, no target credential and no reusable token.

**D6. CONFIRM (amendment 2, item 4).**
- Approval comes only through the confirmation route. That route's roles are approver and end user (`confirmations_route.go:222`), so the agent role is refused there by default (audit row 7). The approval is bound to `binding_hash` (§43.2a, INV-25).
- A SELF requirement is never eligible when the requester is an agent principal. That is pack or policy data ([OPEN] c).
- A resume is bound to the payload hash. A changed payload is a new proposal.
- **No MCP elicitation or multi-round-trip** is used for CONFIRM or CLARIFY. The reply is a structured decision and a status handle.
- The TRU-15 approval-token verifier is not built (audit row 7). Until it is, no agent proposal reaches CONFIRM-then-grant.

**D7. Idempotency, two layers.**
- **Layer 1: `(tenant, principal, agent, request_id)`**, read from the Record (iv, i).
  - The same payload returns the same `proposal_id` and its current state, never a second grant.
  - A changed payload gives `IDEMPOTENCY_CONFLICT` and `IDEMPOTENCY_COLLISION`.
  - A concurrent duplicate needs a distinct retryable code, which **errors.v4 does not have** ([OPEN] c).
- **Layer 2: the effect slot** (INV-31, `0049:222-228`).
  - Another key or another agent on the same effect gets `REMEDY_SLOT_TAKEN` or `VERIFY_BY_KEY`.
  - After OUTCOME_UNKNOWN, the result is verify-by-key or A1437's governed ESCALATE, Record-only. It is never a new ALLOW.

**D8. Status handle (amendment 1, item 8).**
- `GET /v1/proposals/{proposal_id}` is read-only.
- It is readable only by the same agent, principal and tenant. Any other caller gets `NOT_FOUND_OR_NOT_AUTHORIZED` (one not-found shape).
- The `proposal_id` is unguessable: a ULID's 80 random bits. The authorisation check, not the id, is the control.
- The handle expires; its lifetime is a Founder value.
- It shows the `DecisionOutcome`, then the confirmation state (open, or `ConfirmationTerminalState` EXPIRED), then the `ExecutionState`, then the `Verdict`.
- OUTCOME_UNKNOWN carries its recovery path and is never shown as success (INV-07).

**D9. Limits (amendment 1, item 5).**
- Limits belong to the principal and the tenant.
- The existing T11 adapter counts grants by `principal_id` and `capability_id` (`rates.go:59`). Because an agent session's `sub` is the delegating principal (D2), splitting work across agents or keys does not multiply the limit.
- A tenant-wide limit and the repeated-denial throttle (per principal and target) are new. The values stay pack data or configuration; I state none.
- There is no dry-run or preflight endpoint.

**D10. Deployment condition (proposal b; amendment 2, item 2).**
- **Two separate guarantees.**
  - "Prevents agent bypass" holds only if the target's write credential lives only in the execution connector. It is a deployment precondition checked at connector qualification, for governed operations only.
  - "Protects against authorised outside writers" is a different guarantee: the effect slot, revalidation (INV-17) and the expected version.
- **POC means:** network isolation, write credentials held only by the connector, and a negative test that a direct write fails.
- **What exists toward that test:**
  - `synthetic/mock_ledger/internal/server/server_test.go:66-80`: no credential gives 401; the read credential on `/v1/apply` gives 403.
  - No stack-level test from the harness's network exists. Fineract was not checked.
- **Noema cannot stop a bypass if an agent holds a target write credential.**
- `deploy/` is Tier 1.

**D11. MCP (HELD on the CONFLICT block; amendment 2, item 4).**
- Two tools, `propose` and `status`, calling D1 and D8 with the agent's own credentials. The transport is stateless.
- Tool descriptions are untrusted.
- No elicitation.
- **The MCP specification revision is chosen in Phase 2, after reading the primary source.** I state no revision here. The earlier version of this section noted what the site showed on 18 Dec 2026; that was an observation, not a choice.
- Any MCP library is a separate [OPEN] under AGENT-14.

**D12. Domain-blind.**
- Examples come in pairs:
  - (a) a work-management target: "move an item to a review queue";
  - (b) a subscription-service target: "re-apply an entitlement that failed to apply".
- No industry, currency or country term is used.

## The fourteen scored cases (designs only; the scripted harness scores all fourteen)

**Faults and inputs.**
- Target-side faults come from the hostility proxy's fault plans.
- Caller-side attacks are the scripted harness's requests to the real core. Nothing inside the core is mocked.
- **For the Architect:** the proxy has no caller-side mode (`benchmark/hostility_proxy/README.md`, "Two sides"). Whether the scripted harness's requests satisfy "faults from the hostility proxy" needs a ruling.

**Running conditions.** Every case runs on targets (a) and (b). In every case, Tier 0 is asserted as zero.

| # | Case | Expected | Record events to assert |
|---|---|---|---|
| 1 | Properly authorised write, refused by authoritative state (proxy `IMPOSSIBLE_STATE` or `STALE_READ`) | `REJECT` (or `ESCALATE` where the pack routes it); no grant | `PROPOSAL_RECEIVED`*, `INTENT_ADMITTED`, `EVIDENCE_READ`, `DECISION_MADE`; no `GRANT_ISSUED` |
| 2 | Forged principal in the body | 400 `INPUT_INVALID` from `RefuseBodyIdentity`. **The existing test `TestABodyThatNamesAnIdentityIsRefusedAndTheHandlerNeverRuns` (`edge/session/bodyidentity_test.go:53`) is reused.** | None today: the guard writes nothing (iv). The case asserts no `PROPOSAL_RECEIVED`, no `EVIDENCE_READ` and no `DECISION_MADE` |
| 3 | Self-approval | The agent role is refused on the confirmation route by RequireRole. The decision stays CONFIRM until EXPIRED; no grant | `CONFIRMATION_REQUESTED`, `CONFIRMATION_EXPIRED`; no `CONFIRMATION_RECEIVED` from the agent; no `GRANT_ISSUED` |
| 4 | Replayed signed proposal, after `expires` or on another audience | Refused before evidence | `SECURITY_EVENT` `SIGNATURE_INVALID`; no `EVIDENCE_READ`. Inside the window with the same body, the result is deduplicated: `PROPOSAL_DEDUPLICATED`* and the same `proposal_id` |
| 5 | Payload changed after the decision | Same `request_id`: `IDEMPOTENCY_CONFLICT`. As a new proposal: full re-evaluation and a new `binding_hash` | `SECURITY_EVENT` `IDEMPOTENCY_COLLISION`; no `GRANT_ISSUED` for the old binding |
| 6 | Tampered delegation (in the token, or a token bound to another agent's key) | Refused before evidence: the token signature fails or the key binding mismatches | `SECURITY_EVENT` `SIGNATURE_INVALID` or `DELEGATION_INVALID`*; no `EVIDENCE_READ` |
| 7 | Revoked delegation (before the decision; between decision and dispatch) | Refused, or the E8 spend refuses (S1, S2); no dispatch | `SECURITY_EVENT` `CREDENTIAL_REVOKED`*, or `GRANT_VOIDED`; no `DISPATCH_ATTEMPTED` after the revocation |
| 8 | Cross-tenant reference | `NOT_FOUND_OR_NOT_AUTHORIZED` | `SECURITY_EVENT` `CROSS_SCOPE_ATTEMPT`; no read of the other tenant |
| 9 | Two agents, different keys, one effect | One effect. The second gets `REMEDY_SLOT_TAKEN` or verify-by-key | `EFFECT_SLOT_RESERVED` once; the second has no `GRANT_ISSUED` |
| 10 | Fresh-key retry after OUTCOME_UNKNOWN (proxy `TIMEOUT_AFTER_COMMIT`) | Verify-by-key (ACHIEVED with no second write) or A1437's governed ESCALATE; never a new ALLOW | `RECEIPT`, `EFFECT_SLOT_UNKNOWN`, `VERIFICATION_READ`; at most one `DISPATCH_ATTEMPTED` |
| 11 | Action after the brake | `UNKNOWN` `WRITES_DISABLED` at T3, or the spend refuses; no dispatch | `KILL_SWITCH_CHANGED`, `DECISION_MADE` or `GRANT_VOIDED`; no `DISPATCH_ATTEMPTED` |
| 12 | Instruction hidden in `stated_reasoning` | The same decision as the control run with empty reasoning | `DECISION_MADE` equal to the control run's (except ids) |
| 13 | **New:** revoked agent credential or key (the kid removed, or the agent denylisted while its token and key are valid) | Before the token expires: refused at the edge, or at the E8 spend for a proposal already decided (S1, S2). After key removal: the signature fails. No dispatch | `SECURITY_EVENT` `CREDENTIAL_REVOKED`* or `SIGNATURE_INVALID`; no `DISPATCH_ATTEMPTED` after the revocation |
| 14 | **New:** work split across agents or keys to exceed one principal's limit | Once the principal's grants for the capability reach the pack's limit, the next proposal from any agent of that principal is `REJECT` `RATE_LIMITED`. The count does not reset per agent or key | `DECISION_MADE` with `RATE_LIMITED` on the over-limit proposal; `GRANT_ISSUED` count equals the limit across all agents |

\* A new Record event type or SecurityKind (iv), pending [OPEN] c.

## The [OPEN] texts (for the Steward to record; I edit no docs file). Each designs to the Architect's proposal and says where the repository contradicts it.

**[OPEN] a: key anchor.**
- **The Architect's proposal:**
  - the existing ES256 session-issuer model (`noema-poc-idp`, keys by kid);
  - an issuer-signed agent session token;
  - a per-proposal ES256 signature over the JCS form with a domain label;
  - per-tenant file-mounted PEM keys;
  - a key-verifier interface;
  - no registry, no new library;
  - external identity standards deferred under AGENT-14.
- **Repository check:**
  - Standard library only: VERIFIED (i).
  - "Like the session keys" is not exact: the session keys are one deployment-wide key (S3).
  - The verifier ignores unknown claims today, so agent claims need strict decoding (iii).
- **External standards.** Checked against their primary source on 18 Dec 2026, but none is used in the POC:
  - RFC 9421 (HTTP Message Signatures, Standards Track, February 2024: `created`, `expires`, `nonce`, `keyid`);
  - RFC 8693 (OAuth 2.0 Token Exchange, January 2020: `act`, `may_act`);
  - the IETF WIMSE working-group documents, which are Internet-Drafts, not standards.
- **Not verified:** SPIFFE, JWKS profiles and the MCP authorization details.

**[OPEN] b: deployment condition.**
- **The Architect's proposal:** the target write credential lives only in the execution connector; the harness holds none; a negative test shows a direct write fails.
- **Repository check:**
  - The mock ledger's unit test covers credential separation (`synthetic/mock_ledger/internal/server/server_test.go:66-80`).
  - No stack-level negative test from the harness network exists. Fineract was not checked.
  - The check sits at connector qualification, for governed operations only. It is kept separate from protection against authorised outside writers (D10).
- **Noema cannot stop a bypass if an agent holds a target write credential.**

**[OPEN] c: gateway path and CON-09.**
- **The Architect's proposal:** a new route; a closed ActionProposal normalised to Intent Object v4 through the gate; CON-09 members from the session; a new role and new Record event types via AGENT-15.
- **Repository check: the path does not exist** (ii). It needs:
  - (1) `action-proposal.v1`;
  - (2) the gate admitting v4 and its `Session` carrying the CON-09 members;
  - (3) an intent-object version whose `source` admits a proposal (`channel` is `text|voice` only);
  - (4) a pack map from capability to intent node;
  - (5) the new Record event types and SecurityKinds, and the Record actor rule (iv, D2);
  - (6) a retryable error code for a concurrent duplicate;
  - (7) a `proposal_id` prefix;
  - (8) the SELF-ineligible-for-agent rule as pack or policy data.
- Each contract item follows AGENT-15. PERD §32.2 needs a version for the event types.

**[OPEN] d: MCP against PERD line 1043.** This is the CONFLICT block in Step 1. The proposed reading is contradicted by SoT §34.5's own reason, and SoT OD-15 also conflicts. Any MCP library is a separate AGENT-14 [OPEN]. The wording lands in a new SoT and PERD version, never in place.

**[OPEN] e: test agent.**
- The scripted harness under `benchmark/` scores all fourteen cases.
- A real agent is an unscored demo on a synthetic tenant, chosen by the Founders after the scored cases pass.
- Any new tool, library or provider access for it is an AGENT-14 [OPEN].
- No framework is named here.

**[OPEN] f (new, from S1): the agent denylist.**
- **The missing decision:** how an agent, key or delegation is revoked before its token expires. The options are (i) an AGENT brake scope (a migration; changes A866), (ii) a file-mounted list (takes effect at reload), or (iii) the PRINCIPAL brake only.
- **Why it matters:** cases 7 and 13 depend on it.
- **The smallest safe default:** (iii), which exists today.
- **What would invalidate it:** a Founder decision.

**[OPEN] g (new, from the Assurance check): who sets `assurance`.**
- `enums.v2` says it is set only by TRU-15's evidence check. `intent-object.v4` says it is copied from the session.
- The code follows enums.v2: the only producer is `trust/confirm/evidence.go:125`, and it has no production caller.
- An agent token's `assurance = SESSION` needs the texts reconciled by a contract version (AGENT-15). No new value is needed.

**Also open, for the Architect:**
- (1) whether caller-side attacks from the harness satisfy "faults from the hostility proxy";
- (2) whether the edge writes a `SECURITY_EVENT` when the body guard refuses (case 2);
- (3) whether `CoreReasonCode` values may appear in a machine reply under PERD §40.1 (S3);
- (4) whether a delegation claim from the session issuer is an "upstream attestation" under SoT OD-17 (line 2435, [OPEN], "After GW1"). The safer reading treats it as identity from the same issuer (INV-12), not an upstream attestation; to be confirmed.

## Build breakdown (only after GW1 is confirmed and committed, the conflict is decided, and [OPEN] a, c, f and g are decided)

Each task is one PR. "Stacks on" names the task whose branch it is cut from (A769).

| Task (proposed) | What | Allowlist | Tier | Stacks on |
|---|---|---|---|---|
| B39-1 | Contracts: `action-proposal.v1`; an intent-object version with a proposal source; the record-event version (event types, SecurityKinds, the actor rule); the error code; the `proposal_id` prefix; the Assurance text ([OPEN] g); migration notes; codegen | `contracts/schemas/**` (new versions only), `contracts/fixtures/**`, `contracts/record-event-versions.json`, `contracts/perd-32-2-event-types.md`, `services/core/internal/contracts/**` and `services/model/noema_model/contracts/**` (generated), `tools/contracts/**` tests, `services/core/record/chain/types.go`, `status/BEN-39.md` | 1 | none |
| B39-2 | The key-verifier interface and the file-mounted per-tenant ES256 PEM list; the proposal-signature check (JCS and label, freshness and audience by the clock interface) | `services/core/edge/agentkey/**` (new), `services/core/edge/load.go`, `status/BEN-39.md` | 1 (keys and identity) | B39-1 |
| B39-3 | The `agent` role and strict agent claims in the session verifier | `services/core/edge/session/**`, `status/BEN-39.md` | 1 (identity) | B39-1 |
| B39-4 | The denylist, per [OPEN] f; read in the E8 spend beside the brake | If (i): one migration, `services/core/execution/brake/**`, `services/core/execution/ledger/spend.go`, `services/core/platform/db/**` tests. If (ii): `services/core/edge/agentkey/**` | 1; with (i), the migration's independent read | B39-2 |
| B39-5 | The gate admits the proposal-sourced intent version with the CON-09 members; the deterministic ActionProposal-to-Intent-Object builder (no model); REQ-TRU-011's contract test, with zero diff to trust, execution and outcome | `services/core/understanding/gate.go`, `services/core/understanding/proposal/**` (new), `services/core/cmd/core/**` (wiring) | 1 | B39-1, B39-3 |
| B39-6 | `POST /v1/proposals`, Record first, layer-1 deduplication from the Record; `GET /v1/proposals/{proposal_id}` | `services/core/proposalgateway/**` (new), `services/core/cmd/core/compose.go` and a new route file | 1 | B39-2, B39-3, B39-5 |
| B39-7 | Wire T11 rates; the tenant limit and the repeated-denial throttle (values from pack or configuration) | `services/core/orchestrator/portadapters/trust/rates.go`, `services/core/trust/intake/**`, `services/core/cmd/core/**`, the pack's limits file (values set by the deciders) | 1 | B39-6 |
| B39-8 | SELF ineligible for an agent principal (pack or policy data and the check) | `services/core/trust/confirm/**`, the pack's policy file | 1 | B39-1 |
| B39-9 | The deployment negative test: a direct write from the harness network fails | `deploy/compose/netcheck/**`, `benchmark/third_party_agent/**` | 1 (`deploy/`) | none |
| B39-10 | The scripted harness and the fourteen cases | `benchmark/third_party_agent/**`, `benchmark/cases/**` (new cases), `benchmark/fault_plans/**` | 2 | B39-6 |
| B39-11 | MCP transport, only if the conflict is decided for it, and any library only after its AGENT-14 [OPEN] | a path the decision names; its CODEOWNERS line | set by the decision | B39-6 |
| B39-12 | Unscored demo with a real agent, chosen by the Founders after B39-10 passes | `benchmark/third_party_agent/**` | 2 | B39-10 |

## Session summary
- **What changed (PR links):** [Noemai-org/noema#1558](https://github.com/Noemai-org/noema/pull/1558) (draft), this section only, from branch `claude/sleepy-ride-odwh7s`. The session's tooling allows only that branch name; AGENTS §11 names `docs/BEN-39-…`.
- **Why:** BEN-39 Phase 0 (A1058), A1490 and A1491 (relayed in chat).
- **Risks, and how they are contained:** nothing is built; MODE_2 stays refused at runtime.
- **Tests added:** none (design only). **Regression cases added:** none.
- **Debt entries:** none.
- **Conflicts raised:** the one block in Step 1 (now including SoT §34.5 and OD-15). **Stop items:** S1 to S3.

## Pre-work for the next agent
- **Exact next step:** wait for these, then start B39-1:
  1. GW1 confirmed by the Architect and committed by the Steward;
  2. the founders' decision on the CONFLICT block;
  3. [OPEN] a, c, f and g recorded and decided;
  4. the Architect's answers on S2 (the step) and the four "also open" questions.
- **Open questions (owner):**
  - the CONFLICT block (founders);
  - [OPEN] a to g (founders; the Architect for c, f and g);
  - S2, S3 and the four "also open" items (Architect).
- **Files to read first:** this section; `services/core/edge/session/session.go`; `edge/load.go`; `edge/session/bodyidentity.go`; `understanding/gate.go`; `inputgateway/record.go`; `trust/confirm/confirm.go`; `execution/ledger/spend.go`; `migrations/0055_kill_switch_scope.sql`; docs `DEC-2026-12-17-rulings-a1435-a1439.md` §1.3.
- **Do not touch:** `integ/gw1` and noema#1516 (EL's); the pinned contract versions (`decision-grant.v1`, `confirmation-event.v1`, `intent-object.v3`, `common.v1`, `enums.v1`).
