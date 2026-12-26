# Data-flow diagrams (production spine, as built on 22 December 2026)

Date: 2026-12-22 · Task: SEC-23 (P12) · Status: draft for the Security Reviewer's read. Derived and non-normative; it points to the SoT (v1.18, Interim until its pull request merges) and the code, and defines nothing. All data in the repository is SYNTHETIC. No compliance claim is made.

Author: the Integration Owner. Companion to [`threat-model.md`](threat-model.md), whose boundary numbers (B1 to B18) and threat identifiers (`PT-NN`) these diagrams use.

## How to read this

- Every arrow has an identifier (`F1`, `F2`, ...). The table under each diagram gives, for each arrow: the **data class**, the **authentication** of the caller, **what is masked or withheld** (AGENT-13, SoT 47.1), and the **code that makes the arrow real** (a path under `services/core` unless it starts with `deploy/`, `ui/` or `services/model`). An arrow with no code behind it is drawn dashed and listed under "not built".
- A solid arrow was checked against the package named in the table. A dashed arrow is planned or exists only in an open pull request; the table says which. The diagrams were not run; the named tests and the netcheck matrix prove the network rules, and the Compose file declares the networks.
- "Mask" in this repository means: no digit run longer than four reaches a log, trace, event or the Record (ruling A154: `platform/redaction`, `record/payloadguard`, `services/model/noema_model/platform/masking.py`).

### Data classes

| Class | What it is | Handling rule |
|---|---|---|
| DC-P | Personal or financial data of the enterprise's customer (names, account facts, transaction facts, amounts) | Minimum necessary; masked outward; synthetic only in the POC; never to a provider unmasked |
| DC-I | Identity: session claims (`sub`, tenant, role), agent identity, operator certificate subject | From authentication only (INV-12); never from a body, text or model output |
| DC-D | Decision objects: intent, decision record, grant, confirmation, binding hash, receipt, verdict | Canonical, signed or hashed, bound to tenant; model output among them is untrusted until the schema gate |
| DC-R | Record events (hash-chained, signed) | Append-only; payloads pass the digit-run guard |
| DC-S | Secrets: signing keys, grant keys, database passwords, TLS keys, integration credentials, provider keys | File-mounted, mode 0400, owner-checked; never in a log, a fixture, a prompt or the model's context |
| DC-C | Configuration and authority data: packs, policy, capability descriptors, limits, mode configuration (planned) | Manifest-pinned; changes are versioned and recorded |
| DC-T | Logs, traces, metrics | Through the redactor; correlation chain only; no payloads |
| DC-A | Raw audio | Never kept, never logged, never in a repository; refused at the gateway today |

## Level 0: context

```mermaid
flowchart LR
  subgraph clients["Clients"]
    cust["Customer (browser, host page)"]
    appr["Approver"]
    oper["Operator"]
    agent["Agent, Mode 2 (not on main)"]
  end
  subgraph noema["Noema (two deployables)"]
    core["Core service (Go)"]
    model["Model service (Python)"]
    ops["ops process (control plane)"]
  end
  pg[("PostgreSQL")]
  tmp["Temporal"]
  target["Enterprise system (target)"]
  prov["Model and speech providers"]
  partner["Partner callback receiver (not built)"]
  cust -->|"F1 bearer session token, plain HTTP on edge_net"| core
  appr -->|"F2 bearer session token"| core
  oper -->|"F3 mutual TLS, operator CA"| ops
  agent -.->|"F4 signed proposal"| core
  core -->|"F5 mutual TLS"| model
  model -->|"F6 mutual TLS"| core
  model -->|"F7 provider egress"| prov
  core -->|"F8 per-tenant per-power logins"| pg
  ops -->|"F9 admin emitter login"| pg
  core -->|"F10 TLS 1.3"| tmp
  core -->|"F11 connector, integration credential"| target
  target -->|"F12 reads, untrusted evidence"| core
  core -.->|"F13 signed callback (guard only)"| partner
```

| ID | Flow | Data class | Authentication | Masked or withheld | Evidence in the code |
|---|---|---|---|---|---|
| F1 | Customer to core, `POST /v1/conversations`, `POST /v1/conversations/{ref}/messages`, `GET .../events`, `GET /v1/investigations/{id}`, `GET /v1/reconstructions/{id}` | DC-P (text the customer typed), DC-I | ES256 session token, one role, 15-minute ceiling | Body names no identity; a refusal echoes no run of five digits; the correlation id is minted by the edge | `edge/session/session.go:171`; `inputgateway/handler.go:15`; `edge/events/events.go:29`; `record/reconstruct/handler.go:17`; `cmd/core/investigation.go:30`; the listener is plain HTTP on `edge_net`: `cmd/core/main.go:110` |
| F2 | Approver to core, `GET /v1/confirmations/{id}/packet`, `POST /v1/confirmations/{id}` | DC-D (the approval packet, the answer), DC-I | Session token with the approver or confirming role; approval evidence check | The packet is masked and carries only verified facts | `cmd/core/approval_packet_route.go:63`; `cmd/core/confirmations_route.go:122`; `trust/approvalpacket`; `trust/confirm/evidence.go` |
| F3 | Operator to `ops`: five POST routes under `/v1/ops/tenants/{tenant}/` (the kill switch set and clear, freeze resolution, scoped brakes, connector qualifications) | DC-I (certificate subject), DC-C | Client certificate from the operator CA (a different CA from the service CA); TLS 1.3 | The identity is the certificate's common name, never a header or a body | `cmd/ops/opslistener/listener.go:156`, `:166` to `:170` |
| F4 | Agent to core (Mode 2) | DC-D (a signed proposal), DC-I (agent key id, delegation) | ES256 agent key from a static allowlist (A1500a, POC-only); the facade hop is mutual TLS | The coarse reason classes only (OD-P-230) | Not on `main`: open pull requests #1575 to #1597 (BEN-39). `cmd/core/facade_hop_listener.go`, `cmd/mcpfacade` exist at the tip of that stack only |
| F5 | Core to model, `POST /internal/v1/understanding:compile` | DC-P (the customer's text), DC-D (the pack view) | The core's client certificate; the model requires it | Digit runs longer than four are masked in the assembled prompt; no credential and no identity is sent as authority | `understanding/client.go:20`; `cmd/core/modelclient.go:73`; `services/model/noema_model/understanding/compiler/route.py:20` |
| F6 | Model to core, `POST /internal/v1/evidence/candidates` | DC-P (candidate-shaped data only: no free text), DC-D | Mutual TLS; the core verifies the model's client certificate; a tenant the core does not serve is 403 | The candidate response type has no free-text field (lint rule `candidates-api-shape`) | `cmd/core/internal_listener.go:21`, `:125`; on in the bench profile only: `deploy/compose/bench-stack.yml:109` |
| F7 | Model to providers | DC-P (masked prompt), DC-S (provider key) | Provider API key, held only in the model service | Masked digit runs; no principal, no tenant, no grant | `services/model/noema_model/providers/llm`; network `provider_egress` in `deploy/compose/docker-compose.yml` |
| F8 | Core to PostgreSQL | DC-P, DC-D, DC-R | One login per tenant per power; forced row-level security | Per-power roles; the Record's writer takes only signed events | `platform/db/tenant_isolation_test.go`; `deploy/compose/postgres/init.sh:59` to `:159`; the link is not TLS-protected by configuration (threat PT-38) |
| F9 | `ops` and the policy publisher to PostgreSQL | DC-R, DC-C | The admin emitter login of the tenant, read from a volume that only `ops` and the one-shot `policy-publisher` mount; the core does not (SEC-04) | - | `deploy/compose/bench-ops.yml`; `cmd/ops/README.md` |
| F10 | Core to Temporal | DC-D (workflow inputs: ids, not payloads) | Mutual TLS 1.3; the bench server requires the core's own certificate (STM-04) | Workflow code does no I/O; the SDK logger runs through the redactor | `cmd/core/worker_dial.go` (`temporalTLS`, `temporalLogger`) |
| F11 | Core to the enterprise system (write) | DC-P, DC-S (integration credential) | The integration credential of the connector | Idempotency key stored first; conditional write with a version token; the target's raw answer is hashed, not logged | `execution/connector/tier.go`, `execution/bridge`, `adapters`; lint rule `import-adapters` limits who may import `adapters` |
| F12 | Enterprise system to core (reads: evidence and the verdict's independent read) | DC-P (untrusted) | The runtime read credential, principal-scoped | Schema-validated, hashed, time-stamped; text from the target is data, never instructions | `evidence/layer`, `evidence/portread`, `outcome/verifier` (lint rule `verifier-independence`) |
| F13 | Core to a partner's callback receiver | DC-D (a signed `outcome.updated`) | HMAC-signed body | Only registered HTTPS hosts on 443 with public addresses | The guard is `platform/egress/egress.go`; **delivery is not built**: `outcome/callbacks` holds `doc.go` only (OUT-05) |

Not built: F4 (open PRs), F13 delivery, the operator console in front of F3 (UI-08), the enterprise IdP behind F1 (the IdP is synthetic: `cmd/synthetic-idp`).

## Level 1: the core, with the four powers

```mermaid
flowchart TB
  subgraph edgeL["Edge"]
    edge["edge: session check, role gate, body guard"]
    gw["inputgateway: closed body, request-id dedup"]
  end
  subgraph und["Understanding"]
    orch["orchestrator: conversation machine"]
    uc["understanding client and schema gate"]
  end
  model["Model service"]
  subgraph trustL["Trust"]
    intake["trust/intake and decide"]
    pol["policy, packs, authority, clocks"]
    grants["trust/grants: issue and sign"]
    conf["trust/confirm and approvalpacket"]
  end
  subgraph execL["Execution"]
    wf["workflows (Temporal worker)"]
    ctl["execution/controller: verify, revalidate, spend"]
    led["execution/ledger: serialisable spend"]
    brake["kill switch and scoped brakes"]
    conn["execution/connector: tier gate, bridge"]
  end
  subgraph outL["Outcome"]
    ver["outcome/verifier: independent reads"]
  end
  ev["evidence: layer, portread"]
  expl["explanation: template explainer"]
  rec["record: chain writer, reconstruct, verify"]
  adp["adapters (connectors)"]
  target["Enterprise system"]
  pg[("PostgreSQL")]
  edge -->|"G1"| gw
  gw -->|"G2 INPUT_RECEIVED"| rec
  gw -->|"G3"| orch
  orch -->|"G4 mTLS"| uc
  uc -->|"G5"| model
  orch -->|"G6"| intake
  intake -->|"G7"| ev
  ev -->|"G8 reads"| adp
  adp -->|"G9"| target
  intake -->|"G10"| pol
  intake -->|"G11 DECISION_MADE first"| rec
  intake -->|"G12 only after the Record"| grants
  intake -->|"G13 CONFIRM"| conf
  grants -->|"G14 decision_grant"| pg
  orch -->|"G15 in-process write path"| ctl
  orch -->|"G16 verdict request"| ver
  orch -->|"G17 escalation and watches"| wf
  wf -->|"G18 ExecuteGrant activity"| ctl
  wf -->|"G19 route grant request"| grants
  wf -->|"G20 VerifyGrant activity"| ver
  ctl -->|"G21 E1 signature, E4 revalidate"| grants
  ctl -->|"G22 E8 one transaction"| led
  led -->|"G23 reads"| brake
  led -->|"G24 GRANT_SPENT, DISPATCH_ATTEMPTED"| rec
  ctl -->|"G25 E9 once"| conn
  conn -->|"G26"| adp
  ver -->|"G27 own reads"| adp
  ver -->|"G28 verdict"| rec
  orch -->|"G29"| expl
  expl -->|"G30 EXPLANATION_RENDERED"| rec
  rec -->|"G31"| pg
```

| ID | Flow | Data class | Authentication | Masked or withheld | Evidence in the code |
|---|---|---|---|---|---|
| G1 | Edge to the input gateway | DC-P, DC-I | The verified principal is in the request context | Body guard first | `cmd/core/compose.go:129` |
| G2 | Gateway appends `INPUT_RECEIVED` | DC-R | Emitter `core-edge`, Ed25519 key | A keyed hash of the canonical body is stored, not the text (`NOEMA_INPUT_HASH_KEY_FILE`); audio refused | `inputgateway`; `cmd/core/wire_gateway.go:30`, `:34` |
| G3 | Gateway to the conversation machine | DC-P | In process | - | `orchestrator/conversation.go` |
| G4 to G5 | Machine to the model through the client and the gate | DC-P (masked), DC-D | Mutual TLS (F5) | The gate overwrites the principal and tenant, computes its own hash, rejects unknown fields; a rejection names reasons and never quotes the object | `understanding/gate.go`; `understanding/client.go` |
| G6 | Machine to Trust (intake) | DC-D | In process; the principal is the session's | - | `trust/intake`; `orchestrator/portadapters/trust` |
| G7 to G9 | Trust reads evidence through the evidence layer and connectors | DC-P (untrusted) | Runtime read credential | Schema-validated; hashed; freshness from `read_at` | `evidence/layer`, `evidence/portread`, `adapters` |
| G10 | Trust to policy, pack and authority | DC-C | In process | A pack loads only if its manifest digests match | `platform/packload`; `trust/policystore` |
| G11 | Trust appends `DECISION_MADE` before any grant | DC-R | Emitter `core-trust`, Ed25519 key (`NOEMA_TRUST_KEY_DIR`) | Payload guard | `trust/recorder`; `cmd/core/wire_decisions.go:47` |
| G12, G14 | Trust issues a grant, stored in `decision_grant` | DC-D | HMAC with a key id; the grant key ring is shared with Execution today | A `decision_grant` row is refused unless a `decision_record` with outcome ALLOW exists (migration 0012) | `trust/grants`; `cmd/core/wire_worker_ports.go:27` |
| G13 | Trust creates a confirmation request | DC-D | The binding hash covers the exact action | The packet is masked | `trust/confirm`; `trust/recorder` |
| G15 | The write runner calls the Execution controller in process (US-01, US-06) | DC-D | In process; the grant is issued by Trust first | Every move is recorded before the run goes on; a grant is never dispatched twice; the recovery budget is counted from the Record | `orchestrator/runwrite.go:11` to `:14` (the `WriteRunner` type and its comment), `:39` (the recovery budget counted from the Record) |
| G16 | The runner asks Outcome for the verdict | DC-D | In process | The runner decides, executes and verifies nothing itself | `orchestrator/runwrite.go:13` |
| G17 to G20 | Escalation and watch workflows run on Temporal; their activities call the controller (`ExecuteGrant`, never retried by Temporal), ask Trust for a route grant and ask Outcome for a verdict | DC-D (ids) | Temporal over TLS 1.3; the activities use the core's own ports | Workflow code does no I/O; the workflow never signs a grant itself | `workflows/activities.go:10`, `:54`, `:55`; `workflows/escalate.go:146`; `cmd/core/worker_dial.go` |
| G21 | Controller verifies the grant (E1) and revalidates (E4) | DC-D | Grant signature under the shared key ring | A bad signature voids the grant | `execution/controller/controller.go:65`; `cmd/core/wire_worker_ports.go:99`, `:106` |
| G22 to G24 | One serialisable spend: grant unspent, tenant switch, scoped brake, policy version, idempotency record, `grant_spend` (unique nonce), `GRANT_SPENT`, `DISPATCH_ATTEMPTED` | DC-D, DC-R | `execution_rw` login of the tenant; emitter `core-execution` | All or nothing: if the append fails, nothing is dispatched | `execution/ledger/spend.go:26`, `:90`, `:97` to `:103` |
| G25 to G26 | Dispatch exactly once to the connector | DC-P, DC-S | Tier gate at or above the capability's tier | The target's raw answer is hashed; the acknowledgement is not an outcome | `execution/controller/controller.go:16` to `:20`; `execution/connector/tier.go` |
| G27 to G28 | Outcome reads the target by its own reads and appends the verdict | DC-P (untrusted), DC-R | Emitter `core-outcome`, its own Ed25519 key (`NOEMA_OUTCOME_KEY_DIR`); a read credential | The verdict never imports Trust or Evidence; the receipt is never proof | `outcome/verifier`; `cmd/core/compose_verifier.go:42` |
| G29 to G30 | Explanation from verified facts, recorded before rendering | DC-P (masked), DC-R | Emitter `core-explainer` | Digit rule; blocked claims are recorded, not rendered | `cmd/core/compose_explainer.go`; `explanation` |
| G31 | The Record writer to PostgreSQL | DC-R | Per-emitter login; `record_insert_t` | One writer function; trigger-checked signature | `record/chain/chain.go:132`, `:148` |

## Level 2: signing and key custody

```mermaid
flowchart LR
  subgraph vols["Key files, mode 0400, owner-checked"]
    gk["grant keys: grant.hmac.N (shared ring)"]
    tk["core-trust.ed25519.N"]
    xk["core-execution.ed25519.N"]
    ok["core-outcome.ed25519.N"]
    ek["core-edge, core-evidence, core-explainer, orchestrator keys"]
    ak["admin.ed25519.N (ops only)"]
  end
  subgraph proc["The one core process"]
    trust["Trust"]
    exec["Execution"]
    outc["Outcome"]
    other["Edge, evidence, explainer, orchestrator"]
  end
  opsp["ops process"]
  gk -->|"K1 sign"| trust
  gk -->|"K2 verify"| exec
  tk -->|"K3"| trust
  xk -->|"K4"| exec
  ok -->|"K5"| outc
  ek -->|"K6"| other
  ak -->|"K7"| opsp
  trust -->|"K8 grant, HMAC"| exec
  exec -->|"K9 receipt, Ed25519"| db[("PostgreSQL: public keys, verify trigger")]
  outc -->|"K10 verdict and events, Ed25519"| db
  trust -->|"K11 events, Ed25519"| db
  other -->|"K12 events"| db
  opsp -->|"K13 admin events"| db
  db -.->|"K14 retired public keys kept"| ver["Offline and nightly verifiers"]
```

| ID | Flow | Data class | Authentication | What is protected | Evidence in the code |
|---|---|---|---|---|---|
| K1, K2 | The grant key ring is read by Trust (to sign) and by the Execution controller (to verify) | DC-S | Mode 0400, owned by the process user, no link, bounded size, one or two keys | **Whoever can verify can forge**: this is the gap SEC-20 closes | `trust/grants/keyfiles`; `cmd/core/wire_worker_ports.go:27`, `:99` to `:115`; `execution/controller/controller.go:23` |
| K3 to K6 | Each identity has its own Ed25519 key directory and an overlap setting (at most two active) | DC-S | The same checked reader | A key is never printed; an error names the setting, never a value | `execution/signing` (`LoadRing`); `cmd/core/wire_decisions.go:47`, `execution.go:24`, `compose_verifier.go:42`, `recorder.go:28`, `wire_gateway.go:30`, `compose_injection.go:185` |
| K7 | The admin key is held by `ops` only | DC-S | Mode 0400 on a volume only `ops` mounts | The core cannot sign an admin event; PERD 41.1 states the older limit that the core could | `deploy/compose/bench-ops.yml`; `cmd/ops` |
| K8 | A grant crosses from Trust to Execution as a signed document | DC-D | HMAC, key id `grant.hmac.N`, domain-separated by grant major | A v1 signature never verifies as v2 | `execution/controller/controller.go:62` to `:65` |
| K9 to K13 | Receipts, verdicts and events are Ed25519-signed and written under the emitter's login | DC-R, DC-D | The signature is checked in the database by a trigger under an active key of the emitter | Domain tags (`noema/record-event/v1\n`, receipt, verdict); malleable and degenerate forms refused; a forged row is refused for every credential | `execution/signing/signing.go:32`; `migrations/0013_receipt_signature.sql`, `migrations/0019_record_event_signature.sql`; `record/chain/forgery_test.go` |
| K14 | Retired public keys stay, so old events still verify | DC-C | An append-only key table | `TestARetiredKeyStillVerifiesWhatItSigned` | `record/verify`; `record/bundle/verify.go:98` |

Not built: the Signer and Verifier interfaces (SEC-19), the version- and algorithm-aware verifier (SEC-18, open PR #1604), Ed25519 grants with HMAC removed (SEC-20), the KMS-shaped interface (SEC-21). Private keys are never in PostgreSQL; the database holds public keys only (migration 0013 states it). SoT v1.18 section 47.4 withdraws the in-database verification, and `DEC-2026-12-22-founder-decisions-io` records the conflict with merged migration 0013 (the safer reading keeps it).

## Level 3: the Record and tenancy

```mermaid
flowchart LR
  subgraph writers["Writers, each an emitter login per tenant"]
    e1["core-edge"]
    e2["core-trust"]
    e3["core-execution"]
    e4["core-outcome"]
    e5["core-evidence, core-explainer, core-workflows"]
    e6["admin (ops)"]
  end
  fn["record_insert_t: signed, ENABLE ALWAYS trigger"]
  tbl[("record_event: append-only, hash chain")]
  subgraph readers["Readers"]
    rr["record_read: reconstruction route"]
    rv["record_verify: nightly job"]
    ex["export and offline bundle"]
  end
  anchor[("Write-once anchor store")]
  e1 -->|"R1"| fn
  e2 -->|"R1"| fn
  e3 -->|"R1"| fn
  e4 -->|"R1"| fn
  e5 -->|"R1"| fn
  e6 -->|"R1"| fn
  fn -->|"R2"| tbl
  tbl -->|"R3 read function only"| rr
  tbl -->|"R4 direct read, nothing else"| rv
  tbl -->|"R5"| ex
  rv -->|"R6 stops the tenant on a break"| tbl
  tbl -.->|"R7 chain head"| anchor
```

| ID | Flow | Data class | Authentication | What is protected | Evidence in the code |
|---|---|---|---|---|---|
| R1 | Each writer appends through the one function | DC-R | The emitter login of the tenant (`record_emitter__<tenant>__<emitter>`), password from its own file; plus the event's Ed25519 signature | An emitter with no registered key cannot append; the payload passes the digit-run guard | `deploy/compose/postgres/init.sh:148`; `record/chain/chain.go:148`; `record/chain/actors.json`; `TestAnEmitterWithNoRegisteredKeyCannotAppend` |
| R2 | The function inserts the row | DC-R | `record_append` owns the function; a BEFORE INSERT trigger verifies the signature, tenant, sequence, previous hash and emitter | A signed event cannot be moved to another position, chain or emitter | `migrations/0019_record_event_signature.sql` |
| R3 | The reconstruction route reads through a read function only | DC-R | A per-tenant `record_read` DSN, read from files named by tenant | The database, not the code, decides which tenant's chain a connection reads | `cmd/core/recordpools.go:20`; `platform/db/record_paths_test.go`: `TestAuditReadsTheRecordThroughTheReadFunctionOnly` |
| R4 to R6 | The nightly verifier recomputes the chain and every signature | DC-R | The `noema_verify` login (a member of `record_verify`, no runtime role is) | A break stops that tenant only and raises an alert | `cmd/record-verify`; `record/verify`; `.github/workflows/record-verify-nightly.yml` |
| R5 | Export and offline bundle verification | DC-R | Public keys only | Verifiable without the core | `record/export`, `record/bundle` |
| R7 | Chain heads are published to a write-once store | DC-R (hashes only) | A write-only credential | A consistent offline rewrite is detectable against an anchor | `record/anchor`; `.github/workflows/anchor-aws.yml`. **Not confirmed running live**: SEC-16 waits on a Founder (OD-P-155) |

Tenancy: every tenant table has `tenant_id`, forced row-level security and a policy bound to the login's tenant (`platform/db/tenant_isolation_test.go`); the six power roles (`trust_rw`, `execution_rw`, `outcome_rw`, `record_append`, `evidence_rw`, `orchestrator_rw`) are `NOLOGIN` groups with tenant-specific logins (`deploy/compose/postgres/init.sh:68` to `:73`).

## Level 4: the voice path

```mermaid
flowchart LR
  mic["Customer microphone (UI push-to-talk)"]
  ui["UI overlay"]
  stt["Speech provider, Intron (STT)"]
  vp["voice pipeline library: endpointing, confidence"]
  gw["Input gateway"]
  tts["Speech provider, Intron (TTS)"]
  core["Governed core path (Level 1)"]
  mic -.->|"V1 audio"| ui
  ui -.->|"V2 audio stream, no endpoint exists"| vp
  vp -.->|"V3 audio to provider"| stt
  stt -.->|"V4 transcript"| vp
  vp -.->|"V5 final utterance as text"| gw
  gw -->|"V6 channel voice, text, audio_ref null"| core
  core -.->|"V7 answer text"| tts
  tts -.->|"V8 audio back"| ui
```

| ID | Flow | Data class | Authentication | Masked or withheld | Evidence in the code |
|---|---|---|---|---|---|
| V1 to V5 | Audio to a transcript | DC-A | Session for the call; **no voice endpoint is mounted** | Raw audio is never kept without consent and never in a repository, a fixture, a log or a PR (AGENT-13, REQ-VOI-004); synthetic audio only (A180); no partner or real speech data until each provider's data terms are approved (R-18) | `services/model/noema_model/voice/README.md` ("No endpoint: nothing in `main.py` mounts a voice route"); the speech adapters are used by `baseline_run.py` only |
| V6 | The final transcript enters the same gateway as text | DC-P, DC-I | The session; voice grants no authority (the same canonical input; the same Tier 0 gates) | `voice.audio_ref` other than null is refused before anything is read or written | `inputgateway/README.md`; `TestAVoiceWithANonNullAudioReferenceIsRefusedAlike`; `TestAVoiceInputWithARetainedAudioReferenceIsRefusedAndOneWithoutIsHandedOnWithoutIt` |
| V7 to V8 | Spoken answer | DC-P (masked) | Provider key in the model service | Speech only where the capability matrix says YES and the provider is qualified; the text is always shown | `services/model/noema_model/voice/answer.py`, `services/model/noema_model/providers/speech` |

Not built: every dashed arrow (V1 to V5, V7, V8). VOI-20 (lab voice gate) builds the lab path; F-4 cuts the field work. The integrated provider is Intron behind separate STT and TTS interfaces (AGENTS section 6); Aethex AI, Indigenius and N-ATLAS stay refusing scaffolds.

## Level 5: the control plane and Mode 2 (open pull requests, not on `main`)

```mermaid
flowchart LR
  oper["Operator"]
  console["Operator console (UI-08, not built)"]
  ops["ops process: kill switch, brakes, freezes, qualification"]
  agent["Agent"]
  facade["MCP facade (plain HTTP in)"]
  hop["Core facade-hop listener (mutual TLS)"]
  gwy["Proposal gateway: the same boundary as a human"]
  core["Core (Level 1)"]
  oper -.->|"C1 planned"| console
  console -.->|"C2 planned, same ops path"| ops
  oper -->|"C3 mutual TLS, operator CA"| ops
  ops -->|"C4 admin emitter login"| pg[("PostgreSQL")]
  agent -.->|"C5 JSON-RPC over HTTP, agent token and signature"| facade
  facade -.->|"C6 mutual TLS, headers copied exactly"| hop
  hop -.-> gwy
  gwy -.->|"C7 Trust, Execution, Outcome"| core
```

| ID | Flow | Data class | Authentication | What is protected | Evidence |
|---|---|---|---|---|---|
| C1, C2 | Console to `ops` | DC-I, DC-C | Operator role with its own mode-change permission (TRU-20, planned) | No business logic in the UI; every change a Record event | Not built: UI-08, TRU-20, TRU-21 |
| C3, C4 | Operator to `ops` to the database | DC-I, DC-C, DC-R | Operator certificate; admin emitter login | Attributed to the certificate's subject | `cmd/ops/opslistener/listener.go:156`, `:216`; `execution/controlplane/switch.go` |
| C5 | Agent to the MCP facade | DC-I (token), DC-D (signed proposal) | The agent's own bearer token and proposal signature, forwarded unchanged | **The facade's own listener is plain HTTP** and no Compose file at any head of the stack names it (`deploy/compose/bench-agent-ingress.yml` mounts Mode 2 and no facade); the token crosses this hop in clear on whatever network carries it | Open PR #1595: `cmd/mcpfacade/main.go` (`srv.ListenAndServe`) |
| C6 | Facade to the core's hop listener | DC-I, DC-D | Mutual TLS (A1743); the core refuses a connection with no client certificate; the facade refuses a core that did not ask for one | A shared bearer token between the services is not allowed | Open PR #1595: `cmd/mcpfacade/hop.go`, `cmd/core/facade_hop_listener.go`; `TestA1743TheHopIsMutualTLSOnly` |
| C7 | The gateway runs the Mode 1 write path | DC-D | The agent's identity and delegation are carried into the grant (grant v2) | An agent can never self-confirm; the nine coarse reason classes only | Open PRs #1583, #1585, #1586, #1589 |

## What these diagrams do not show

- **Mode segment, ASSISTED approvals and the per-power grant keys.** None is built on `main`; they appear in `threat-model.md` section 8 as abuse cases with their tasks (TRU-20, TRU-21, UI-08, SEC-18 to SEC-21).
- **Voice, partner callbacks, the Mode 2 edge.** Dashed above.
- **Test infrastructure.** The oracle, the hostility proxy, the evil provider, `mock-case` and the Vellum targets sit on `bench_net` and `tushe_net` in test profiles only (PERD 65.1; `deploy/compose/netcheck/profiles.py`). No flow from them reaches a production path.
- **Networks.** The Compose file declares `edge_net` (internal), `svc_net` (internal), `data_net` (internal), `tushe_net` (internal), `bench_net` (internal), `provider_egress` (the model service only) and `ui_publish_net` (the UI only): `deploy/compose/docker-compose.yml:28` to `:50`. The core has no non-internal network.
