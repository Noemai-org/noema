# services/core/cmd/core

Date: 2026-12-06 · Status: the core service binary: health routes plus a large composition root; readiness depends on which components are configured

## What this is for

This is the Noema core process. `main.go` serves `GET /healthz` and `GET /readyz` and mounts the protected `/v1/` API; `compose.go` and the `compose_*.go` and `wire_*.go` files are the only place where the components other folders build (Trust, Execution, Outcome, Record reader, Evidence, the model-service client, the Temporal worker) are plugged together. It holds no product logic. A component that is not configured is named in `/readyz` and the process does not serve half a slice. Docker health checks run the binary with `-healthcheck`.

## Tasks and requirements

- EDG-01 – Core edge: synthetic IdP, session check, routes – In progress, blocked=true (tasks.csv); EDG-02 – events route – In progress, blocked
- STM-01 – Investigation projection, guarded commands, main composition – Done; STM-04 – the core's Temporal worker – In progress, blocked
- UND-04 – Schema gate – Done; TRU-10 – action decision linkage – In progress; TRU-12 – Mode 2-compatible Trust interface – In progress; INP-01 – Conversation continuity – Backlog; AMB-03 – Answer binding – Backlog, blocked; REC-03 – Reconstruction endpoint – Done; TRU-05 – Decision Records and grants – Done; PLT-01 – skeleton – Done
- SEC-09 – cited 11 times; DEBT-04, DEBT-46 – debt register ids, not in tasks.csv. STM-05, STM-06 are cited in code and were not looked up.
- PERD: REQ-STM-001, REQ-API-001, REQ-SEC-004, REQ-TRU-009, REQ-EXE-006, REQ-OPS-003, REQ-VER-004. SoT: INV-12, INV-21, INV-30.

## What is done

- Composition: pack loading and Trust limits, Trust adapters from the verified pack, injection screen, recorder, write path, surfaces, Temporal worker settings (a missing worker setting is a named gap, not fatal, A486; the CA, client certificate and key are one set and mutual TLS is the only connection, STM-04).
- Routes (each mounted only when its component is wired): `POST /v1/conversations` (Input Gateway), `POST /v1/conversations/{conversation_ref}/messages` (the answer to a question, A786, AMB-03: an option, or a text for a missing part; a text with no open question is a follow-up, A1973), `GET /v1/conversations/{conversation_ref}/events` (server-sent events), `POST /v1/confirmations/{confirmation_request_id}`, `GET /v1/investigations/{id}`, and the Record reconstruction route.
- Composition: pack loading and Trust limits, Trust adapters from the verified pack, injection screen, recorder, write path, surfaces, Temporal worker settings (a missing worker setting is a named gap, not fatal, A486).
- What Trust may ask (A1971): `compose_questions.go` tells Trust, from the tenant's own packs, which slot has a question and which question has a text in the bound locale. An example: a message with no time is asked `when`; one with no text for its question is handed off. The texts and their check are the events feed's, so a recorded question can be shown.
- Clarifications: `compose_clarifications.go` gives Trust the per-tenant history, the question lifetime of the pack that declares the intent (the shortest of the tenant's packs when no pack is known for it, A1972) and an id for each candidate set, so a CLARIFY of the composed core is recorded (AMB-02, A803, A814). `compose_label_format.go` reads the pack's `tenant_zone`, `locale_formats` and `units`, so a label writes a time and an amount as the pack does; a pack without them stops the start. `compose_unresolved.go` tells the runner when the evidence adapter refused an intent that names no target, so an answer that leaves the subject open is put to Trust again; the refusal itself is unchanged.
- Answers: `compose_messages.go` builds the messages route from the composed Trust and Evidence, one handler per tenant. An `option_id` answer works. A `text` answer gets "not available", because nothing turns the text into a typed value yet. Without the route the composition is not complete and `/readyz` names "messages route".
- Waiting for an answer (AMB-05): `compose_lapses.go` runs the clarification timer. It starts when an investigation begins to wait and again, for every waiting investigation, when the process starts. A start that fails is a WARN; the wait stands. The times are the pack's.
- Waiting for a time or a notice (OUT-04): `wait_continuation.go` takes a WAITING investigation back to EVALUATING and has the write runner read every source again and ask Trust, as the investigation's own recorded session. Two things ask for it: the time its WAIT decision named (`wait_timer.go`, on the timer of AMB-05), and a notice about its subject (`compose_notices.go`, which pulls the relay). One of them moves the row, or a person's message does. An investigation that spent a grant is left to a person. An evaluation a stopped process owes is run at the next start. One that fails is run again as often as the pack states (`failed_evaluation_repeats`, `wait_repeats.go`, A2160), each repeat is counted on the Record and logged with its number and the time the wait ended, and after the last one Trust records an ESCALATE with the reason `EVALUATION_FAILED`, the investigation goes to ESCALATING with one operator alert, and the handoff of that decision starts as any other (`wait_failed.go`, A2315); with no number stated the first failed repeat is the last. While that decision cannot be recorded nothing moves and nothing is sent. A start that did not happen is made by a later round. ESCALATED still needs a delivery that Outcome verified (A1850). Each tenant has its own place among the notices: one that cannot keep a notice holds no other tenant up. The notices need `NOEMA_NOTICE_RELAY_URL`, `NOEMA_NOTICE_RELAY_TOKEN_FILE` (mode 0400), `NOEMA_NOTICE_SOURCES_FILE` (see `evidence/notices`), `NOEMA_NOTICE_TIMEOUT_MS`, `NOEMA_NOTICE_POLL_MS`, `NOEMA_NOTICE_PAGE` and `NOEMA_NOTICE_MAX_BYTES`: with none of them no notice is pulled and the log says so; with some of them the core does not start.
- Coming back (AMB-05): `answer_resume.go` stands in front of the option handlers. It applies any lapse that is due, resumes a DORMANT investigation, and has the write runner read all evidence again and ask Trust. After EXPIRED the answer is refused with 409. An example: a question at 09:00 goes DORMANT at 09:30; an answer at 11:00 gets 409 `STALE_CANDIDATE_SET` and a new question from candidate set version 2.
- An answer in words (AMB-03): `answer_words.go`. Text for a question about candidates, with its `clarification_id` or as a plain message of the conversation, is matched with the labels of the offered candidates and is then the choice of that option. Words that name no single candidate are a message like any other. An answer from another session of the person than the investigation's own appends `INVESTIGATION_RESUMED` in the answer's transaction.
- A resource named by its reference (AMB-01): `compose_named.go` gives each Interpreter the pack's reference formats and Trust's own ownership read. The read is set once Trust is composed; until then a name is read by the model alone, as before.
- Questions on the events route: `wire_events_clarification.go` shows the person the one open question, from the Record and the stored question, in the words of the tenant's own pack (`compose_events_questions.go`). It shows nothing when the question is answered, replaced or expired. When a question cannot be shown (no text in the pack, a label the card contract refuses, a store that disagrees with the Record) it is withheld: the log line `clarification event withheld` gives a fixed reason, the pack's question key and the count so far. EDG-02, A588, A757, A998.
- Stopping (EXE-19, A1984): from the moment shutdown begins (the signal, the server told to stop after a fatal error, or the process's Close) `/readyz` answers 503 with the reason `stopping` and never goes back; `/healthz` does not change (`stopping.go`). A worker drain that ends by `NOEMA_TEMPORAL_SHUTDOWN_DRAIN_MS` and not because the work finished is logged once as a WARN that names the setting. The public listener closes before the worker drains, so a probe from outside then gets no connection.
- 101 test files in this folder, including `main_compose_*` and route tests.
- Mode 2 (BEN-39 P6b, A1679, A1684; 2026-12-21): with `NOEMA_AGENT_INGRESS_SETTINGS_FILE` and `NOEMA_AGENT_KEY_LIST_DIR`, `wire_proposals_compose.go` gives the proposal gateway its admission (the builder and schema gate of the one pack of the tenant that registers the capability; the tenant's intent store on its orchestrator login with `NOEMA_STORE_TIMEOUT_MS`; subject and epoch as Mode 1) and its run (`proposalRuns` over Mode 1's workers and write runner). Any part missing composes nothing and the routes refuse every request. Not done: the database-backed proof that a proposal reaches an ACHIEVED verdict through the mounted stack (A1684).

## What is not done

- Trust adapters whose data source is not built are named in `/readyz` as `trust.<Name>` (`UnbuiltAdaptersError`).
- `platform/candidaterank` and `evidence/partymatch` are composed through `compose_candidates.go` (trust.Candidates and trust.Ownership over the stand-in read, A935); the telemetry tracer middleware is not mounted.
- Several STM-01 slices wait on other tasks: see `status/STM-01-*.md` (for example the payload reader's screen, `portread` composition).

- **Revoking or rotating the key that signs confirmation requests needs a core restart (SEC-21-1b, A2276; SR on #1896).** The keys the core verifies a request's signature with are read when the process starts (`missingConfirmationKeySettings` names the two settings that must be present, and `/readyz` reports a missing one) and are held for the life of the process. A key revoked or replaced in the key table, or a new key file, does not reach a running core: restart it after the change, then check `/readyz`. Until then the running core still verifies against the old set.

## Blockers and constraints

- Every setting is required with no default (AGENT-16); an error names the setting, never a value. Identity comes only from the verified session (INV-12). The Record comes first (PERD 32.4).
- `cmd/core` is not a protected path in CODEOWNERS, but its composition is the Engineering Lead's by convention (`compose.go` header).
- No industry term in this folder (INV-14).

## What it needs

PostgreSQL logins per tenant, the pack directory and manifest, session and signing-key settings, the model-service address, Temporal; each named in `compose.go` and `wire_*.go`. Compose wiring: IL.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| Edge, Input Gateway | HTTP edge and ingress | [edge](../../edge/), [inputgateway](../../inputgateway/) |
| Orchestrator, Trust, Execution, Outcome, Record, Evidence | composed components | [orchestrator](../../orchestrator/), [trust](../../trust/), [execution](../../execution/), [outcome](../../outcome/), [record](../../record/), [evidence](../../evidence/) |
| Understanding client | model service | [understanding](../../understanding/), [services/model](../../../model/) |
| Workflows | Temporal worker | [workflows](../../workflows/) |
| Platform | clock, ids, redaction, packload, trustlimits | [platform](../../platform/) |
| Image and stack | Dockerfile, Compose | [Dockerfile](../../Dockerfile), [deploy/compose](../../../../deploy/compose/) |
| CI | `core` workflow; `bench-g1-stack` | [core.yml](../../../../.github/workflows/core.yml), [bench-g1-stack.yml](../../../../.github/workflows/bench-g1-stack.yml) |

## How to run its tests

`cd services/core && go test ./cmd/core/...`. Some tests need PostgreSQL with pgsodium and run in CI only (per `status/STM-01-*.md`).

## Sources and gaps

Read: `main.go`, `compose.go` header and `Components`, route greps, `wire_trust_adapters.go` header, `status/STM-01-main-composition.md`, git log. Not established: the complete current list of unbuilt adapters (it is computed at run time); the old services/core README said `/readyz` is always 503, which is no longer a fixed rule.

## The explainer (EXP-01; A155, A787)

`compose_explainer.go` builds `explanation.NewExplainer` from the row reader over the tenants' Trust logins, the payment facts and a recorder over the tenants' `core-explainer` logins. No setting has a default. With none of them it adds no line to `/readyz`; with some it names each missing input after "explainer". Settings: `NOEMA_EXPLAINER_DSN_DIR`, `NOEMA_EXPLAINER_KEY_FILE`, `NOEMA_EXPLAINER_KEY_MAX_ACTIVE` (A787), `NOEMA_EXPLAINER_TIMEOUT_MS`, `NOEMA_EXPLAINER_SOURCE_LABEL`, `NOEMA_EXPLAINER_ZONE`, `NOEMA_CURRENCIES_FILE` (shared with the candidate reader), and optionally `NOEMA_EXPLAINER_NO_WRITE_OUTCOME`. It also needs the Trust logins, `NOEMA_EVIDENCE_TRANSACTION_SLOT` and the pack's `explanation_advice`. Seams with no real source yet: the pinned templates, the candidate reader and the locale rule.

**Candidate reader and locale (A1046, A1047; `compose_explainer_data.go`).** `composeExplainer` fills these two seams when nothing gave them. The candidate reader (`candidateAdapter`) asks #1454's principal-scoped candidates read, over the stand-in source, for the caller's tenant, principal and correlation (`factsource.Scope`), over all time up to now, and takes the candidate whose resource is the subject; the read returns the newest candidates only, so an older subject is not found and its payment facts are unknowns. It needs the stand-in settings, `NOEMA_READ_TIMEOUT_MS`, the pack's recipient matcher and `NOEMA_EXPLAINER_SOURCE_LABEL`; without them `/readyz` names "explainer: candidate reader". The locale (`packLocales`) is the first locale the admitted intent detected (`source.locale_detected`) that the pack has templates for, otherwise the pack's first declared locale (`understanding.locales[0]`, the reading of "the pack default"); a pack that declares none, or whose default has no templates, leaves the seam nil and `/readyz` names "explainer: locale source".

**Other versions of a pack's policy (TRU-08, US-08; `compose_policyversions.go`).** `NOEMA_POLICY_PACK_FILES` names pack files, by absolute path and separated by spaces, that carry other versions of a loaded pack's policy, so that a version published while the core runs has a document. It is optional. Holding a document changes no decision: Trust evaluates a version only when the tenant's operator has published it with that document's hash. A file that cannot be read whole, or whose policy no loaded pack has, stops the core.

**The verifier reads one entity per verification (A1316).** Which reader serves which entity is the pack's data, never a setting (A1949; `compose_archetypes.go`): the pack's `archetype_bindings` name one capability for each kind of action, and the entity its bound outcome reads gets the reader of that kind: `CREATE_WORK_ITEM` the target reader, `APPEND_EVIDENCE` the attachment reader, `LOG_REFERENCE` the logged-reference reader. A pack with other names needs no change here (`testdata/third_pack.json` proves it). Fail closed: two capabilities of one kind, or one capability of two, is `ErrArchetype`; a capability with no outcome, an outcome that reads no single known entity, an entity that already has a reader, and a served set in which nothing opens a target or adds evidence are `ErrTargetEntity`, and no verifier is built. A pack with no `LOG_REFERENCE` has no such reader: the start logs one warning when no served pack has one, and a verification that would need it is refused. The explainer takes the capability whose receipt acknowledges an opened target from the same bindings of each pack. A binding in the pack declares its `subject_variable` whatever its source (`SUBJECT`, or a `PLAN_PARAM`). A refused verification is logged by the name of the sentinel that refused it (for example `ErrOutcomeBinding`), never its message.
