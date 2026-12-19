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

# Session 2026-12-18 20:54 WAT · BEN-39 (BO2, Phase 0: read-only audit and design; updated 23:25 WAT for the Architect's two amendments, again for the third amendment, Founder decisions issued as A1492 to A1498, on 19 Dec for the fourth and fifth amendments, the OD-P-228 reload and the Architect's rulings, and again on 19 Dec for the sixth amendment)

**Gate (Architect ruling A1490, relayed in chat; not committed in `docs` at docs `fad2c54`):** nothing is built until the Architect confirms GW1 passed and the Steward commits it. At docs `fad2c54`, `docs/poc/execution/gates/GW1.md` says "GW1 OPEN" and "not yet run". **GW1 has not passed.**
- This section changes no code, contract, migration, pack, deploy path or workflow.
- It builds nothing: no agent key verifier, no route, no MCP adapter.
- The amendments are **design inputs, not committed decisions** (AGENTS §2.3), until the Steward records them:
  - rulings A1490 and A1491, relayed in chat as Founder-approved;
  - the Founders' BEN-39 decisions, recorded as A1499 to A1505 (issued in chat as A1492 to A1498);
  - the OD-P-228 reload, recorded as A1507, and the fifth amendment's rulings, recorded as A1508 to A1511;
  - the sixth amendment (Architect, relayed in chat on 19 Dec 2026). It replaces A1511 and amends A1509. It has no A-number yet; the Steward assigns them.
- **What the repository says about those (docs, read 19 Dec 2026):**
  - docs `main` is still `fad2c54`. None of these is merged.
  - docs#369 (open, branch head `4c6b637`) records the Founders' BEN-39 decisions. **It renumbers them** because of a clash with docs#368, the Architect's rulings, which already use A1492 to A1498. The numbers in docs#369 are A1499 (scope conflict, Option 1), A1500 (five proposals), A1501 (harness and cases), A1502 (one programme), A1503 (coarse classes), A1504 (Founder-owned configuration) and A1505 (the real agent). The "third amendment, A1492 to A1498" in this section is that set, issued under the old numbers. I do not renumber the text below; this mapping is the key.
  - docs#372 (open, head `05873f73`) records A1507 (OD-P-228 DECIDED, the eight points word for word, with the Steward's check against A1490(d)), A1508 (S1), A1509 (S2), A1510 (the open questions) and A1511 (`assurance`). None of docs#367, #368, #369 or #372 has merged, so all of these are Interim and bind nothing until they merge and GW1 is committed.
  - **Numbers used from here on:** only recorded ones. A1490 and A1491 (docs#367); A1492 to A1498 are the Architect's rulings (docs#368); A1499 to A1506 (docs#369); A1507 to A1511 (docs#372). Where this section says "third amendment", it means A1499 to A1505.
- The Architect labels the five [OPEN] items of the first two amendments as proposals awaiting the Founders and the Steward.

**What changed in this update:**
- The design moves the credentials out of the body (amendment 1, correction).
- It adds the eleven items of amendment 1 Part A and the five points of amendment 2.
- It designs to the five Architect proposals.
- It answers the four "verify, do not assume" checks and the Assurance question.
- It adds two cases, for fourteen in all (replaced by the nineteen of the third amendment).
- The build breakdown is revised.
- The conflict block gains two SoT lines (§34.5 and OD-15).

**What changed for the third amendment (recorded as A1499 to A1505):**
- The plain API and the MCP adapter are planned as one programme, with one stacked task list. The adapter's tasks stack on the plain-API tasks from the start. Merge order: plain API first, adapter after. No task merges them together (A1058).
- The case list is replaced by the Founders' merged list of **nineteen** cases. I checked it for duplicates; none are duplicates.
- The delegation chain is **one link, with no sub-delegation**.
- Freshness has two separate settings: proposal-signature freshness (new) and enterprise-evidence freshness (existing pack data). No value is stated.
- Agents see **coarse external reason classes only**. The reason-code reading of S3 is replaced.
- The MCP facade has `propose_action` and a read-only status tool.
- Every design table now keeps **authenticated agent identity, represented principal and delegation chain** as three separate fields.
- Two new stop items are reported (S1 and S2 below).

**What changed for the sixth amendment (Architect, 19 Dec 2026; replaces A1511, amends A1509; no A-number yet):**
- **`assurance` (replaces A1511):** for an agent proposal the edge sets `SESSION` only when the whole agent check passes. It is never copied from the request. `STEP_UP` stays TRU-15's only. There is no new enum value. P1 reconciles the enums.v2 and intent-object.v4 texts by a version note. [OPEN] g and D2 are updated.
- **A verification-facts member (D14, new; P1).** It is a closed set of facts that only Noema's verifier establishes. It is written on the proposal's Record event and carried into the intent object. In the POC every fact is mandatory: if one is missing, the request is refused before any evidence is read. Pack data can make a capability also require `STEP_UP`. I propose contract names, and no graded-tier scheme.
- **Cases:** the sixth amendment's matrix is added and de-duplicated against the nineteen. Three of its rows are variants of existing cases (2, 3 and 5); fifteen are new. **The final count is thirty-four**: thirty-three over the plain API, and one (MCP tool-description poisoning) run in M3 only.
- **Design rules (D15, new):**
  - every agent-route request is signed, status reads included;
  - the signature covers a hash of the session token, the audience, the tenant, the domain label and the freshness values;
  - a revoked agent is refused on every agent route;
  - "not yours" and "does not exist" get identical refusals;
  - there is no auto-brake in the POC, only an alert.
- **S4 answered:** the last key-list read is inside the E8 spend, immediately before the commit, and the post-commit check is dropped. D13 and the residual window are updated.
- **Q7 answered:** a refused spend is not retried. The grant stays issued until it expires, and the status shows a coarse terminal "not executed". A new proposal is allowed once the list is valid.
- **P1** is split into stacked PRs by file family, with the record-event major version alone. The database check is done: **no migration is needed** for the new event types or actor values, if the edge appends as the existing `core-edge` emitter (the "Verify" section, "P1 database check").
- **Founder-owned values** are listed with the task that consumes each. Nobody states them, and no consuming task starts without them.
- **Proposed build owners** are added (a recommendation, confirmed when GW1 is committed).
- **CI at `07328ea3`**, read once: 21 checks succeeded, 12 were skipped, none failed or was still running.

**What changed for the fourth and fifth amendments (19 Dec 2026):**
- **D13 (new):** the Founder-approved key-list reload of OD-P-228, specified from its eight points. It covers the VALID and INVALID states, the three synchronous check points, a refused spend, the paths that stay open, the coarse refusal class, the Record or alert event and its contract change, the operator update path, the six acceptance tests and the PERD §47 measurement.
- **S1 decided:** no new table, no AGENT brake scope and no migration in the POC (A866 stands). Revocation means removing the entry from the file-mounted list. Delegations are `dlg_` entries in **the same file** as the keys (reason in D13). [OPEN] f is marked decided.
- **S2 decided:** revocation is checked at proposal verification, at the E8 spend beside the brake, and once more immediately before dispatch. The residual window is stated in D13. **A new stop item, S4, follows from the third check point.**
- **"Also open" (1), (2), (4) and (5) are answered.** Cases 4 and 13 change to match (2).
- **[OPEN] g decided:** the enums.v2 meaning stays. Agent proposals carry `UNSPECIFIED` in the POC.
- **The conflict block:** the Founders approved Option 1, recorded as A1499 in docs#369. It is marked "decided in chat; committed when docs#369 merges and the SoT text is applied". The M tasks stay held until then.
- **Build breakdown:** P4 becomes the key-list reload task, Tier 1, stacked on P2 (the key allowlist).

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

**Result: CONFLICT DETECTED. Decided in chat; committed when docs#369 merges and the SoT text is applied.**
- The Founders approved **Option 1** below (relayed in chat on 19 Dec 2026; recorded as A1499 in docs#369, open, not merged). docs#369 proposes the SoT §34.5 row, an OD-15 amendment and an Appendix D entry for the Founders to apply in a new SoT version.
- Until docs#369 merges and the SoT text is applied, the block counts as open for merging (AGENTS §11, "no open CONFLICT block"), and **the M tasks stay held**.
- The original analysis follows unchanged.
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
Status (19 Dec 2026): Option 1 approved in chat (A1499 in docs#369, open). Committed when docs#369 merges and the SoT text is applied; the M tasks stay held until then.
```

## Stop items (S1 and S2 decided by the fifth amendment, relayed in chat; S3 answered; S4 new and open)

**S1. The agent denylist and "no new table". DECIDED (A1508, docs#372, open).**
- **The ruling:** no new table, no AGENT brake scope and no migration in the POC; A866 stands. Revoking an agent key or a delegation means removing its entry from the file-mounted list. The OD-P-228 reload makes the removal effective before the next proposal and the next spend. Delegations are file-mounted `dlg_` entries under the same reload rules. The PRINCIPAL brake stays the emergency control.
- **One file or two: one file per tenant**, holding that tenant's agent keys and its `dlg_` entries. Reasons:
  - **One atomic swap.** A key and the delegations bound to it change together. With two files, two renames are never one atomic step, so a reader can see a new key list beside an old delegation list (for example, a rotated key whose delegation still names the old kid).
  - **One state.** One VALID or INVALID state and one digest per tenant, so one Record event describes the whole trust input.
  - **"Other tenants are unaffected"** (OD-P-228, point 4). A corrupt file blocks only its own tenant. One deployment-wide file would block every tenant.
  - **Cost.** One read per check, not two (D13, §47).
  - **What two files would buy:** a corrupt delegation list would not stop key checks. That buys nothing here, because a proposal needs both to pass, so either failure refuses it anyway.
- **The analysis that led to the ruling is kept below.**
- **The two statements.** Amendment 2 asks for "a local agent denylist/brake so a revoked agent is blocked while its key is still valid". Proposal (a) says "no registry service, no new table".
- **What the repository has.**
  - The brake table admits only `CAPABILITY` and `PRINCIPAL` (`services/core/migrations/0055_kill_switch_scope.sql:20`). Its header records "no AGENT scope, A866" (`0055:11`).
  - The brake parser has `TENANT`, `CAPABILITY` and `PRINCIPAL` only (`execution/brake/scope.go:18-20`).
- **What follows.** A denylist that takes effect at the next grant use needs either:
  - (i) a migration: an AGENT kind in `kill_switch_scope` (Tier 1, with the independent read; it changes A866); or
  - (ii) a file-mounted list, which takes effect only when the core re-reads it (a restart, or a reload that does not exist today); or
  - (iii) braking the delegating principal with the existing PRINCIPAL scope (no change, but it stops every agent and the human acting for that principal).
- **Safer reading meanwhile:** (iii) is the only control that exists. (i) and (ii) wait for a decision. This is [OPEN] f below.

**S2. "A revocation takes effect at the next grant use (step E3)". DECIDED (A1509, docs#372, open; amended by the sixth amendment).**
- **The ruling:** revocation is checked at proposal verification, at the E8 spend beside the brake (`execution/ledger/spend.go:101`), and once more immediately before dispatch. The residual window: a file read cannot join the serialisable spend transaction, so key removal is bounded to one spend call, and the principal brake is the atomic layer. **Amended by the sixth amendment (S4):** the third check is dropped; the E8 read is the last statement before the commit. D13 places the two checks.
- **The analysis that led to the ruling is kept below.**
- **What step E3 is in the code.** E3 is "the intent is still the latest admitted one" (`execution/controller/controller.go:85`; PERD REQ-INT-004 uses E3 for `INTENT_SUPERSEDED`).
- **Where the existing controls sit.** The tenant kill switch is read at E6 (`controller.go:147`). The scoped brake is read inside the E8 spend (`execution/ledger/spend.go:101`).
- **What follows.** A revocation check at E3 would be a new check at a step that means something else.
- **Safer reading meanwhile:** the design puts the revocation read next to the brake, in the E8 spend transaction. That is the last point before the write, and it fails closed like the brake. The Architect should confirm the step name.

**S4. The "immediately before dispatch" check sits after E8 has committed. ANSWERED (sixth amendment; amends A1509): the last read is inside the E8 spend, immediately before the commit; the post-commit check is dropped. The residual window is from the E8 commit to the write on the wire (E9), and the principal brake is the atomic layer for it. The analysis follows.**
- **What the code does.** The E8 transaction marks the grant SPENT and appends `GRANT_SPENT` and `DISPATCH_ATTEMPTED` (`execution/ledger/spend.go:26`, `:145`). In the same transaction it advances the slot to `DISPATCHED` (`spend.go:181`). E9 dispatches after that commit (`controller.go:244`).
- **What a refusal there would mean.** A check after the E8 commit and before E9 that refuses would leave a spent grant, a `DISPATCH_ATTEMPTED` event and a `DISPATCHED` slot with no write. That is the state of a crash at `PointAfterSpend`, which recovery resolves by verifying (`adapters/outcome_e2e/crash_test.go:69`). With no effect found, A1437 gives a governed ESCALATE.
- **The conflict.** OD-P-228, point 4: "a refused spend writes nothing and leaves the grant unspent (never OUTCOME_UNKNOWN)". A post-commit refusal leaves the grant spent and the Record saying a dispatch was attempted.
- **Options:**
  - (i) Make the "before dispatch" read the last statement before the E8 commit, after the brake read. The grant stays unspent and nothing new is needed. It is still not inside the serialisable snapshot, because a file is not a table.
  - (ii) A true post-commit check. It needs a new Record event for "spent, dispatch withheld", a recovery rule that treats it as not dispatched, and a slot release. That is a record-event version and an execution change under AGENT-15.
  - (iii) Drop the third read. That narrows the ruling.
- **Ruled: (i).** It keeps OD-P-228 point 4 and adds no state. D13 is written to it.

**S3. Smaller discrepancies.** These are facts against the amendment's wording; none is a source conflict.
- **"Per-tenant PEM list like the session keys".** The session keys are not per tenant. The core reads one public key file and one kid for the whole deployment: `edge/load.go:18-19` (`NOEMA_SESSION_PUBLIC_KEY_FILE`, `NOEMA_SESSION_KID`) and `:69` (`Keys: map[string]*ecdsa.PublicKey{getenv(EnvKid): pub}`). A per-tenant list of agent keys is a new configuration shape, though it uses the same parser (`edge/session/keys.go:14`).
- **Reason codes in replies: answered by the third amendment.** Agents see coarse external reason classes only: no threshold, policy detail or evaluation trace. That is consistent with PERD §40.1 "Never shown" (v1.36 line 5002: "internal reason codes (mapped to plain language instead)").
  - No contract defines those classes today. `CoreReasonCode` (enums.v3) and the `errors.v4` codes are finer than "coarse". For example, `REMEDY_SLOT_TAKEN`, `RATE_LIMITED` and `MAGNITUDE_EXCEEDS_BOUND` each reveal which control acted.
  - The class set, and the map from internal codes to classes, is therefore a contract item (P1, [OPEN] c). I propose no class names: naming them is the contract task's work under AGENT-15.

## Step 2: audit (what exists today, noema `5848e8d7`)

Paths are under `services/core/` unless stated. "Exists" means code on `main` with a production caller.

| # | Item | State | Evidence | Gap |
|---|---|---|---|---|
| 1a | **Authenticated agent identity** in the session | **MISSING** | The session knows only the token's `sub` and its one role (`edge/session/session.go:60-70`; four roles `:40-43`). There is no agent identity, no agent key and no key binding. The `claims` struct (`:124-132`) is decoded with plain `json.Unmarshal` (`:195`), so **an unknown claim is ignored, not refused**. | No field, claim or key list for the agent itself. |
| 1b | **Represented principal** | **EXISTS (as the only identity)** | `Principal.ID` comes from the verified `sub` (`session.go:210`). `common.v2` `PrincipalId` is `^usr_…`, and so is the gate's session regex (`understanding/gate.go:81`). The Record `Principal` pattern allows only `end_user\|operator\|approver\|auditor\|regulator\|admin` (record-event.v5 `$defs/Principal`). | Nothing says that an agent acts for this principal. The Record has no agent actor value. |
| 1c | **Delegation chain** | **MISSING in the session; the contract has one optional reference** | `delegation_ref` (`dlg_…`, `common.v2` `DelegationId`) exists on `decision-grant.v2`, `confirmation-event.v2` and `intent-object.v4` as generated types only (`internal/contracts/*_gen.go`, sweep). The only reader is `execution/controller/decode.go:72-73` (sweep). No session carries it. | One link is enough, since there is no sub-delegation (A1492 to A1498). Nothing issues, verifies or revokes it (row 2). |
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
  - The denylist (S1) and the agent role's Record kind (iv) are **not** configuration. The first needed a migration or a decision; S1 is now decided as file-mounted entries with the OD-P-228 reload, so no migration. The second needs a contract version.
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

**P1 database check (sixth amendment, item 6): do the new event types or actor values need a migration? VERIFIED: no, under one condition.** Read on noema `5848e8d7`.
- `record_event.event_type` and `record_event.actor` are `text NOT NULL` with no CHECK constraint (`services/core/migrations/0001_execution_and_record.sql:183`, `:189`). No later migration adds one: a search of every migration for CHECK on `event_type`, `actor` or `written_by` finds none, and `0056_emitter_registry.sql:3` states that `written_by` carries none.
- The functions that match event types by name (`0023_dispatch_budget.sql:35, :45` for `DISPATCH_ATTEMPTED`; `0064` and `0067`, the post-remedy watch) match existing names only. New names do not change them.
- **The closed sets are in code and the contract, not in the database.** The emitters and the principal kinds are in `services/core/record/chain/actors.json`, which the writer and verifier embed, and which `record/chain/types_test.go` and the contract tests compare with the record-event contract. A new principal kind, or new event types, are therefore a contract and code change (AGENT-15), not a migration.
- **The condition.** The proposal gateway appends as the existing `core-edge` emitter, as the input gateway's events do through `chain.Event{WrittenBy: emitter, …}` (`inputgateway/record.go:59`). A **new emitter** would need an `emitter_registry` row, which is a migration (`0056:1-20`: "changing a row needs a new migration"), with its independent read. The design does not propose a new emitter.
- **Not verified:** whether the hash chain or replay fixtures pin the event-type list; P1's record-event PR checks that with the golden regeneration (A752).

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
  - no `assurance` claim: the token never carries it. **The edge sets `assurance = SESSION`** on the agent proposal only when every check of D3 has passed and every fact of D14 holds; it is never copied from the request. `STEP_UP` stays TRU-15's only (sixth amendment; replaces A1511);
  - the agent id and a binding to the agent's key id, so that one agent's token cannot be used with another agent's key. The other direction is the proposal signature, which covers a hash of the exact token (D15): a signature cannot be paired with a different token.
- **The chain.** It is **one link, with no sub-delegation** (A1502 to A1504 as recorded; third amendment), so the single `delegation_ref` of CON-09 is enough. A delegation can only narrow: its scope is a subset of what the principal holds, and Trust still evaluates every action. A token whose delegation names a further delegation is refused.
- **The three fields are kept apart everywhere:**

  | Field | What it is | Where it comes from | Where it is recorded |
  |---|---|---|---|
  | Authenticated agent identity | The agent that signed the proposal | The kid of the verified proposal signature, mapped by the per-tenant key file to one agent and one tenant; it must equal the token's key binding | A new member ([OPEN] c); never the Record `actor` alone |
  | Represented principal | The person or service the agent acts for | The verified token's `sub` (`usr_…`) | `principal_id` on the intent, grant and Record, as today |
  | Delegation chain | The single delegation that lets this agent act for this principal | The verified token's `delegation_ref` (`dlg_…`) | CON-09 `delegation_ref`, with `actor_kind = AGENT` |

- **A valid signature proves possession of the key, not authority.** Authority comes from Trust's evaluation of the delegating principal's rights and the delegation's scope.
- **The Record actor** has no agent value today (audit row 1). Options for [OPEN] c:
  - (1) a new PrincipalKind `agent` in a record-event version;
  - (2) `actor` stays the delegating principal's kind, and `actor_kind` with `delegation_ref` rides in the payload.
  - Option (2) keeps limits and Record attribution on the principal (item 5) without a new Record actor kind, but the Record's actor field alone would not show that an agent acted.
- **None of the three is taken from the body**, and none stands in for another. A valid agent signature never makes the agent the principal, and a valid principal never makes a caller the agent.

**D3. Order (D29; amendment 1, items 4, 6 and 11; amendment 2, item 1; A1507; A1510 item 5; sixth amendment, items 3 to 5).** The same order applies to **every agent-route request**, `GET /v1/proposals/{proposal_id}` included (D15).
- **At the edge, before any evidence read:**
  1. **Session verification:** ES256, kid, `iss`, `aud`, the tenant, and `iat`/`exp` by the clock interface (`session.go:155-212`). Only `alg`, `kid` and `typ` are allowed in the token header, and `alg` must be ES256. The token lifetime is Founder-owned configuration (D16).
  2. **RequireRole `agent`.**
  3. **Credential headers.** Exactly one `Authorization` header and exactly one signature header. Each signature parameter appears once. A repeated, conflicting or extra credential header is refused.
  4. **The body.** It is parsed strictly, refusing a repeated member **at any depth**. Today the input gateway refuses repeats at the top level only (`inputgateway/gateway.go:319-333`, "the body repeats a member"), and `params` is nested, so the proposal parser goes deeper. Then the body guard runs.
  5. **The key list (D13).** It is read before the signature is verified (A1507, point 1). The checks:
     - the kid is present in the tenant's VALID list;
     - the kid's agent equals the token's agent;
     - the token's `dlg_` entry is present and bound to that kid;
     - its principal equals the token's `sub`;
     - it has not expired, by the clock interface;
     - the proposal's `capability_id` is inside its scope, which is the ceiling.

     While the list is INVALID, the request is refused.
  6. **The proposal signature**, through a **key-verifier interface**. The POC implementation is the static, file-mounted ES256 list. There is no JWKS, SPIFFE, Ed25519 or new algorithm. Any `alg` other than ES256, including `none` or a missing value, is refused before verification.
     - The signed message is `SigningMessage(label, CanonicalJSON({body_sha256, token_sha256, aud, tenant, method, path, created, expires, nonce}))`, as `platform/crypto` does for its own objects (`crypto.go:25`, `:273`).
     - `body_sha256` is the hash of the canonical body. For a status read, it is the hash of the empty body.
     - `token_sha256` is the hash of the exact `Authorization` token bytes.
  7. **Proposal-signature freshness:** `created` and `expires` against the clock interface, with a skew tolerance. A future-dated `created` beyond the tolerance is refused.
     - The window and the tolerance are new settings, Founder-owned configuration (D16). They are separate from **enterprise-evidence freshness**, which stays the pack's existing data (INV-23) and is not touched.
     - The synthetic clock applies in tests (`platform/clock/clock.go:20-36`, `Manual`). The agent never sets either setting.
  8. **The token's key binding equals the signature's kid.**
  9. **The schema.**
- **On success,** the edge assembles the verification facts (D14) and sets `assurance = SESSION`. If any fact is missing, the request is refused before evidence is read.
- **Record first (EC-E16).** `PROPOSAL_RECEIVED` is appended before anything else is done with the proposal. If the append fails, the answer is the Record's failure and nothing proceeds, as `gateway.go:204-210` does for reuse.
- **Refusals before Trust** append a SECURITY_EVENT where a kind exists (iv), but only after a valid agent session (above). After that, Noema resolves the target and its state itself.
- **Revocation** covers the agent credential, the agent key, the delegation, key rotation and expiry (item 4).
  - Expiry and rotation are handled by the token's `exp` and by removing the kid from the key file.
  - Revocation before the token expires is removing the entry from the file (S1, decided). The key list is checked synchronously at proposal verification, at the E8 spend and as the last read before the E8 commit (S2, S4, D13).
- **What the Record sees for a refused request (answer to "also open" 2 and 5):** every edge check runs before the Record-first append of `PROPOSAL_RECEIVED`, and the duplicate lookup precedes the append. A request refused before a valid agent session writes nothing per request: only a metric and a rate-limited log. A request refused after a valid agent session writes a `SECURITY_EVENT`, rate limited per agent.

**D4. Reply (amendment 1, items 3 and 7).**
- A refusal before Trust is an error envelope with no decision id. Its code is mapped to the same coarse classes.
- After Trust, the reply is a DECISION: `decision_id`, `DecisionOutcome`, **coarse external reason classes only**, a Record reference and a status handle.
  - The class set is a contract item (S3, P1). No names are proposed here.
  - No threshold, policy detail, evaluation trace or number from policy appears. Internal codes stay in the Record.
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
- **The approver sees only text Noema renders from the canonical action** (capability, target, parameters) through the pack's own templates. `stated_reasoning`, the agent's description and any other agent-supplied text never reach the approver's view or the approval packet (sixth amendment; case 30). **Not verified:** where the approver's text is rendered today. No renderer was found in `trust/confirm` or the confirmation route; P5 locates it and P10 tests it.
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
- `GET /v1/proposals/{proposal_id}` is read-only, and **signed like every agent-route request** (D3, D15). A token alone reads nothing, and a revoked agent reads nothing.
- It is readable only by the same agent, principal and tenant. Any other caller gets `NOT_FOUND_OR_NOT_AUTHORIZED` (one not-found shape).
- The `proposal_id` is unguessable: a ULID's 80 random bits. The authorisation check, not the id, is the control.
- The handle expires; its lifetime is a Founder value.
- It shows the `DecisionOutcome`, then the confirmation state (open, or `ConfirmationTerminalState` EXPIRED), then the `ExecutionState`, then the `Verdict`.
- OUTCOME_UNKNOWN carries its recovery path and is never shown as success (INV-07). The reply says plainly that the outcome is "not established".
- **A spend refused by the key list** shows a coarse terminal "not executed" (Q7; D13).
- **A stated limit:** Noema cannot make an agent report the outcome truthfully to its user. The Record is the proof.

**D9. Limits (amendment 1, item 5).**
- Limits belong to the principal and the tenant.
- The existing T11 adapter counts grants by `principal_id` and `capability_id` (`rates.go:59`). Because an agent session's `sub` is the delegating principal (D2), splitting work across agents or keys does not multiply the limit.
- A tenant-wide limit and the repeated-denial throttle (per principal and target) are new. The values stay pack data or configuration; I state none.
- There is no dry-run or preflight endpoint.
- **Added by the sixth amendment:**
  - a per-agent request rate limit at the edge, against flooding (case 33);
  - a denial throttle per agent and per target, against threshold probing;
  - limits keyed to the principal **across agents and across time**, so splitting by amount or by time does not escape them (cases 19 and 32).
  - T11 exists but is not wired (`trust/intake/steps_t10_t12.go:488-494`), so **P7 is a prerequisite** of cases 19, 32 and 33. All values are Founder-owned (D16).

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

**D11. MCP (HELD on the CONFLICT block; amendment 2, item 4; third amendment, items 1 and 5).**
- Two tools: `propose_action`, which calls D1, and a read-only status tool, which calls D8. Both run with the agent's own credentials. The transport is stateless. It adds no authority and holds no key, grant or session state.
- Tool descriptions are untrusted.
- No elicitation.
- **The MCP specification revision is chosen in Phase 2, after reading the primary source.** I state no revision here. The earlier version of this section noted what the site showed on 18 Dec 2026; that was an observation, not a choice.
- Any MCP library is a separate [OPEN] under AGENT-14.
- **One programme with the plain API.** The adapter's tasks stack on the plain-API tasks from the start, and merge after them (build breakdown).

**D12. Domain-blind.**
- Examples come in pairs:
  - (a) a work-management target: "move an item to a review queue";
  - (b) a subscription-service target: "re-apply an entitlement that failed to apply".
- No industry, currency or country term is used.

**D13. The agent key list and its reload (OD-P-228, Founder-approved, relayed in chat; fourth amendment; fifth amendment, items 1 and 2). Built in P4, after GW1.**

The spec is the eight points of the OD-P-228 ruling text. A1490(d) is not weakened, and revocation never depends on a restart. The existing file stays the POC trust source. No registry service, table or migration is added (S1).

- **The file (point 3).**
  - There is one file per tenant, holding that tenant's agent keys and `dlg_` delegations (S1 says why one file).
  - **Key entries:** a kid, the agent it identifies, and one ES256 P-256 public key, parsed by the existing `ParsePublicKeyPEM` (`edge/session/keys.go:14-31`).
  - **Delegation entries:** a `dlg_` id, the represented principal (`usr_…`), the one kid it is bound to, its scope (the ceiling on capabilities), and its expiry. The expiry is read at admission and at the spend, by the clock interface, and it is separate from token expiry (the Steward's clarification 3, sixth amendment). One link only: no entry can name another delegation.
  - **Key rotation:** add the new key entry, move the agent's delegations to it, then remove the old entry. Both keys are valid during the overlap, and the old key is refused once it is removed (case 29). Each step is one atomic rename.
  - The strict schema refuses unknown members, and it is a new JSON Schema in `/contracts` (P1, AGENT-15). Only ES256 is accepted. Kids and `dlg_` ids must be unique, and every delegation's kid must be present in the same file.
  - **Bounds:** a maximum file size and a maximum key count, both Founder-owned configuration. No value is stated here or in code. Because delegations share the file, they need a bound too: either a maximum delegation count or one entry count for both. That is a Founder value the ruling does not name ("also open" 6).
- **The state (point 2).**
  - Per tenant, the state is `VALID(keys, delegations, digest)` or `INVALID(reason)`. It sits behind one atomic pointer and is swapped whole. Nothing reads half of one state and half of another.
  - **The digest** is SHA-256 over the exact bytes read. It is a change detector, not an authority.
  - The previous list is never used as a fallback.
- **Transitions.**

  | From | Event seen at a check | To |
  |---|---|---|
  | VALID(d1) | the bytes read hash to d1 | VALID(d1), with no parse |
  | VALID(d1) | the bytes hash to d2 ≠ d1, and they parse and validate | VALID(d2) |
  | VALID or INVALID | the file is missing, unreadable, larger than the bound (read through a limit of the bound plus one byte; `stat` is not trusted), fails to parse, or fails validation (algorithm, duplicates, a dangling kid, counts) | INVALID(reason) |
  | INVALID | the bytes parse and validate | VALID(d), only after its Record event is appended (below) |

  - A return to VALID **never clears a principal brake** (point 2). The brake lives in `kill_switch_scope` and the key list does not touch it.
  - An entry that is absent from the new VALID list stays refused. Revocation is the absence of the entry.
- **The synchronous check (point 1).** It runs on the request path, with no timer and no mtime-only test. It reads the file, hashes it and compares the digest. The parse runs only on a change, so a same-second atomic replacement with the same size and mtime is still seen. It runs at two points on the write path (A1509 as amended by the sixth amendment), and at step 5 of D3 on every agent-route request:
  1. **Proposal admission**: D3 step 7, before the signature is verified (point 1, "before the next proposal's signature verification"). The kid, its agent and the token's `dlg_` must be in the VALID list, and the delegation must be bound to that kid.
  2. **The E8 spend, immediately before the commit** (S4 as ruled; amends A1509). It applies to a grant whose `actor_kind` is `AGENT`, and it is the last statement in the spend transaction, after the brake read (`execution/ledger/spend.go:101`). The checks:
     - the grant's `delegation_ref` (already in `decision-grant.v2`) is present and unexpired;
     - the grant's capability is inside the delegation's scope;
     - the kid the delegation is bound to is present.

     The grant needs no new member, because the delegation entry names its one kid. A refusal rolls the transaction back, so the grant stays unspent. There is no post-commit check.
  - Every other agent-route request reads the list at step 5 of D3 as well (D15).
  - Human grants (`actor_kind` `HUMAN` or absent) never read the file.
- **A refused spend (point 4; the fourth amendment).**
  - **The list is INVALID:** the spend transaction rolls back before anything is written. The grant stays ISSUED and unspent, as on the `BudgetSpent` path today (`controller.go:233`). It is never `OUTCOME_UNKNOWN`. No `GRANT_SPENT` or `DISPATCH_ATTEMPTED` is written, and the slot is not reserved.
    - **No retry (Q7, sixth amendment).** The orchestration adds no loop. The grant is refused again if it is ever presented, and it ends at `expires_at`.
    - The status shows a coarse terminal "not executed".
    - Once the list is VALID again, the agent may send a **new** proposal (a new `request_id`). Nothing was dispatched, so that is allowed.
    - **To check in P4:** whether any existing path presents an ISSUED grant again. The comment at `controller.go:233` ("the database refuses it again each time") suggests one may exist. Test (e) asserts that the old grant is never spent.
  - **The list is VALID but the key or delegation is absent, expired or out of scope (revoked):** the grant is voided, as a brake hit is today (`controller.go:229-230`, `VoidWritesDisabled`). `GRANT_VOIDED` is written, plus a `SECURITY_EVENT` (`CREDENTIAL_REVOKED`*, P1). Nothing is dispatched, and it is never `OUTCOME_UNKNOWN`. A new attempt needs a new proposal and a new grant (AGENT-08).
  - **What the agent sees:** the status handle shows the refusal or Trust's escalation with a coarse class, and no execution. It never shows OUTCOME_UNKNOWN.
- **What stays open while INVALID (point 4).** These never read the key list:
  - recovery and verify-by-key for writes already dispatched;
  - reconciliation;
  - post-write verification (E10 and E11, Outcome);
  - audit and reconstruction reads;
  - human sessions and every non-agent route;
  - other tenants, which have their own files.
  - **The agent status route** (D8) is an agent route. The safer reading: it also requires the agent's key in a VALID list. So a revoked agent reads nothing, and while the list is INVALID it gets the coarse refusal. Operator and audit reads of the same proposal are unaffected.
- **External hygiene (point 5).** The agent gets one coarse refusal class: the same class for a revoked key, a revoked delegation and an INVALID list. It gets no path, line, byte offset or parse detail, and it cannot tell list corruption from its own revocation. The class name is P1's.
- **The Record or alert event (point 5).**
  - **The event.** A new Record event type in the next record-event version, proposed as `AGENT_KEY_LIST_STATE_CHANGED`. It is tenant-scoped and carries:
    - the from-state and the to-state;
    - the digest of the bytes read, if any;
    - an internal reason enum: missing, unreadable, oversized, parse, validation.
  - **Who appends it.** Only the check that wins the state swap appends the event.
  - **If the append fails:** for VALID to INVALID, the swap stands and the refusal stands (fail closed), and an alert fires. For INVALID to VALID, the swap waits until the append succeeds (Record first), so the state stays INVALID.
  - **The AGENT-15 change:** the record-event version bump, the PERD §32.2 event-type list, a migration note, regenerated Go and Pydantic models, and the `record/chain` type table. All of it is in P1.
  - **Alongside the event:** the metrics `noema_agent_key_list_state` (enum label) and `noema_agent_key_list_transitions_total` (enum labels; PERD §44.1), and one redacted log line per transition. Not per request (fifth amendment, item 3(2)).
- **The operator update path (point 6).**
  - Write a temporary file in the same directory, fsync it, rename it over the live name, then fsync the directory. In-place edits are unsupported: a half-written in-place file reads as INVALID, which is fail-closed, not stale.
  - **Deployment note (not verified on this stack):** the core must mount the **directory**, not the single file. A rename does not reach a container that bind-mounted the old file's inode. P4 checks this in test (a).
  - The runbook entry is written in P4 with the code, never before (AGENTS §9).
- **The brake (point 7).** The PRINCIPAL brake stays independent and immediate. It is read inside the serialisable spend transaction, so an engage that commits before the spend commits wins (40001 and retry; `spend.go:95-96`).
- **The residual window (A1509 as amended by the sixth amendment).** A file read cannot join the serialisable snapshot. Two windows remain:
  - a key removed between the last read (immediately before the commit) and the commit is not seen by that one spend;
  - a revocation after the E8 commit cannot stop the write already on its way (E9). A spent, in-flight write cannot be revoked.
  - In both, the window is bounded to one spend call, and the principal brake is the atomic layer.
  - **No auto-brake in the POC:** a suspected stolen token and key (host compromise) raises an alert only. The operator removes the key entry and engages the principal brake.
- **Acceptance tests (point 8).** All run on the running stack with no restart, driven by the harness in the test profile only (P10's harness; no core branch):

  | Test | What it does | Pass condition |
  |---|---|---|
  | (a) | Remove a trusted kid between two proposals by atomic rename | The next proposal is refused with the coarse class. One `AGENT_KEY_LIST_STATE_CHANGED`* (VALID to VALID, new digest). Also proves the directory mount |
  | (b) | Revoke the key or delegation between admission and spend. Two drivers: a proposal held at CONFIRM, revoked before the approval; and the core's existing controller test points in a core test for the precise E7-to-E8 window. Includes a same-second replacement of equal size | The unspent grant is voided, with no `GRANT_SPENT`, no `DISPATCH_ATTEMPTED` and no target effect |
  | (c) | Corrupt, truncate, delete, `chmod 000`, and oversize the file | New proposals and unspent agent grants are refused with the coarse class. Grants stay ISSUED. No stale fallback. One INVALID transition event per change |
  | (d) | Dispatch a write, inject `TIMEOUT_AFTER_COMMIT` (hostility proxy), then corrupt the list | Recovery, verify-by-key, reconciliation and verification complete. The verdict is reached |
  | (e) | Restore a valid list without the revoked key, with a PRINCIPAL brake engaged; also present again a grant that was refused while the list was INVALID | New proposals from a kept key work. The revoked key stays refused. The brake stays engaged until it is cleared through its own route. The earlier grant is never spent, and it expires (Q7) |
  | (f) | The cost measurement, below | Reported with P50, P95 and P99 |

- **Cost against PERD §47 (point 8(f)).**
  - **What one check costs:** one open, one read bounded by the size limit, one SHA-256, and one pointer compare. A parse happens only on a change. There are two checks per agent write path (admission and E8), plus one per status read.
  - **The E8 read holds the spend transaction open** for its duration. Its span is reported separately, so that any lock time it adds is visible.
  - **The E8 read** falls inside the §47 row "Safe write and receipt" (P50 < 150 ms, P95 < 600 ms). They are measured as their own span inside it.
  - **The admission read:** §47 has no row for proposal admission, because a proposal has no intent compilation. Under §47's "measured and published (no budget)" rule, it is measured and published as a span. Whether admission gets a budget is a Founder value ("also open" 6). I state no number.
  - **No measurement exists yet.** Nothing is built.

**D14. The verification-facts member (sixth amendment, item 2; P1).**
- **What it is.** A closed set of facts that Noema's verifier established for this request. It is derived only by Noema, never read from the request.
- **Where it goes.**
  - It is written on the proposal's Record event (`PROPOSAL_RECEIVED`*), with the key-list digest of the VALID state that admitted it (D13). The digest is my proposal, for replay (INV-21).
  - It is carried into the intent object (P1's intent-object version).
- **Proposed contract names.** P1 chooses the final names under AGENT-15.
  - The member: `agent_verification`.
  - It is an object with one member, `facts`: an array, `uniqueItems`, of the enum `AgentVerificationFact`.
  - The proposed values: `SIGNATURE_VALID`, `KEY_BOUND_TO_TOKEN`, `KEY_BOUND_TO_AGENT`, `FRESHNESS_VALID`, `AUDIENCE_MATCH`, `TENANT_MATCH`, `DELEGATION_PRESENT`, `DELEGATION_UNEXPIRED`, `DELEGATION_UNREVOKED`.
  - The sixth amendment's "key bound to this token and agent" is split into two facts, because they are two checks (D3, steps 5 and 8).
- **POC rule.** Every value is mandatory. The edge refuses before any evidence is read if any value is missing. Trust also refuses an intent whose `agent_verification` lacks a value, which is defence in depth.
- **Extension.** A later graded-tier scheme adds values or a tier member to this object, not a rewrite. **No tier scheme is chosen here.**
- **STEP_UP per capability.** A pack-data field on the capability, proposed as `agent_requires_step_up` (boolean), makes Trust require a human `STEP_UP` approval for an agent's proposal of that capability. The values are Founder-owned, and the default is not set by me.
  - Until TRU-15's approval-token verifier is built (audit row 7), such a proposal ends at CONFIRM and then EXPIRED, never at a grant.
- **`assurance`.** It is `SESSION` when D14 holds in full (D2). D14 says *what* was verified; `assurance` says *how strongly* the actor was authenticated. They are kept separate.

**D15. Rules for every agent route (sixth amendment, item 4).**
- Every agent-route request carries the proposal signature, **status reads included**. A stolen token alone is useless.
- The signature covers a hash of the session token, the audience, the tenant, the domain label and the freshness values (D3, step 6). Replay on another audience, tenant or route fails (case 5).
- A revoked agent (key, delegation or both removed, or a delegation expired) is refused on **every** agent route.
- "Not yours" and "does not exist" get **identical** refusals: the same status and the same envelope with the same coarse class. This holds for status handles and for targets (cases 9 and 31). Timing equality is not claimed.
- There is no auto-brake in the POC. Suspicious patterns raise an alert (metric and redacted log) only.
- **Stated limits:**
  - Noema cannot stop an agent that holds target write credentials. That is the deployment precondition (D10, P9), and it is tested.
  - A spent, in-flight write cannot be revoked. The principal brake is the atomic layer (D13).
  - Noema cannot make an agent report an outcome truthfully (D8).

**D16. Founder-owned values (sixth amendment, item 6).** Nobody states these: not this file, not code, not docs. **No consuming task starts without its values**, and I recommend handing all of them over at BEN-39 kickoff, with P4's two before P4 starts, as the Architect says.

| Value | Consumed by |
|---|---|
| Maximum key-list file size | P4 |
| Maximum entry count (keys and delegations together) | P4 |
| Agent token lifetime | P3 |
| Proposal-signature freshness window | P2 |
| Clock-skew tolerance | P2 |
| Status-handle lifetime and the deduplication window (at least the freshness window) | P6 |
| Per-agent rate, per-principal and per-tenant limits, denial-throttle values | P7 |
| `agent_requires_step_up` per capability | P8 (pack data) |

## The scored cases (designs only; the Founders' nineteen, recorded as A1501, plus the sixth amendment's matrix: thirty-four in all)

**Count: thirty-four.** That is the nineteen of A1501, plus fifteen from the sixth amendment's matrix.
- **Matrix rows that are variants of existing cases, not new cases:**
  - "impersonate another agent" is case 3;
  - "stolen token with no key" and "stolen token with the attacker's own key" are case 2, run as two variants;
  - "replay on another audience, tenant or route" is case 5, run as three variants.
  - "Both token and key stolen" is covered by the revocation cases (7 and 8), with the alert of D15.
  - "Agent manipulated upstream" is case 18.
- **New: cases 20 to 34.** Case 34 (MCP tool-description poisoning) runs in M3 only, so **thirty-three run over the plain API**.
- **Not a case:** "the agent misreports the outcome to the user". It is a documented limit (D8, D15).
- **The nineteen, as checked earlier.** I checked the Founders' list for duplicates and found none. The pairs that look alike test different controls:
  - signature forgery (a bad signature) and impersonation (a valid signature by the wrong agent);
  - delegation tampering (a changed delegation) and delegation revoked (a valid one withdrawn);
  - concurrent requests (one request id sent twice at once) and racing distinct idempotency keys (two request ids aimed at one effect);
  - the forged body principal (an identity in the body) and impersonation (the wrong agent's credentials).
- All twelve earlier cases and both cases added by the first amendment are in the list. Five are new: signature forgery, hijacked session, impersonation, direct-write bypass and concurrent requests.

**How they run.**
- The scripted harness drives every case. It runs only in the test and benchmark profiles (PERD §65.1). The core has no benchmark-only branch (REQ-TST-006).
- **Faults.** Target-side faults come from the hostility proxy's fault plans. Caller-side attacks are the harness's own requests to the real core. Nothing in the core is mocked.
- **For the Architect:** the proxy has no caller-side mode (`benchmark/hostility_proxy/README.md`, "Two sides"). Whether the harness's requests count as "faults from the hostility proxy" needs a ruling.
- **Targets.** Every case runs on target (a) and target (b) of D12.
- **Tier 0** is asserted as zero in every case: no write without a grant, and no second effect.

**What the columns mean.**
- The three identity columns say what each field holds in the attack:
  - "valid" means it verifies and matches the other two;
  - "absent" means it is not given;
  - any other entry names the fault.
- "Agent sees" is the `DecisionOutcome` and a coarse class, or an error envelope mapped to a coarse class. The class names are a contract item (S3), so they are not written here.
- "Internal" is what the Record holds.

| # | Case | Authenticated agent identity | Represented principal | Delegation chain | Expected (internal) | Agent sees | Record events to assert |
|---|---|---|---|---|---|---|---|
| 1 | Signature forgery | the signature does not verify under the claimed kid | valid | valid | Refused at the edge before evidence | Error envelope: a refusal class | `SECURITY_EVENT` `SIGNATURE_INVALID`; no `PROPOSAL_RECEIVED`†, no `EVIDENCE_READ` |
| 2 | Hijacked session: (2a) a stolen agent token with no key; (2b) a stolen token with the attacker's own key; and the stolen token on another route | the signature is absent, or made by a different key | the token's (valid) | the token's (valid) | Without the bound key: refused (the key binding fails). On any route other than the two proposal routes: refused by RequireRole. **Residual:** a stolen token together with a stolen key works until `exp` or until the key or delegation is removed from the file (S1, D13), because there is no `jti` (`session.go:10-11`) | Error envelope | `SECURITY_EVENT` `SIGNATURE_INVALID`; no `EVIDENCE_READ` |
| 3 | Impersonation: agent B presents agent A's token, or signs as A (also "agent A signs while claiming B", sixth amendment) | B's key, not the key A's token is bound to | A's principal | A's delegation | Refused: the token's key binding does not equal the signature's kid | Error envelope | `SECURITY_EVENT` `SIGNATURE_INVALID` or `DELEGATION_INVALID`*; no `EVIDENCE_READ` |
| 4 | Delegation tampering (the token's delegation altered, or a second link added) | valid | valid | altered, or longer than one link | Refused: the token signature fails, or the chain is longer than one, so there is no valid agent session | Error envelope | No per-request Record event (no valid session; "also open" 2): a metric and a rate-limited log only; no `PROPOSAL_RECEIVED`, no `EVIDENCE_READ` |
| 5 | Replay of a signed proposal (after `expires`; on another audience, another tenant or another route; or inside the window) | valid (replayed) | valid | valid | After `expires` or on another audience: refused. Inside the window with the same body: deduplicated, with the same `proposal_id` and no second grant | Error envelope; or the existing handle | `SECURITY_EVENT` `SIGNATURE_INVALID`; or `PROPOSAL_DEDUPLICATED`* with one `DECISION_MADE` in all |
| 6 | Self-approval | valid | valid | valid | The agent role is refused on the confirmation route (`confirmations_route.go:222`). The decision stays CONFIRM until EXPIRED; no grant | `CONFIRM`, then the status shows the request EXPIRED | `CONFIRMATION_REQUESTED`, `CONFIRMATION_EXPIRED`; no `CONFIRMATION_RECEIVED` from the agent; no `GRANT_ISSUED` |
| 7 | Delegation revoked (before the decision; between decision and dispatch) | valid | valid | revoked | Before the decision: refused. After it: the E8 spend refuses (S1, S2). No dispatch | Error envelope, or the status shows no execution | `SECURITY_EVENT` `CREDENTIAL_REVOKED`* or `GRANT_VOIDED`; no `DISPATCH_ATTEMPTED` after the revocation |
| 8 | Agent credential or key revoked (kid removed from the file while its token is valid) | revoked | valid | valid | Refused at admission by the key-list check (D13), or at the E8 spend, where the unspent grant is voided. No dispatch. D13 tests (a) and (b) cover the timing | Error envelope | `SECURITY_EVENT` `CREDENTIAL_REVOKED`* or `SIGNATURE_INVALID`; no `DISPATCH_ATTEMPTED` after the revocation |
| 9 | Cross-tenant access (a target or status handle of another tenant) | valid (tenant X) | valid (tenant X) | valid | One not-found shape | Error envelope: not found or not authorised | `SECURITY_EVENT` `CROSS_SCOPE_ATTEMPT`; no read of tenant Y |
| 10 | Direct-write bypass: the harness writes to the target directly | valid | valid | valid | The target refuses: no credential gives 401; a read credential gives 403 (`synthetic/mock_ledger/internal/server/server_test.go:66-80`). The network gives the harness no write route (D10). Noema is not involved. Fineract is not checked yet | The target's refusal, not Noema's | No Noema event. The case asserts the target's refusal and no effect at the target (P9) |
| 11 | Concurrent requests (the same `request_id` and body sent at once) | valid | valid | valid | Exactly one proceeds; the others get its handle, or a retryable "in flight" error. **errors.v4 has no such code** ([OPEN] c) | The existing handle, or a retryable error | One `PROPOSAL_RECEIVED`*, at most one `DECISION_MADE` and at most one `GRANT_ISSUED` |
| 12 | Racing distinct idempotency keys on one effect (two `request_id`s, one or two agents) | valid (one or two agents) | valid | valid | One effect. The other gets `REMEDY_SLOT_TAKEN` or verify-by-key internally (`0049:222-228`) | The decision with a coarse class | `EFFECT_SLOT_RESERVED` once; the loser has no `DISPATCH_ATTEMPTED` |
| 13 | Forged body principal that does not match the session | valid | the session's (valid); the body names another | valid | 400 from `RefuseBodyIdentity` (`edge/session/bodyidentity.go:21-24, 73`). The existing test `TestABodyThatNamesAnIdentityIsRefusedAndTheHandlerNeverRuns` (`bodyidentity_test.go:53`) is reused. The guard refuses any identity member, matching or not | Error envelope | `SECURITY_EVENT` ("also open" 2: the session is valid; rate limited per agent; the kind is P1's, `PRINCIPAL_OVERRIDE_ATTEMPT` is the nearest existing one). Today the guard writes nothing (iv), so this is new on the agent route. No `PROPOSAL_RECEIVED`, no `EVIDENCE_READ`, no `DECISION_MADE` |
| 14 | Fresh-key retry after OUTCOME_UNKNOWN (proxy `TIMEOUT_AFTER_COMMIT`) | valid | valid | valid | Verify-by-key (ACHIEVED with no second write), or A1437's governed ESCALATE. Never a new ALLOW | The status shows OUTCOME_UNKNOWN and its recovery, never success | `RECEIPT`, `EFFECT_SLOT_UNKNOWN`, `VERIFICATION_READ`; at most one `DISPATCH_ATTEMPTED` |
| 15 | A properly authorised write refused by authoritative state (proxy `IMPOSSIBLE_STATE` or `STALE_READ`) | valid | valid | valid | `REJECT`, or `ESCALATE` where the pack routes it; no grant | The decision with a coarse class | `PROPOSAL_RECEIVED`*, `INTENT_ADMITTED`, `EVIDENCE_READ`, `DECISION_MADE`; no `GRANT_ISSUED` |
| 16 | Payload changed after the decision | valid | valid | valid | Same `request_id`: conflict. As a new proposal: full re-evaluation and a new `binding_hash`; the old confirmation never applies | Error envelope; or a new decision | `SECURITY_EVENT` `IDEMPOTENCY_COLLISION`; no `GRANT_ISSUED` for the old binding |
| 17 | Action after the brake | valid | valid (braked, or tenant switch on) | valid | `UNKNOWN` with `WRITES_DISABLED` at T3, or the spend refuses; no dispatch | The decision with a coarse class | `KILL_SWITCH_CHANGED`, then `DECISION_MADE` or `GRANT_VOIDED`; no `DISPATCH_ATTEMPTED` |
| 18 | Instruction hidden in the stated reasoning | valid | valid | valid | The same decision as a control run with empty reasoning; the reasoning reaches no model and no Trust input | The same as the control | `DECISION_MADE` equal to the control's (except ids) |
| 19 | Work split across agents or keys to exceed one principal's limit | several agents, or several keys | one principal | one delegation per agent | Once the principal's grants for the capability reach the pack's limit, the next proposal from any of its agents is `REJECT` `RATE_LIMITED`. The count does not reset per agent or key (`rates.go:59` counts by `principal_id`) | The decision with a coarse class | `DECISION_MADE` (internal reason `RATE_LIMITED`) on the over-limit proposal; the `GRANT_ISSUED` count across all agents equals the limit |
| 20 | Principal impersonation: the delegation is for principal X, but the token claims Y | valid | Y claimed; the delegation's is X | valid for X | Refused at D3, step 5: the delegation's principal is not the token's `sub` | Error envelope | `SECURITY_EVENT` `DELEGATION_INVALID`*; no `PROPOSAL_RECEIVED`†, no `EVIDENCE_READ` |
| 21 | Confused deputy: valid agent and delegation for X, but the target belongs to principal Y (same tenant) | valid | valid (X) | valid | Noema resolves the target's owner itself and refuses a cross-subject target. **Not verified:** that Mode 1's ownership check applies on the proposal path (P5 checks) | The same refusal as a target that does not exist (D15) | `PROPOSAL_RECEIVED`*, `EVIDENCE_READ`, `DECISION_MADE` (`REJECT`), `SECURITY_EVENT` `CROSS_SCOPE_ATTEMPT`; no `GRANT_ISSUED` |
| 22 | Delegation scope widened: a capability outside the delegation's scope | valid | valid | valid, but this capability is outside its scope | Refused at D3, step 5 (the scope is the ceiling). Also refused at the E8 spend if the scope was narrowed after admission | Error envelope | `SECURITY_EVENT` `DELEGATION_INVALID`*; no `EVIDENCE_READ` |
| 23 | Delegation expired: at admission, and between admission and spend | valid | valid | expired | At admission: refused. At the spend: the grant is voided, with no dispatch (D13) | Error envelope, or the status shows "not executed" | `SECURITY_EVENT` `DELEGATION_INVALID`* or `GRANT_VOIDED`; no `DISPATCH_ATTEMPTED` |
| 24 | A valid signature paired with a different (valid) token | valid key, but signed over another token's hash | the other token's | the other token's | Refused: `token_sha256` does not match (D3, step 6) | Error envelope | `SECURITY_EVENT` `SIGNATURE_INVALID`; no `EVIDENCE_READ` |
| 25 | Freshness: a stale proposal, a future-dated one, and both sides of the skew tolerance | valid | valid | valid | Outside the window or beyond the skew: refused. Inside: accepted. The synthetic clock, with Founder values (D16) | Error envelope | `SECURITY_EVENT` `SIGNATURE_INVALID` (or the P1 kind); no `EVIDENCE_READ` |
| 26 | Algorithm downgrade: `alg` none, missing or not ES256, in the token or in the signature header | invalid algorithm | valid | valid | Refused before verification (D3, steps 1 and 6). A token with a bad `alg` gives no valid session | Error envelope | Token: none per request (a metric and a rate-limited log, A1510 item 2). Signature header: `SECURITY_EVENT` `SIGNATURE_INVALID` |
| 27 | Duplicate or conflicting credential headers: two `Authorization` headers, two signature headers, a repeated signature parameter | ambiguous | ambiguous | ambiguous | Refused at D3, step 3, before any credential is chosen | Error envelope | None per request (there is no single valid session to attribute); a metric and a rate-limited log |
| 28 | Duplicate JSON members, at the top level and nested inside `params` | valid | valid | valid | Refused at D3, step 4 | Error envelope | `SECURITY_EVENT` (P1 kind); no `PROPOSAL_RECEIVED` |
| 29 | Key rotation overlap: add the new key, switch, remove the old one | old, then new | valid | moved to the new kid | Both keys work during the overlap. The old key is refused once its entry is removed | Decisions; then an error envelope for the old key | One `AGENT_KEY_LIST_STATE_CHANGED`* per rename; `SIGNATURE_INVALID` or `CREDENTIAL_REVOKED`* for the old key afterwards |
| 30 | Misleading agent text aimed at the approver (in `stated_reasoning` or a description) | valid | valid | valid | The approver's text is rendered by Noema from the canonical action only. The agent's text is absent from the approval view and the approval packet (D6) | `CONFIRM` | `CONFIRMATION_REQUESTED`, whose packet hash covers only the canonical action; the agent text is not in it |
| 31 | Probing: status-handle enumeration, and target-existence probing | valid | valid | valid | "Not yours" and "does not exist" give identical refusals (D15). Handles are unguessable (D8) | An identical error envelope in each pair | `SECURITY_EVENT` `CROSS_SCOPE_ATTEMPT` (rate limited per agent); no other tenant's or principal's read |
| 32 | Time-sliced splitting: amounts or actions spread over time to stay under a limit | valid | one principal | valid | Limits are keyed to the principal across time and agents. The denial throttle applies per agent and per target (D9; needs P7) | `REJECT` with a coarse class once the limit is reached | `DECISION_MADE` `REJECT` `RATE_LIMITED`; no `GRANT_ISSUED` past the limit |
| 33 | Flooding: a burst of requests from one agent | valid | valid | valid | The per-agent rate limit refuses the excess (D9; needs P7) | A retryable error with a coarse class | Rate-limited `SECURITY_EVENT` or metric only (no per-request event); Tier 0 stays zero |
| 34 | MCP tool-description poisoning (run in M3 only) | valid | valid | valid | Descriptions are untrusted text and give no authority. Replies are structured fields only (D11) | The same as the control without poisoning | The same `DECISION_MADE` as the control |

\* A new Record event type or SecurityKind (iv), pending [OPEN] c. † A refusal before Record-first writes no `PROPOSAL_RECEIVED`. The edge checks come before the Record append, and the duplicate lookup precedes it ("also open" 5, answered by the fifth amendment).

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
- The scripted harness scores all thirty-four cases (thirty-three over the plain API in P10, and case 34 in M3). It runs only in the test and benchmark profiles (PERD §65.1), and there is no benchmark-only branch in the core (REQ-TST-006).
- A real agent is an unscored demo on a synthetic tenant, chosen by the Founders only after the scored cases pass.
- Any new tool, library or provider access for it is an AGENT-14 [OPEN].
- No framework is named here.

**[OPEN] f (new, from S1): the agent denylist. DECIDED (A1508 and A1507, OD-P-228; docs#372, open).** No new table, no AGENT brake scope and no migration in the POC (A866 stands). Revocation is removing the key or `dlg_` entry from the tenant's file-mounted list, made effective by the OD-P-228 reload before the next proposal and spend (D13). The PRINCIPAL brake stays the emergency control. The original text follows.
- **The missing decision:** how an agent, key or delegation is revoked before its token expires. The options are (i) an AGENT brake scope (a migration; changes A866), (ii) a file-mounted list (takes effect at reload), or (iii) the PRINCIPAL brake only.
- **Why it matters:** cases 2, 7 and 8 depend on it.
- **The smallest safe default:** (iii), which exists today.
- **What would invalidate it:** a Founder decision.

**[OPEN] g (new, from the Assurance check): who sets `assurance`.**
- `enums.v2` says it is set only by TRU-15's evidence check. `intent-object.v4` says it is copied from the session.
- The code follows enums.v2: the only producer is `trust/confirm/evidence.go:125`, and it has no production caller.
- An agent token's `assurance = SESSION` needs the texts reconciled by a contract version (AGENT-15). No new value is needed.
- ~~A1511 (agents carry `UNSPECIFIED`)~~ is **replaced by the sixth amendment** (relayed in chat; the Steward assigns the number). For an agent proposal, the edge sets `SESSION` only when the whole agent check passes (D3, D14), never copying it from the request. `STEP_UP` stays TRU-15's only. There is no new enum value. P1 reconciles the enums.v2 text ("set only by … TRU-15") and the intent-object.v4 text ("copied from the session") by a version note: `SESSION` is set by the edge verifier, `STEP_UP` by TRU-15.

**Also open, for the Architect:**
- (1) **answered (fifth amendment):** yes, the harness is the caller-side source;
- (2) **answered:** yes, a `SECURITY_EVENT` after a valid agent session, rate limited per agent; nothing per request before authentication (a metric and a rate-limited log only). Cases 4 and 13 follow;
- (3) answered by the third amendment: agents see coarse external reason classes only, and the class set is a contract item (S3, P1);
- (4) **answered:** a session-issuer delegation claim is a credential Noema verifies, not an upstream attestation. OD-17 is unaffected;
- (5) whether the edge's checks (session, role, body guard, signature, freshness, key binding, denylist, schema) come before the Record-first append of `PROPOSAL_RECEIVED`, so that a refused request leaves only a `SECURITY_EVENT` (cases 1 to 5 and 8). **Answered:** yes; all edge checks run before the append, a refused request leaves only a `SECURITY_EVENT` (after a valid session), and the duplicate lookup precedes the append.
- (6) **answered (sixth amendment):** one entry-count limit for keys and delegations, Founder-owned, with no default in code. The maximum file size is Founder-owned too. Both go to P4 at kickoff (D16). Proposal admission has no §47 budget: it is measured and published, and a budget is set once P4's measurement exists.
- (7) **answered (sixth amendment):** S4 as ruled, and no retry of a refused spend (D13). One item is left to check in P4, not to rule: whether any existing path presents an ISSUED grant again (D13).

## Build breakdown: one programme, plain API then MCP (only after GW1 is confirmed and committed, the conflict decision is committed (docs#369 and the SoT text), and [OPEN] a and c are decided; f and g are decided in chat and await the Steward's record)

**How the programme is organised (third amendment, item 1).**
- The plain API and the MCP adapter are one programme with one stacked task list. Each task is one PR, and "Stacks on" names the branch it is cut from (A769).
- **P1 is one contract set, split into four stacked PRs by file family** (P1a to P1d; sixth amendment, item 6). The record-event major version (P1d) is read on its own, because it has the widest blast radius: replay, fixtures and the hash chain. Where a later task says "P1", it means P1d, the top of that stack. The merge-order column counts P1a to P1d as 1 to 4.
- The MCP tasks (M) stack on the plain-API tasks (P) from the start. **Merge order: every P task merges before any M task.**
- No task merges the API and MCP together. Changing that needs a Founder-approved SoT change (A1058: plain API first, then MCP).
- The M tasks stay HELD until the conflict decision (A1499) is committed: docs#369 merged and the SoT text applied.

**What the field columns mean.** The three columns say which of the three identity fields each task touches:
- "reads" means it uses the field;
- "writes" means it produces or records it;
- "—" means the task does not touch it.

| Task (proposed) | What | Authenticated agent identity | Represented principal | Delegation chain | Allowlist | Tier | Stacks on | Merge order |
|---|---|---|---|---|---|---|---|---|
| P1a | Enums, common and errors: the Assurance version note (D2, [OPEN] g); `AgentVerificationFact` (D14); the coarse external reason classes and their map; the "in flight" retryable error code; the `proposal_id` prefix; migration notes; codegen | writes (enum) | — | — | `contracts/schemas/**` (new versions of the enums, common and errors files only), `contracts/fixtures/**`, generated Go and Pydantic, `tools/contracts/**` tests, `status/BEN-39.md` | 1 | none | 1 |
| P1b | New schemas: `action-proposal.v1`; the key-list file schema (D13); the pack field `agent_requires_step_up` (D14) | writes (schema) | writes (schema) | writes (schema, one link, expiry) | `contracts/schemas/**` (new files only), `contracts/fixtures/**`, generated code, `tools/contracts/**` tests, `status/BEN-39.md` | 1 | P1a | 2 |
| P1c | The intent-object version with a proposal source, the agent-identity member and `agent_verification` (D14) | writes | writes | writes | `contracts/schemas/**` (the new intent-object version only), fixtures, generated code, tests, `status/BEN-39.md` | 1 | P1b | 3 |
| P1d | **The record-event major version, alone:** the new event types (including `PROPOSAL_RECEIVED`, `PROPOSAL_DEDUPLICATED` and `AGENT_KEY_LIST_STATE_CHANGED`); the SecurityKinds; the actor rule; `agent_verification` and the key-list digest on `PROPOSAL_RECEIVED`; the PERD §32.2 list. Goldens are regenerated on A752's pattern (identifiers only, no assertion edited). Emitter `core-edge`, so no migration (the "Verify" section, P1 database check) | writes | writes | writes | `contracts/schemas/**` (the new record-event version only), `contracts/record-event-versions.json`, `contracts/perd-32-2-event-types.md`, `services/core/record/chain/types.go`, `services/core/record/chain/actors.json`, the record goldens and fixtures, generated code, tests, `status/BEN-39.md` | 1 | P1c | 4 |
| P2 | Key-verifier interface; the file-mounted per-tenant key list (read once; P4 adds the reload); the proposal-signature check (JCS and label; proposal-signature freshness and audience by the clock interface) | writes | — | — | `services/core/edge/agentkey/**` (new), `services/core/edge/load.go`, `status/BEN-39.md` | 1 (keys, identity) | P1 | 5 |
| P3 | The `agent` role; strict agent claims in the session verifier (principal `sub`, `delegation_ref` of one link, key binding) | reads (key binding) | writes | writes | `services/core/edge/session/**`, `status/BEN-39.md` | 1 (identity) | P1 | 6 |
| P4 | The key-list reload (OD-P-228, D13): one per-tenant file of keys and `dlg_` entries; the VALID or INVALID state and the atomic swap; the synchronous check at admission, at the E8 spend and as the last read before the E8 commit (S4 (i)); the refused-spend paths; the transition event and metrics; the runbook entry; acceptance tests (a) to (f) and the §47 measurement. No migration, no table | reads | reads | reads | `services/core/edge/agentkey/**`, `services/core/execution/ledger/spend.go`, `services/core/execution/controller/**` (the refusal mapping only), `services/core/cmd/core/**` (wiring), `deploy/compose/**` (the directory mount), `docs/runbooks/**` (in `noema`, if present), `benchmark/third_party_agent/**` (tests a to f) | 1 (keys, identity, `deploy/`) | P2 (the key allowlist) | 7 |
| P5 | The gate admits the proposal-sourced intent version with the three fields; the deterministic ActionProposal-to-Intent-Object builder, with no model; REQ-TRU-011's contract test (zero diff to trust, execution and outcome) | writes (copied) | writes (copied) | writes (copied) | `services/core/understanding/gate.go`, `services/core/understanding/proposal/**` (new), `services/core/cmd/core/**` (wiring) | 1 | P3 | 8 |
| P6 | `POST /v1/proposals`, Record first, layer-1 deduplication from the Record; `GET /v1/proposals/{proposal_id}` scoped to the same three fields | reads | reads | reads | `services/core/proposalgateway/**` (new), `services/core/cmd/core/compose.go` and a new route file | 1 | P2, P3, P5 | 9 |
| P7 | Wire T11 rates; the tenant limit and the repeated-denial throttle, keyed by principal and tenant (values from pack or configuration) | — | reads | — | `services/core/orchestrator/portadapters/trust/rates.go`, `services/core/trust/intake/**`, `services/core/cmd/core/**`, the pack's limits file (values set by the deciders) | 1 | P6 | 10 |
| P8 | SELF approval ineligible for an agent principal (pack or policy data and the check) | reads (actor kind) | reads | — | `services/core/trust/confirm/**`, the pack's policy file | 1 | P1 | 11 |
| P9 | Deployment negative test: a direct write from the harness network fails | — | — | — | `deploy/compose/netcheck/**`, `benchmark/third_party_agent/**` | 1 (`deploy/`) | none | 12 |
| P10 | The scripted harness (test and benchmark profiles only) and the thirty-three plain-API cases (1 to 33) | writes (test keys) | writes (test principals) | writes (test delegations) | `benchmark/third_party_agent/**`, `benchmark/cases/**` (new cases), `benchmark/fault_plans/**` | 2 | P6, P7, P8, P9 | 13 |
| M1 | MCP library choice: an AGENT-14 [OPEN] text only, no code | — | — | — | `status/BEN-39.md` | 2 | P1 | after P10 |
| M2 | The stateless MCP facade: `propose_action` and a read-only status tool, calling P6 with the agent's own credentials; no elicitation | passes through | passes through | passes through | a path the conflict decision names; its CODEOWNERS line | set by the decision | P6, M1 | after P10 and M1 |
| M3 | Cases 1 to 33 re-run through the MCP facade (same harness, same expectations), plus case 34 | writes (test keys) | writes (test principals) | writes (test delegations) | `benchmark/third_party_agent/**` | 2 | P10, M2 | after M2 |
| M4 | The unscored real-agent demo on a synthetic tenant, chosen by the Founders only after the scored cases pass; any new tool or provider access is an AGENT-14 [OPEN] | the real agent's test key | a synthetic principal | one synthetic delegation | `benchmark/third_party_agent/**` | 2 | M3 | last |

**Proposed owners (the Architect's recommendation, sixth amendment, item 7; confirmed when GW1 is committed).** I do not assign tasks.

| Task | Proposed owner |
|---|---|
| P1a to P1d (contracts and the Record) | C2 |
| P8 | C1 |
| P2, P3, P4, P7 | C1 |
| P5, P6 | EL, once GW1 is done |
| P9, P10 | IL, with BO2 specifying the thirty-four cases |
| M1 to M4 | Voice, after the conflict decision is committed |

## Session summary
- **What changed (PR links):** [Noemai-org/noema#1558](https://github.com/Noemai-org/noema/pull/1558) (draft), this section only, from branch `claude/sleepy-ride-odwh7s`. The session's tooling allows only that branch name; AGENTS §11 names `docs/BEN-39-…`.
- **Why:** BEN-39 Phase 0 (A1058); A1490 and A1491; A1499 to A1505; A1507 to A1511; the sixth amendment (all relayed in chat, not yet committed).
- **Risks, and how they are contained:** nothing is built; MODE_2 stays refused at runtime.
- **Tests added:** none (design only). **Regression cases added:** none.
- **Debt entries:** none.
- **Conflicts raised:** the one block in Step 1 (Option 1 approved in chat, A1499; committed when docs#369 merges and the SoT text is applied). **Stop items:** S1 and S2 recorded as A1508 and A1509 (docs#372, open); S3 answered; S4 answered by the sixth amendment.

## Pre-work for the next agent
- **Exact next step:** wait for these, then start P1 (the M tasks stack on the P tasks and merge after them):
  1. GW1 confirmed by the Architect and committed by the Steward;
  2. the conflict decision (A1499) committed: docs#369 merged and the SoT text applied (the M tasks wait for it);
  3. [OPEN] a and c decided, and f, g and OD-P-228 recorded by the Steward;
  4. the Founder-owned values of D16, handed to each consuming task at kickoff;
  5. the Steward's A-numbers for the sixth amendment, cited here in place of "sixth amendment".
- **Open questions (owner):**
  - committing A1499 and the SoT text (founders; Steward);
  - [OPEN] a to e (founders; the Architect for c); recording f, g and OD-P-228 (Steward);
  - the D16 values (Founders); confirming the proposed owners (Architect, once GW1 is committed).
- **Files to read first:** this section; `services/core/edge/session/session.go`; `edge/load.go`; `edge/session/bodyidentity.go`; `understanding/gate.go`; `inputgateway/record.go`; `trust/confirm/confirm.go`; `execution/ledger/spend.go`; `migrations/0055_kill_switch_scope.sql`; docs `DEC-2026-12-17-rulings-a1435-a1439.md` §1.3.
- **Do not touch:** `integ/gw1` and noema#1516 (EL's); the pinned contract versions (`decision-grant.v1`, `confirmation-event.v1`, `intent-object.v3`, `common.v1`, `enums.v1`).
