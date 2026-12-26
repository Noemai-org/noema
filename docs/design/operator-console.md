# The operator console: architecture, data sources, sign-in, writes and the build plan

Date: 2026-12-24 · Task: UI-08, console phase 1 (build order step 1: design note, metric definitions, contracts) · Status: **PROVISIONAL design note.** It adds no `cmd/console` code, no route, no migration and no UI. It adds nine response contracts and the metric definitions (section 12). Everything under "Proposed" is for the Architect, SR and the Founder to accept, change or refuse; nothing here is a decision. · Authored by: IO slice agent (Claude)

Requirements: REQ-UI-003, REQ-TRU-017, REQ-TRU-010, REQ-AUD-003, REQ-SEC-001, REQ-SEC-004; SoT v1.18 §39, §47.4, INV-03, INV-12, INV-16, INV-22, INV-25, AGENT-13, AGENT-14, AGENT-15, AGENT-16; the Architect's specification of 24 Dec 2026 (A1901 to A1906, interim until the Steward commits it) and A1850 to A1900 (decision record in docs#432, interim until it merges). Companion files: [console-metrics.md](console-metrics.md) and [console-metrics.v1.json](console-metrics.v1.json) (every metric), [handoff-view.md](handoff-view.md) (the discovery of the handoff view, closed by section 11 here), [operator-role.md](operator-role.md) (TRU-20, the operator token), `contracts/schemas/console-*.v1.json` (nine contracts).

## 0. What this note says, in ten lines

1. **One backend, `cmd/console`, in the core's image, beside `cmd/ops`.** It serves the page and its API from one origin, holds the operator's session in memory, reads through a new read-only, tenant-isolated database role, and forwards the person's own token for every write. It signs nothing, appends nothing, issues no grant and calls no connector, and a test proves each (section 4.4).
2. **The read-only role is `console_read`**, a group role like the existing power groups. Row security keys on `session_user` through a new `console_login_tenant()`, exactly as `decision_login_tenant()` does for Trust (section 4).
3. **Sign-in is OIDC authorisation code with PKCE** through the existing `session.Authenticator` seam (SEC-22, on `main`), which verifies bearer credentials but does not run a login. The login protocol is new code; the bench's synthetic provider needs an HTTP login (section 5).
4. **Every write is a separate, action-bound, single-use operator token verified by the process that owns the write** (`cmd/ops`, or the core's confirmation route). This needs a delta to `trust/operator`, which today verifies one action, a mode change (section 6). The console's own certificate never names a person.
5. **How the browser gets an action-bound token from an enterprise identity provider is the largest unknown.** I propose OIDC `nonce` = the action hash with `max_age` for a fresh login (option B), with RFC 8693 token exchange and RFC 9396 rich authorisation requests as the alternative (option A). Neither is decided. It needs the Architect and the enterprise identity provider's capabilities (section 6.3, question 1).
6. **Live updates are a small server-sent stream of "this list changed" notices, never of data;** the page refetches the list. A heartbeat tells silence from quiet; a polling fallback uses the same notices (section 9).
7. **A1900 needs no second connector interface.** `action-connector.v1` already has `apply`, `find_effect`, `read_state` and `describe`; the handoff connector's "send, find by reference, read back" are those, and "can prove absence" is the signed qualification record's `NO_AUTHORITATIVE_ABSENCE` (section 11.4). HO owns it.
8. **The two rates the Architect defined, verified resolution and autonomy, are not computable today.** The per-action "required action" is not stored. 21 of 58 metrics say `No source` ([console-metrics.md](console-metrics.md) section 0).
9. **Nothing about handoffs exists to read yet:** no handoff row, no `HANDOFF_OPENED` event type, no open route. EXE-18 (HO) builds the first two; the open route and its table are this console's, in one transaction (section 11).
10. **Seventeen questions** need an owner before the build slices that depend on them (section 17). The Founder's values, with a recommendation each, are in section 14.

## 1. What exists today, and what does not (evidence)

Read at `origin/feat/TRU-22-mode-operability` head `b0448182b` (this PR's base, noema#1628) for everything under `services/core` and `ui`, and at `origin/main` `78a91b241` for the SEC-22 seam and what #1628 predates. The 113 open pull requests were searched by file list for `console`, `handoff`, `contracts/schemas/console`, `docs/design/(console|operator-console)` and `cmd/console`: **none builds a console or a handoff view** (a table of overlaps that matter is in `status/UI-08.md`).

| Fact | Where | Consequence |
|---|---|---|
| `cmd/ops` is a separate `main` built into the core image, serving `POST` routes over mutual TLS, with a pool per tenant from per-tenant DSN files, the admin signing ring and the qualification ring. Its README says "not yet in the core image"; the Dockerfile builds `./cmd/ops` and copies `/out/ops` (`services/core/Dockerfile`, RUN and COPY lines). | `cmd/ops/main.go` (all), `cmd/ops/README.md` | `cmd/console` is the same shape: another binary in the same image with its own entrypoint, not a third deployable. |
| The ops routes are `kill-switch:set`, `kill-switch:clear`, `freezes/{freeze}/resolve`, `brakes/{kind}/{keyaction}`, `connector-qualifications`, and (TRU-22) `modes`. All `POST`. | `cmd/ops/opslistener/listener.go:169-175` | There is no read route anywhere for an operator. The console's reads are new. |
| The kill-switch and brake routes take their identity from the verified **client certificate** (`callerOf`), role `RoleAdmin`, principal = the certificate's common name. They take no token. The mode route takes the certificate **and** the person's operator token. | `listener.go:204-232`; `opslistener/modes.go:64-100` | A1905 says the receiving process takes identity from the operator's token, never from the console's certificate. The kill-switch and brake routes need a delta (section 6.4). |
| `trust/operator` verifies one thing: ES256, audience `operator`, claims `sub`, `tenant_id`, `jti`, `iat`, `exp`, `auth_time`, `amr`, `permissions`, `action_hash`; the hash is over **a mode-change request**; the assurance (STEP_UP or SESSION) is read from `auth_time` and `amr` by a Policy of three Founder values. | `trust/operator/verify.go:24-60,148-180,239` | The permission list exists; the action hash is mode-specific. The delta generalises the hash and the permission set (section 6.2). |
| The session token has exactly one role of four (`customer`, `ops`, `approver`, `audit`), ES256, ceiling 15 minutes, no `jti`. | `edge/session/session.go:40-43,53-54` | The console's roles `ops`, `approver`, `audit` are three of the four. A person who needs two roles has two logins. |
| `session.Authenticator` takes a bearer credential and returns a Principal; it is **not** a login protocol, and "assurance is not an output of the Authenticator". | `edge/session/authenticator.go` and `docs/security/authenticator-contract.md` (both on `main`, not on this PR's base) | Sign-in (redirect, code exchange) is new (section 5). Strength of login comes from the operator token, not from the session. |
| The synthetic identity provider is a command that mints tokens (`keygen`, `issue`). It serves no HTTP. | `cmd/synthetic-idp/main.go:1-50` | The bench needs an HTTP login for the console (section 5.4). A development tool, not in the core image. |
| The public edge serves the first path segments `conversations`, `confirmations`, `investigations`, `reconstructions`, `ops`, `record`, `outcomes`; "a new public area is a decision of the Architect". | `edge/edge.go` (publicAreas) | The console is **not** mounted on the public edge: its own listener and route table (section 7). |
| The reconstruction route serves the **audit** role only ("ops has no path to them", A110). | `record/reconstruct/handler.go:19-23` | The actions screen for `ops` and `approver` is a masked projection (`console-action-detail.v1`), never the reconstruction (CONFLICT 1, section 16). |
| Tenant isolation is database-enforced: `tenant_login(login_role, power, tenant_id)`, `decision_login_tenant()` reading `session_user`, `ENABLE`/`FORCE ROW LEVEL SECURITY`, per-power group roles created by `deploy/compose/postgres/init.sh`, mapped by `provision_tenant_login`. | `migrations/0004:19-40`, `0006:24-40`, `0012:82-100`, `0030` | The console role copies this pattern (section 4). |
| `tenant_class` says REAL or SYNTHETIC and only the migrating role sets it; `tenant.name` exists. | `migrations/0083:15`, `0001:32` | The SYNTHETIC badge and the tenant name come from stored facts. |
| The mode data model, the operator token spend (`operator_token_spent`, unique `(tenant_id, token_id)`) and the mode route exist; **GOVERNED on a real tenant already needs the committed capability evidence record**, and the A1894 refusal (managed keys, anchoring) is SEC-24's. | `migrations/0080-0082`; `trust/modes/decide.go:100-130` | Capabilities screen reads these; its "what limits it" list includes the two A1894 sources (contract enum) so SEC-24 needs no contract change. |
| A pending approval is `confirmation_request` with no `confirmation_answer` and no `confirmation_expiry` and `expires_at` in the future; the approver reads the packet through `GET /v1/confirmations/{id}/packet` and answers through `POST /v1/confirmations/{id}`; both are role-gated to the approver. | `migrations/0032:23-75`; `cmd/core/approval_packet_route.go:62`; `cmd/core/confirmations_route.go:122` | Approvals reuse these routes with the approver's own credential (section 8). |
| Server-sent events exist for a customer's conversation: `Last-Event-ID`, a stream never outlives the token, per-principal caps, a write deadline. | `edge/events/README.md` | The pattern to copy; the console stream is its own (section 9). |
| `ui/` is React 19, TypeScript, esbuild, Playwright 1.64.1 and axe-core. The page holds the bounded 65,536-byte frame limit. Overlay only; `inspector/` is empty; the approval panel and evidence panel are built and unmounted. | `ui/package.json`; `ui/src/transport-limits.ts`; `ui/src/approval-packet-panel.ts` | No new dependency. The console is a second entry beside the overlay (section 13). |
| No handoff row, no `HANDOFF_OPENED`, no delivery verdict, no open route. `HANDOFF_OPENED` is named by A1891 and is EXE-18's contract. | `handoff-view.md` section 1; docs#432 section 2 | Section 11. |

## 2. Principles the design holds to

- **The console is untrusted for identity** (operator-role.md section 8, last line). It carries the person's token and shows what the backend says; it decides nothing, signs nothing, and its certificate names no one.
- **The page shows only what the backend verified**, in plain words from the backend; it maps no code, masks nothing and computes no rate (AGENTS §7). Every response is a contract (section 12) whose members are all required and whose objects are closed.
- **Fail closed, one answer.** A wrong tenant, a wrong role and a missing item give the same `404 NOT_FOUND_OR_NOT_AUTHORIZED` (section 7.3). A lost connection keeps the last verified state and says so (section 9).
- **Numbers from stored records, never logs.** `No data` and `No source`, never zero for missing (console-metrics.md).
- **No new dependency, no new datastore.** Go standard library; React and TypeScript as the stack already approved; charts are small in-house SVG; sessions are held in process memory because the read-only role cannot write and Postgres is the only store (INV-30, AGENT-14).

## 3. The process layout

```
 browser ──HTTPS, cookie, CSRF──▶ cmd/console ──SQL, console_read login (per tenant)──▶ Postgres (RLS on session_user)
                                     │
                                     ├──mTLS client + the person's operator token──▶ cmd/ops   (modes, kill switch, brakes, open handoff)
                                     └──TLS + the person's own session/approval token──▶ core public edge (packet, answer, reconstruction for audit)
```

- **Location:** `services/core/cmd/console/main.go` (composition and settings only) and `services/core/console/` (packages: `session`, `login`, `web` for routes and the authorisation matrix, `read` for queries, `forward` for the two outbound clients, `live` for the stream). The Dockerfile gets `./cmd/console` on its `go build` line and its `COPY` line: a `deploy`-adjacent change in `services/core/Dockerfile`, to be made in the first build slice, one small commit.
- **Settings:** every one required, none with a default, an error names the setting and never a value (the `cmd/ops` rule, `main.go:34-60`): listen address; TLS certificate and key; the per-tenant DSN directory (`console_read` logins); the optional per-tenant `record_read` DSN directory (audit role only); the operator CA client certificate and key for the outbound mTLS to `cmd/ops` and the CA that signs `cmd/ops`; the core edge's base URL and CA; the identity provider's issuer, client id, redirect URI and keys (file-mounted); the static bundle directory; the Founder's values of section 14.
- **The bundle** is built by the `ui` build (a second entry, section 13) and mounted read-only into the console's container: no built artefact in the repository, no `go:embed`. The console serves it with `Content-Security-Policy: default-src 'self'; frame-ancestors 'none'` and no inline script.
- **It never imports** `record/chain` (the appender), `trust/grants` and any signer, `execution/**`, `adapters/**`, `platform/connectorsdk`, `providers/**`, or the verifiers in `trust/operator`. It may import `edge/session` (the read-only Authenticator and Principal), the generated `internal/contracts`, `platform/{clock,ids,redaction,masking,config}` and the pure action-hash package of section 6.2. A boundary test follows the build's import closure (section 4.4).

## 4. The read-only, tenant-isolated database role

### 4.1 Design (modelled on migrations 0004, 0012 and 0030)

| Part | Design | Evidence of the pattern |
|---|---|---|
| Group role | `console_read` (NOLOGIN), created with the other groups in `deploy/compose/postgres/init.sh` (a migration may not create a role: `TestNoMigrationAfter0001CreatesARole`). One login per tenant, `console_read__<tenant>`, created beside the others (`init.sh:120-130`, `provision-tenants.sh:91-96`). A change to `deploy/` and to the provisioning script: IL, with the first build slice. | `init.sh:76-77,127`; `migrations/0006:24` |
| Mapping | `tenant_login.power` gains `console_read` (the table's CHECK at `0004:21` is replaced in a new migration); `provision_tenant_login` is replaced so that `v_group` is `console_read` for that power (today `p_power || '_rw'` is the default branch, `0006:28`). | `0004:19-31`; `0006:24-40` |
| Tenant function | `console_login_tenant()` returns `tenant_login.tenant_id` for `session_user` and NULL for any login not mapped as `console_read`; `STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp`; `REVOKE ALL FROM PUBLIC`; `GRANT EXECUTE` to `console_read`. | `0012:88-92` |
| Row security | On each readable table: `ENABLE` and `FORCE ROW LEVEL SECURITY`; `CREATE POLICY <t>_console_read ON <t> FOR SELECT TO console_read USING (tenant_id = console_login_tenant())`. A login with no mapping sees no row. | `0012:93-100`, `0030` |
| Privileges | `GRANT SELECT` on the named tables to `console_read`, **column-listed where a column is sensitive** (no `decision_grant.sig_value`, no `record_event.body`). `REVOKE ALL` of everything else; no INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES or TRIGGER on any table; no EXECUTE on any function except `console_login_tenant()` and the one view function below. | `0001:30-35`; the ACL matrix test pattern in `platform/db/acl_matrix_test.go:1-60` |
| Tables it may SELECT (first wave) | `tenant`, `tenant_class`, `investigation`, `admitted_intent`, `decision_record`, `decision_grant`, `grant_mode_binding`, `execution_receipt`, `outcome_verdict`, `confirmation_request`, `confirmation_answer`, `confirmation_expiry`, `approval_packet` (hash and masked text only; the packet view stays the core's), `capability_mode_config`, `connector_qualification`, `kill_switch_scope`, `decision_plan_inputs`, `exposure_envelope`, `exposure_entry`, `exposure_release`, `policy_publication`, `tenant_pack_set`, `signing_key` (public keys), and, from the handoff slice, `handoff_opened`. | metrics sources, console-metrics.md section 5 |
| Record | Not the table. A **view** `console_record_event(tenant_id, seq, event_id, event_type, object_ref, correlation_id, at, schema_version)` over `record_event`, without `body`, `payload`, hashes or signatures, `security_barrier`, filtered by `console_login_tenant()`; plus the index `(tenant_id, event_type, at)` (a Tier 1 migration on a Record table). The audit role's full reconstruction goes through the core's existing route with the auditor's own token, not through this role. | `record_event` columns `0001:176-190`; console-metrics.md section 6 |
| The audit reconstruction login | The existing `record_read` power (a login per tenant, `record_read_chain(p_tenant)`) is **not** reused by the console for reads: the console forwards the auditor's token to `GET /v1/reconstructions/{id}` (a role-gated, tenant-from-token route). No `record_read` login is given to the console. | `record/reconstruct/handler.go:17-23` |
| Migration numbers | I propose the block **0100 to 0109** for the console (the rule is "0100 and up"; open pull requests hold 0072 to 0074 and the TRU-22 block holds 0080 to 0084). | COMMON brief |

### 4.2 What it cannot do, by construction

It holds no INSERT, no UPDATE and no DELETE anywhere; it has no EXECUTE on `record_insert_t`, `record_lock_head_t`, `decision_grant` writers, `spend`, the exposure writers, `connector_qualification_provision`, `capability_mode_apply_t` or any other function; it is not a member of any `*_rw` group or of `record_emitter`; it is `NOSUPERUSER NOBYPASSRLS`; and a different tenant's row is invisible to it. It cannot sign (no key is mounted, section 3), cannot issue a grant (no EXECUTE), cannot reach a connector (no import, no network route).

### 4.3 Tables are read through queries the metrics define

Each query is in `console/read/`, takes the tenant from the connection (never an argument) and a closed set of parameters (period, filter, cursor, limit), and returns the exact members of a contract. The queries are the ones named in console-metrics.md; a rollup is added only if a measured query misses its page budget and must rebuild exactly from the source tables, with a test comparing it with the direct query.

### 4.4 The test that proves the limits (a Done-when item)

1. **Database matrix** (`platform/db/console_read_acl_test.go`, in the style of `acl_matrix_test.go`): connect as a `console_read` login; for every table in the database ask every privilege (SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER) and every column-level UPDATE and REFERENCES; the answer must be exactly SELECT on the listed tables and nothing else; every function in `pg_proc` of schema `public`: EXECUTE only on the two named; `PUBLIC` holds none. Then **try** the writes: `INSERT` into `record_event`, `SELECT record_insert_t(...)`, `INSERT` into `decision_grant`, `UPDATE tenant SET kill_switch = false`, `SELECT capability_mode_apply_t(...)`: each fails with `insufficient_privilege`.
2. **Tenant isolation** (`TestEveryTenantTable` pattern, and a two-tenant test): a login mapped to tenant A reads no row of tenant B in any listed table or in `console_record_event`; an unmapped login reads none.
3. **Import boundary** (`cmd/console/boundary_test.go`, as `adapters/conformance_e2e/boundary_test.go` does for the SDK): `go list -deps ./cmd/console ./console/...` contains none of the forbidden packages of section 3.
4. **Settings boundary:** the settings parser has no key directory, no signing-key setting and no connector address; a test that lists every `NOEMA_CONSOLE_*` name fails if one names a key or a connector.
5. **Process test with the real ops listener** (build slice): the console's mTLS client certificate with no token gets 401 from every ops route (section 6.4).

## 5. Sign-in, session, cookie and CSRF

### 5.1 Login (proposed)

OIDC authorisation code flow with PKCE (RFC 7636), the console as a confidential client, the enterprise's identity provider as the only authority ("OIDC first, SAML later", `authenticator-contract.md`). Steps: `GET /console/v1/login` sets the short-lived `__Host-noema_login` cookie (`HttpOnly; Secure; SameSite=Lax; Path=/`, it carries the PKCE verifier's server-side key and `state`) and redirects; the provider returns to `GET /console/v1/login/callback`; the console exchanges the code on the back channel, **verifies the returned credential with the `session.Authenticator`** (issuer, audience, tenant, one role, lifetime ≤ 15 minutes, `ValidatePrincipal`), creates the session and redirects to the app. The Authenticator is the only thing that decides who the person is; the console never reads a claim itself.

### 5.2 Session

- **Cookie:** `__Host-noema_console`, 256 bits from `crypto/rand`, `HttpOnly; Secure; SameSite=Strict; Path=/`, no `Domain` (the `__Host-` prefix forbids it), `Max-Age` = the absolute session length. It carries no data. The page cannot read it and no token ever reaches the page, browser storage, a URL or a log.
- **Server side, in process memory:** the principal (id, tenant, role, `AuthnRef`), the identity provider's credential and its `exp` (kept only to forward it to the core for the approver's and the auditor's own calls), the CSRF token, the absolute end, the idle end, the pending actions of section 6.3. The map is bounded; at the bound the oldest idle session ends. **A restart ends every session** (re-login); there is no second store. One console instance per deployment is the stated limit in the POC (question 12).
- **Lifetime and liveness:** the identity provider's credential lives at most 15 minutes (`CeilingLifetime`). Before it ends the console renews silently (`prompt=none`); a failed renewal ends the session at once (fail closed). So a revoked person is out within one credential lifetime, the same window as every other path ("no revocation: revocation is by expiry", operator-role.md section 8).
- **Absolute and idle lengths are the Founder's** (section 14).
- **Logout:** `POST /console/v1/session/end` deletes the server record and clears the cookie.

### 5.3 CSRF and the other browser defences

Every write is `POST`, `Content-Type: application/json`, and must carry the session's CSRF token in `X-Noema-CSRF` (a synchroniser token compared in constant time; it is delivered to the page in the `X-Noema-CSRF` response header of `GET /console/v1/session`, never in a body or a cookie). A write is also refused unless `Origin` equals the console's own origin and `Sec-Fetch-Site` is `same-origin` or `none`. No `GET` has a side effect. No CORS headers are sent. `Cache-Control: no-store` on every API answer. The login-callback is the one cross-site navigation, which is why only its cookie is `SameSite=Lax`.

### 5.4 The bench

The synthetic provider needs an HTTP side (authorize, token, keys) so that "an operator signs in on the bench" is a browser journey. It lives in `cmd/synthetic-idp` (a development tool, not in the core image), signs ES256 with a synthetic key that is derived, never stored, and labels everything SYNTHETIC. This is new code of the first build slice; no dependency.

## 6. Writes: the operator token, action by action

### 6.1 What A1905 asks

Each write token is **bound to one exact action and used once**; raising a mode and releasing the kill switch need a **fresh login**; lowering, switching off and engaging a brake do not; no second approver anywhere. The receiving process verifies the token and takes the identity from it.

### 6.2 The delta to `trust/operator` (not built here)

| Today (`verify.go`) | Delta |
|---|---|
| `Audience = "operator"`; claims incl. `permissions []string`, `action_hash`. | Unchanged. Permissions added: `brake.engage`, `brake.clear`, `handoff.open` beside `mode.change`. |
| `ActionHash(tenantID, ModeChangeRequestV1)`: SHA-256 of the RFC 8785 text of `{tenant_id, schema_version, capability_id, segment, expected_version, read_enabled, write_mode, [not_before, not_after]}`. | A closed `Action` interface (`Kind() string`, `Permission() string`, `Canonical() map[string]any`) with four implementations; the hash is over `{tenant_id, action: Kind, ...Canonical}` for the three new kinds. **The mode-change hash stays byte for byte as it is** (a token minted today still verifies; a test pins it). A new pure package `trust/operator/action` holds `Action` and the hash so the console can compute the hash it must put in the authorisation request **without importing the verifier**. |
| `Verify(token, tenantID, req ModeChangeRequestV1)`. | `VerifyAction(token, tenantID, Action)`; `Verify` becomes a wrapper. The permission the action names must be in `permissions`; the token's `tenant_id` must equal the route's; the hash must equal the action's; otherwise `ErrNotForThisRequest`. |
| Assurance (`STEP_UP` or `SESSION`) from `auth_time`, `amr` and the three-part Policy (`MaxAge`, `AllowedAMR`, `PossessionAMR`). | Unchanged. Which actions require `STEP_UP`: a mode **raise** (decided by `modes.Decide` from the prior state, as today), `brake.clear`. Not: a mode lowering, `brake.engage`, `handoff.open`. The check for the brake sits in the ops route that applies it (a new refusal code `STEP_UP_REQUIRED` for it), as the mode check sits in `modes.Decide`. |
| Once-only `jti` spent in the change's transaction (`operator_token_spent`, `modestore/store.go:175`). | Each new action spends its `jti` in its own transaction with its Record event (kill switch, brake) or with `handoff_opened` and `HANDOFF_OPENED` (open). |

### 6.3 How the browser gets an action-bound token (the open design)

The operator's login at the enterprise identity provider must yield a token that names the exact action. Two ways; **neither is decided and I do not know which the enterprise provider can do** (question 1).

- **Option B (recommended, standard OIDC):** the console puts the action's hash in the authorisation request's `nonce`; for a raise or `brake.clear` it adds `max_age=0` (a fresh login: `auth_time` is now) and the `acr_values` or `amr` the Policy needs; for the other actions `prompt=none` (silent). The identity provider echoes `nonce` and `auth_time` and `amr` in the ID token; the group-to-permission map is the provider's. A small, configured **adapter inside `trust/operator`** maps those standard claims to the verifier's fields (`nonce` → `action_hash`; audience = the configured client id; `permissions` from a configured claim) so one `Verified` struct comes out. The console forwards the ID token as the Bearer and holds nothing else.
- **Option A:** RFC 8693 token exchange with RFC 9396 `authorization_details` carrying the action; the exchange issues an `operator`-audience token with `action_hash`. Cleaner for the verifier, but needs provider support for both RFCs.
- **Rejected:** the console minting or signing a token. It would make the console an identity authority.

Sequence: `POST /console/v1/actions` `{kind, params}` (CSRF) → the console validates the role may start the kind and the params against the same strict decoder the target uses, computes the hash, stores a **pending action** in the session (id, kind, params, hash, short life, one use) and answers `{pending_id, authorize_url}` → the browser goes to the provider → `GET /console/v1/actions/callback` (state matches the pending id; code exchange on the back channel) → the console sends **the request and the token** to the owner over mTLS → relays the owner's answer as `console-mode-change-result.v1` (or the equivalent) and discards the token. A replayed callback finds no pending action; a replayed token is refused by the owner (`TOKEN_REPLAYED`).

### 6.4 The delta to the ops listener (not built here)

1. **The console's certificate names no one.** The operator CA issues the console backend a certificate of a distinct class (a fixed organisational unit, to be fixed by EL). The listener refuses the **certificate alone** from that class on every route (401), and takes `Caller.PrincipalID` from the verified token's `sub` for kill switch, brake and open. Existing break-glass admin certificates keep working as today (question 4: does the Architect want that path to stay?).
2. `kill-switch:set` and `brakes/...` need `brake.engage`; `kill-switch:clear` needs `brake.clear` with STEP_UP. A brake has no clear route today (`opslistener/listener.go:40-41`: engage only); the console offers no scoped-brake clear until a route exists (question 5).
3. New route `POST /v1/ops/tenants/{tenant}/handoffs/{handoff}/open` (section 11.3).
4. The controlplane `Caller.PrincipalID` pattern does not admit a colon (`listener.go:110`); the recorded identity is `operator:<sub>`'s name part or the pattern is widened: a build-slice detail.

### 6.5 Approvals

The approver is the person, not the console. The approvals screen lists with `console_read` and shows the packet through the core's existing `GET /v1/confirmations/{id}/packet` with the approver's own session credential (the console forwards it); the answer is the existing `POST /v1/confirmations/{id}` with the approver's own session credential and approval evidence (TRU-15's approval token, audience `approver`, bound to the packet; noema#1556, #1610, #1629 are open and are stacked on). The core verifies and takes the identity from the session; the console adds nothing.

## 7. Roles and the authorisation matrix

### 7.1 Roles (A1905)

`ops`: dashboard, analytics, capabilities (view), handoffs, actions (masked), health; may start mode change, brake and open-handoff actions. `approver`: approvals and the action each approval belongs to. `audit`: everything read-only, plus reconstruction and Record verification. The backend tells the page which screens and actions its role has (`console-session.v1` `screens`, `actions`); the page decides nothing.

### 7.2 The matrix (the build slice's `authz_matrix_test.go` is generated from this table)

| Route | Method | Roles | Tenant comes from | Token to the owner | Notes |
|---|---|---|---|---|---|
| `/console/v1/login`, `/login/callback` | GET | none (pre-session) | the verified credential | none | the only unauthenticated routes besides the bundle and `/healthz` |
| `/console/v1/session` | GET | ops, approver, audit | session | none | answers `console-session.v1`; sets the CSRF header |
| `/console/v1/session/end` | POST | ops, approver, audit | session | none | CSRF |
| `/console/v1/events` | GET (SSE) | ops, approver, audit | session | none | notices only (section 9) |
| `/console/v1/handoffs` | GET | ops, audit | session | none | `console-handoff-list.v1` |
| `/console/v1/capabilities` | GET | ops, audit | session | none | `console-capabilities.v1` |
| `/console/v1/capabilities/{capability_id}/preview?mode=` | GET | ops | session | none | `console-mode-preview.v1`, a dry run, writes nothing |
| `/console/v1/approvals` | GET | approver, audit | session | none | `console-approvals-list.v1` |
| `/console/v1/approvals/{id}/packet` | GET | approver | session | the approver's own credential, forwarded | the core's `approval-packet-view.v1` |
| `/console/v1/approvals/{id}/answer` | POST | approver | session | the approver's own credential, forwarded | the core's confirmation route |
| `/console/v1/actions`, `/actions/{action_ref}` | GET | ops, audit; approver for an action of an approval of theirs | session | none | `console-actions-list.v1`, `console-action-detail.v1` (masked) |
| `/console/v1/actions/{action_ref}/check-again` | POST | ops, audit | session | the core's governed re-read (does not exist yet, question 6) | never edits the result |
| `/console/v1/reconstructions/{action_ref}` | GET | audit | session | the auditor's own credential, forwarded | the core's reconstruction route |
| `/console/v1/actions` | POST | ops (mode.change, brake.engage, brake.clear, handoff.open) | session | action-bound operator token, section 6 | creates a pending action |
| `/console/v1/actions/callback` | GET | ops | the pending action's session | the token from the provider | one use |
| `/console/v1/dashboard`, `/analytics`, `/health`, `/analytics/export.csv` | GET | ops, audit | session | none | later waves; `approver` gets 404 |

Any route not in the table is 404. The matrix test asserts for every route and every role, and for a foreign tenant's identifier, the exact status and body.

### 7.3 One answer

A role a route does not list, a foreign tenant and a missing item are one `404` with the body of `errors.v3` code `NOT_FOUND_OR_NOT_AUTHORIZED` and one message; the page says "This is unavailable." A missing or expired session is `401` with one body and no cause. No answer names which of tenant, role or item was wrong, and no timing difference is introduced (the existence check and the role check run before any query; a test measures nothing but asserts the same code path).

## 8. Where each screen reads (and who writes it today)

Mask and word choice are backend work: `platform/masking` for references, the pack's labels and reason catalogue for words, `platform/redaction` and the `PlainText` pattern (no run of five digits) as the last check.

| Screen | Reads | Written today by | Gaps |
|---|---|---|---|
| Shell (every screen) | `tenant.name`, `tenant_class`, `tenant.kill_switch`, `kill_switch_scope` | migration `0001:32`, `0083:15`; `execution/controlplane/switch.go:68-100` (`Set`, `Clear`, `Engage`) | none |
| Dashboard (later wave) | the metric sources of console-metrics.md group `needs_attention`, `today_vs_previous`, `safety_strip`, `capabilities` | see the metrics file | open alerts, record break, false success, duplicate effect, unsafe action: `No source` |
| Analytics (later wave) | the sources of the `ana.*` metrics | see the metrics file | the two rates, SHADOW, handoff metrics: `No source` |
| Capabilities | `capability_mode_config` (latest and history), `grant_mode_binding`, `connector_qualification`, `tenant_pack_set` and the loaded pack, `tenant_class`, the committed capability evidence record | `trust/modes/modestore/store.go:65` (`Set`); `cmd/ops/modes.go:46` | the evidence record is committed data outside the database (`modestore`, `modes/evidence.go`); how the console reads it: question 7 |
| Approvals | `confirmation_request`, `confirmation_answer`, `confirmation_expiry`, `approval_packet`, `investigation` | `orchestrator/portadapters/trustpg2/record_events.go:36,50`; `trust/confirm` | the "after approval" state is a derivation (state, verdict); one function, one table test |
| Handoffs | the ESCALATE `decision_record`, the handoff's own receipt and verdict, `handoff_opened` | decision: Trust (`decision_record`, `0012:5`); delivery: EXE-18 (not built); opened: the open route (this console) | section 11 |
| Actions | `investigation`, `admitted_intent`, `decision_record`, `decision_grant`, `execution_receipt`, `outcome_verdict`, `confirmation_*`, `console_record_event` | the powers (Trust, Execution, Outcome, orchestrator) | the nine-stage derivation is one function with a table test |
| System health | `connector_qualification`, `execution_receipt`, `signing_key`, metrics (labelled), anchor store | `cmd/ops/qualifications.go`; `record/anchor` (no command runs it) | circuit state, record verification, anchoring, alerts, voice: `No source` |

## 9. Live updates

- **Stream:** `GET /console/v1/events` (SSE), one per session, bounded in count and in life (never past the session). It carries **notices, not data**: `event: list_changed` with `{topic, list_version, as_of}`, `event: kill_switch` with the new state, and a **heartbeat** comment every `heartbeat_interval_seconds` (stated in `console-session.v1`; the page invents none). The page refetches the named list with a `GET` (the same authoritative path as any load) and replaces its copy. `Last-Event-ID` resumes; on reconnect the server first sends a `list_changed` for every topic, so a missed notice costs one refetch.
- **Source:** a per-tenant probe loop (one per tenant, not per session) reads cheap change markers at the refresh interval (the latest `updated_at` or count of each list's source) and derives `list_version`. The cost is per tenant.
- **Lost connection:** no event and no heartbeat for more than the stated interval, or an error: the page keeps the last verified list on screen, marks it "not live", states "Live updates are lost. This list is as of <time>.", in a polite live region, and retries. On reconnect it refetches every list before it clears the notice (the rule of `ui/src/reconnect.ts`). It never shows an item the backend did not send.
- **Fallback:** polling the same lists at `refresh_interval_seconds`, with the same notice when a poll fails (the rule of `ui/src/polling.ts`). Both intervals are the Founder's, with no default for a real tenant.

## 10. The kill switch on every screen

`console-session.v1` and every list carry the switch (`on`, `since`, `scoped_brakes`) as of the same snapshot as the list. The shell shows the tenant name, the SYNTHETIC badge, the switch and its button, `as_of`, and the live notice. **Stop** (`brake.engage` on the tenant) is one action, no fresh login, reachable at the top of every screen and on a phone. **Release** (`brake.clear`) needs a fresh login. With the switch on: a mode raise is refused (operator-role.md section 5), console handoff items are still created, an external send shows `Held: sending is stopped`, and clearing the switch sends nothing by itself (A1906 Q8). Who may press Stop is question 9.

## 11. Handoffs: closing the discovery, the data flow, and A1900

### 11.1 The CONFLICT block of `handoff-view.md`, closed

`CONFLICT DETECTED` on A1399 point 2 and A1405 against the handoff list is **closed, conditional on docs#432 merging**: A1405 is replaced by A1851 ("a governed ESCALATE delivers one verified handoff"); the handoff view is sourced from A1875, A1876 and A1891 as written in that record, and the Architect's answers Q1 to Q12 (24 Dec 2026) settle the questions of `handoff-view.md` section 4. Until #432 merges, nothing here is committed authority (AGENTS §2, item 3). The note's own findings about what exists stand and are updated in place (`handoff-view.md` section 8).

### 11.2 The data flow (Q3 to Q11)

| Question | Answer applied | Consequence |
|---|---|---|
| Q1, Q2 | reads: the signed-in `ops` session, through `cmd/console`; open: an action-bound `handoff.open` operator token to `cmd/ops` | section 6, 7 |
| Q3 | the list is a read-only projection of the ESCALATE decision, the delivery verdict and `HANDOFF_OPENED`; **no second handoff record** | `console/read/handoffs.go` joins; it writes nothing |
| Q4 | a new handoff-list contract; HO owns `HANDOFF_OPENED`; IO owns the response | `console-handoff-list.v1` (this PR), PROVISIONAL on the `handoff_ref` format |
| Q5 | one row per handoff with a unique key, written **in one transaction with `HANDOFF_OPENED`** | table `handoff_opened(tenant_id, handoff_ref, opened_by, opened_at, event_id)`, primary key `(tenant_id, handoff_ref)`, written only by a `SECURITY DEFINER` function (like `capability_mode_apply_t`) the ops admin emitter login calls, in the same transaction as the Record event and `operator_token_spent`; migration 0100 or above, tenant-isolated, `TestEveryTenantTable` clean |
| Q6 | delivery and opened are two fields, both from the backend; console-only shows "Waiting to be opened", then "Delivered: opened by an operator" | `delivery.status` WAITING_TO_BE_OPENED, DELIVERED_OPENED; `opened` separate |
| Q7 | "You" or a masked operator reference; the Record keeps the subject | `OperatorLabel` (the backend compares the session's subject to `opened_by`) |
| Q8 | kill switch on: console items still created; external delivery "Held: sending is stopped"; clearing sends nothing; a held send needs a fresh decision and grant | status `HELD_SENDING_STOPPED`; the label after the switch is cleared and nothing was resent is question 10 |
| Q9 | a SHADOW ESCALATE decision with its recorded mode is the source; add the recorded mode in TRU-21 | needs `mode` on the decision (a decision-record additive version, with the SEC-20 signing change #1625): the TRU-21 follow-up, **not in this PR**; until it exists a SHADOW row cannot be produced and the Playwright SHADOW action runs on a fixture server |
| Q10 | list every handoff, default unopened, paging; nothing closed or removed | `filter` UNOPENED or ALL; `page` |
| Q11 | include every `DELIVER_HANDOFF` destination, including case systems | `destination.kind` CONNECTOR for any; label from the tenant's setting |

A SHADOW item: `would_have` true, `delivery.status` `NOT_SENT_SHADOW`, `opened` always null, **no Open button** (the route refuses a SHADOW handoff; "opening a SHADOW item never changes state", A1891). Safer reading applied; question 11.

### 11.3 The open route

`POST /v1/ops/tenants/{tenant}/handoffs/{handoff}/open` on `cmd/ops`: mTLS from the console's certificate class **and** the `handoff.open` token bound to `{tenant_id, action: "handoff.open", handoff_ref}`; one transaction: spend the `jti`, insert `handoff_opened` (a unique violation returns the first opening unchanged), append `HANDOFF_OPENED` (reference, `operator:<sub>`, time); if the append fails nothing is stored (PERD §32.4). Loading or listing never calls it. Outcome reads the event back and issues the verdict, and the investigation moves to ESCALATED (A1891): that is HO's (EXE-18).

### 11.4 A1900: one handoff connector interface, already there

The Architect's "one handoff connector interface: send, find by reference, read back; the connector declares whether it can prove absence" is the existing contract `action-connector.v1`:

| A1900 | Existing |
|---|---|
| send | `apply` (`APPLIED`, `DUPLICATE`, `VERSION_CONFLICT`, `REFUSED`, transport class = unknown) |
| find by reference | `find_effect` (`FOUND`, `ABSENT_AUTHORITATIVE`, `NOT_YET_KNOWN`) keyed by the handoff reference |
| read back | `read_state` |
| declares whether it can prove absence | `connector-qualification-record.v1` `missing_guarantees` **does not contain** `NO_AUTHORITATIVE_ABSENCE`; the core follows the signed record (`execution/connector/signed.go`); `qualsig` stays HMAC (A1786) |

The connector SDK (CON-13, noema#1624) already builds connectors from these four messages (`platform/connectorsdk/funcs.go`). **I propose no second interface**: a handoff connector is an action connector whose only command class is `DELIVER_HANDOFF`; the typed Go wrapper the core calls (`Send`, `Find`, `ReadBack`) is a thin port over the SDK's functions, in HO's `execution` code. Where a connector cannot prove absence, "not found" is never proof and nothing is resent (A1881, A1892). The connector's id is chosen by the tenant's settings (TRU-25, `connector_id` pattern `^[a-z][a-z0-9_-]{1,63}$`, as in the qualification record). Every connector lives under `services/core/adapters/<name>/` (`neutrality_guard.json` `connector_roots`: connector directories are excluded from the term scan); no contract, migration or pack lists a channel product, and the new contracts name none (a test, `tools/contracts/test_console_contracts.py`, fails on a product name).

**Proving "the same core tests, unchanged, against three connectors":** the core's handoff tests take a list of connector factories and a connector id; a simulated chat connector (CON-14) and the signed webhook (CON-15) are the first two; a **test-only third connector lives in `_test.go` files under `adapters/`** and registers itself into the test's own registry, so adding it edits no core file (the composition root `cmd/core/compose*.go` is not touched, because the tests build the registry, not the root). Whether the production composition may select a connector by id without a code change per connector, and the guard `core-frozen-diff` (it fails a pack or connector PR that touches `services/` outside the connector's own directory), are HO's to confirm (question 13). This is HO's work (EXE-18, CON-14, CON-15, TRU-25); the console only reads the result.

## 12. Contracts, first wave, and what the later waves add

Nine contracts, responses only, generated types in Go and Python (no TypeScript root is added now, because the `console` audience list needs a generator change, section 13). Fixtures valid and invalid for each; `tools/contracts/test_console_contracts.py` holds the rules; 13 hand mutants of the schemas were each killed (`status/UI-08.md`).

| Contract | Screen | Notes |
|---|---|---|
| `console-common.v1` | all | definitions: `PlainText`, `Label`, `MaskedReference`, `OperatorLabel`, `Role`, `Screen`, `ActionKind`, `KillSwitchView`, `Page`, `ListVersion`, `LiveIntervals`, `Fact`, `Mode` |
| `console-session.v1` | shell | tenant name and SYNTHETIC, role, screens, actions, kill switch, `as_of`, the two intervals, session end; no token, cookie or CSRF |
| `console-handoff-list.v1` | handoffs | one row per handoff; `delivery` (nine statuses) and `opened` separate; the SHADOW, console-only and held rules as conditionals; no assignee, queue, priority or close |
| `console-capabilities.v1` | capabilities | setting, mode in force, highest allowed and every limiting source (incl. SIGNING_KEYS and RECORD_ANCHORING for A1894), evidence, connector, history |
| `console-mode-preview.v1`, `console-mode-change-result.v1` | capabilities | before and after, effect on pending work, fresh login needed, the refusal in plain words; the request is the existing `mode-change-request.v1` |
| `console-approvals-list.v1` | approvals | the real state after approval; the detail is the existing `approval-packet-view.v1` |
| `console-actions-list.v1`, `console-action-detail.v1` | actions | nine statuses; nine stages in fixed order, masked; the reconstruction stays with audit |

**Later waves, each with its own contract and slice** (metric ids from console-metrics.md): `console-dashboard.v1` (`dash.*`, `safety.*`, `shell.kill_switch`); `console-analytics.v1` (`ana.*`, one per section: volume, resolution, autonomy, speed, why-stopped, approvals, reliability, value, SHADOW, version markers; plus the CSV export's header block); `console-health.v1` (`health.*`). Each metric's response carries its numerator and denominator and the `metric_id` that links to its definition.

## 13. Build slices (one slice, one PR; IO owns all; each stacked on the one before where it needs it)

| # | Slice | Needs (stack on) | Tier | Proves |
|---|---|---|---|---|
| 0 | **This PR (#1685):** the note, the metrics, the nine contracts | noema#1628 (base) | 1 (contracts) | contract tests, 13 mutants |
| 1 | `cmd/console` skeleton: settings, listener, cookie, CSRF, login and session, the shell route, uniform 404, the static bundle host; migration 0100: `console_read`, `console_login_tenant()`, policies and grants for the shell tables, `console_record_event`, the index; `deploy/` init and provisioning; Dockerfile line; `cmd/synthetic-idp` HTTP login; **`ui/console/` shell and the SYNTHETIC badge** | #1628, SEC-22 (`main`) | 1 (migrations, identity, deploy) | the ACL matrix, the boundary test, tenant isolation, wrong role/tenant/missing, replayed callback, session expiry, lost connection (shell) |
| 2a | Capabilities and the kill switch: `trust/operator` action delta; ops deltas (console certificate class, brake tokens, no cert-only for the console); `console/read/capabilities`, preview, `POST /actions`, callback; UI | slice 1, #1628 | 1 | wrong token, replayed token, stale version, mode refused, kill switch on, fresh login needed (raise, release) and not needed (lower, stop) |
| 2b | Handoffs (with HO): list, `handoff_opened`, the open route and its event, UI | slice 1, EXE-18 for the delivery verdict and the event type | 1 | one opening, repeats unchanged, listing never opens, SHADOW never opens, console-only waits, `HANDOFF_OPENED` asserted |
| 2c | Approvals and Actions: list, forwarding, the action derivation, UI | slice 1, TRU-15 and TRU-23 (#1556, #1610, #1629) for the approval token | 1 | expired approval, wrong approver, state after approval, no raw event or hash in an action |
| 3a | Dashboard | 2a to 2c | 2 | every number equals an independent query over a seeded set incl. open, unknown, SHADOW and two-currency actions |
| 3b | Analytics (waves A1 to A9) and the CSV export | 3a | 2 | the same, plus the export has aggregates only and its definitions |
| 3c | System health | 3a | 2 | `No source` rows say so |

**The `ui/` change** (slice 1): a second entry `ui/console/` built by `ui/scripts/build.mjs`, its own HTML, no shared global state with the overlay; a `console` audience list in `tools/codegen/ts.json` and the generator's entry-point code (`generate.py:125-156`, `test_codegen.py:283-390`), generating `console.ts` from the nine contracts and nothing else (a test, like the approver entry's, follows the module graph to prove no customer or benchmark contract is reachable); tokens extended in the one `tokens.css` (new state colours with text, never alone); Playwright specs per screen in `ui/browser/` with axe and the privacy scan. **Screenshots are sent as each screen becomes usable.**

**Migration numbers:** the block 0100 to 0109 is proposed for the console.

## 14. The Founder's values (each with a recommendation; none is applied)

AGENT-16: no default for a real tenant; the bench uses values labelled SYNTHETIC in the bench's settings file, and the console refuses to start on a real tenant with any of them absent. A recommendation is the Founder's to accept or change.

| Value | What it bounds | Recommendation and why | Ceiling already ruled |
|---|---|---|---|
| Session length, absolute | when a session ends whatever the person does | 8 hours (one working shift), with an idle end of 30 minutes | the identity provider's credential is renewed within 15 minutes or the session ends (section 5.2) |
| Idle length | when an unused session ends | 30 minutes | none |
| **Fresh-login age** (`Policy.MaxAge`) | how recent a login must be to raise a mode or release the switch | 300 seconds. With option B each raise or release asks the provider afresh, so the age is the time between the prompt and the answer, seconds, not minutes | at most the token lifetime (15 minutes) |
| Operator token lifetime | how long an action-bound token lives | at most 5 minutes (`exp - iat`); the action is used at once | at most 15 minutes (`session.CeilingLifetime`, the verifier's `MaxLifetime`) |
| Pending-action lifetime | how long between "start" and the provider's answer | 5 minutes | none |
| `AllowedAMR`, `PossessionAMR` | which factors count as a fresh strong login | the enterprise's own policy; none from me | none (TRU-20 decision 3) |
| **Refresh interval** | how often the backend re-reads its sources (polling fallback, probe loop) | 10 seconds | none |
| Heartbeat interval | silence after which the page says live updates are lost | 15 seconds (1.5 refresh intervals) | none |
| **Page budgets** | rows per page; bytes per answer; the time a screen may take to answer | 25 rows per list page (a page of 25 rows of the largest list, the handoff row, is about 30 KB, inside the page's 65,536-byte frame limit, `ui/src/transport-limits.ts`); an answer over 65,536 bytes is refused, as the page already does; the time budget is for the Founder to set after the first measured run (I recommend none now: a number without a measurement is invented) | the 65,536-byte frame limit already in the page |
| **Alert limits** | the level at which a tile turns from "count" to "needs attention" | none in phase 1. Show counts and the age of the oldest item without a colour threshold until there is real data to set a limit from; setting one now would be a guess about a safety signal | none |
| Concurrent sessions per principal; sessions per console | abuse bound | 3 per principal; the memory bound is set by the deployment | none |

## 15. Risks

| Risk | Containment |
|---|---|
| The enterprise identity provider cannot echo `nonce`, `auth_time` and `amr`, or cannot issue the permission claim | decided before slice 2a (question 1); the verifier's fields do not change, so the adapter is the only part to swap |
| One compromised console process holds every tenant's `console_read` login and can read all of them | it can only read (section 4.2); row security keys on the login, so one process holding all logins is the same exposure `cmd/ops` already has for admin logins (`cmd/ops/main.go:169-200`); a per-tenant console instance is the stronger option (question 12) |
| A stolen cookie | `HttpOnly`, `Secure`, `Strict`, `__Host-`, server-side record, idle and absolute ends, no token in the page; a stolen cookie cannot make a write without the provider's fresh answer for that action |
| A hijacked session lowers or stops capabilities | accepted by the operator-role note (section 8): a denial of service against the customer's own automation, not an unsafe action |
| The page shows a number that is not the number | every figure equals an independent query on a seeded set (a Done-when item); the metrics file says `No source` where nothing exists |
| Analytics reaching Trust (A1904) | a CI rule: `trust`, `execution` and `outcome` may not import `console/**` or `cmd/console`; the console imports none of theirs |
| In-memory sessions lost at restart | accepted; stated (question 12) |
| Overlap with SEC-20 (#1625) on the decision record when the `mode` member is added | stack on #1625, do not race it |
| `core-frozen-diff` and the neutrality guard count the console's code | the console names no pack, product or industry term; the guard was run on the contracts here and reports no console finding |
| A form of "case management" creeping in | every list contract is closed and a test fails on `assigned_to`, `queue`, `priority`, `category`, `closed` |

## 16. CONFLICT DETECTED

**CONFLICT 1: `ops` reads actions; the reconstruction is audit-only.**
```
CONFLICT DETECTED
Affected IDs: A1901 item 6 and A1905 (ops: actions (masked)), A110 (DEC-2026-11-08: reconstruction is audit only, "ops has no path to them"), REQ-AUD-003, INV-12
Statements in conflict: the Architect's specification gives the ops role a masked action view and the approver "the action each approval belongs to"; A110 and record/reconstruct/handler.go:19-23 give the reconstruction to the audit role only.
Evidence: handler.go RoleAudit; the specification of 24 Dec 2026.
Proposed alternatives: (1) a separate masked projection, console-action-detail.v1, built from stored tables with no events, no hashes and no payload; audit alone gets the reconstruction route (applied). (2) widen A110 to ops: refused, it changes a committed ruling. 
Safer reading applied meanwhile (AGENT-20): alternative 1.
Decision required from: the Architect (confirm the projection is the whole of what ops and approver see).
```
**CONFLICT 2 (conditional): the console's reads of an unmerged decision record.** The handoff view cites A1851, A1875, A1876 and A1891 of docs#432, interim until it merges (AGENTS §2, item 3). Applied: design only; nothing is built on them before they are committed. Closes when #432 merges.

## 17. Open questions (each with an owner)

1. **The action-bound token from the browser** (section 6.3): option B (OIDC `nonce` and `max_age`) or option A (token exchange and rich authorisation requests)? Which does the enterprise provider support? **Architect, Founder.**
2. **The login protocol** (section 5.1) is OIDC code with PKCE. Confirm, and confirm the bench provider's HTTP side (5.4) is in scope of slice 1. **Architect.**
3. **The permission claim and the tenant claim** an enterprise provider must issue (`permissions`, `tenant_id`), and who maps its groups. **Founder (customer setup).**
4. Should the cert-only break-glass admin path on the ops kill-switch and brake routes remain for non-console admin certificates (section 6.4)? **Architect.**
5. A brake has no clear route; the console offers none for a scoped brake until one exists. Build one or leave scoped brakes engage-only? **Architect, EL.**
6. **"Check again"** (an unknown outcome) needs a core route that starts a governed read and never edits the result. None exists (`execution/recovery` has the order, no HTTP route). Who builds it, and under which role? **Architect, EL.**
7. How does the console read the committed capability evidence record (data outside the database) for the capabilities screen? **EL.**
8. The `handoff_ref` format and whether it is the ESCALATE decision's id. **HO** (EXE-18).
9. May the `approver` or `audit` role press Stop? I applied `ops` only. **Architect.**
10. After the switch is cleared and nothing was resent, what does a held item say? I propose it stays `HELD_SENDING_STOPPED` until a new decision and grant exist. **Architect, HO.**
11. Does "opening a SHADOW item never changes state" mean the route refuses it (applied) or records and changes nothing? **Architect.**
12. One console instance per deployment with in-memory sessions (applied), or one per tenant? **Architect, IL.**
13. How the production composition selects a connector by id without a per-connector code edit, and what `core-frozen-diff` allows (section 11.4). **HO.**
14. The recorded mode and `needs_write` on the decision (console-metrics.md section 3): additive contract and Trust change, stacked on SEC-20. **Architect.**
15. The Founder values of section 14. **Founder.**
16. The metrics questions of console-metrics.md section 7 (shared denominator, the reserved amount, the proxy, older pack versions, voice row, two clocks). **Architect.**
17. The static bundle: mounted read-only (applied) or embedded? **EL, IL.**

## 18. WCAG 2.2 AA and the test plan

The checklist of `handoff-view.md` section 6 applies to every screen and is extended here: every chart has a title, a unit, a period and a **table view** that is the default for assistive technology; no meaning by colour alone (state colours are added to the one `tokens.css` with a text label); keyboard order follows reading order; focus is never moved by a live update; the emergency stop and the approvals work on a phone (touch target at least the file's `--noema-touch-target`); loading, empty, error, lost-connection and no-permission states for every screen (a Playwright action each); reflow at 320 CSS pixels. Evidence is axe clean (`wcag2a`, `wcag2aa`, `wcag21aa`, `wcag22aa`) on every screen and state, a keyboard-only run of each action, and a recorded manual screen-reader pass; **no compliance is claimed** (SoT §50.2). The nine handoff actions of `handoff-view.md` section 5 stand, with section 11 above in place of its fixture assumptions where the real route now exists. Every Playwright test also runs the privacy scan (no run of five digits, no internal code, no token) and asserts no write control exists for a state the backend did not offer.

**Tests that must be seen failing first** (the Done-when list): wrong tenant, wrong role, replayed token, expired approval, stale version, mode refused, kill switch on, lost connection, empty data, no source, and the proof that `cmd/console` cannot write the Record, issue a grant or reach a connector (section 4.4).

## 19. What this note does not do

No `cmd/console`, no route, no migration, no UI, no change to `trust/operator`, `cmd/ops`, `deploy/`, `.github/` or the shared index files. It edits no file under `/home/user/docs`. It adds no dependency. Rows for the shared indexes are in `status/UI-08.md`.

## Sources

`AGENTS.md` §2, §3, §5, §7, §10, §11; `docs/design/operator-role.md`; `docs/design/handoff-view.md`; `docs/security/authenticator-contract.md` (on `main`); docs#432 `DEC-2026-12-24-rulings-a1850-a1876` §2 (A1850 to A1900), SoT v1.19 and PERD v1.42 §40.1 and §32.2, plan v1.55 rows UI-08, SEC-24, EXE-18, CON-14, CON-15, TRU-25; `services/core/cmd/ops/**`, `cmd/core/approval_packet_route.go`, `confirmations_route.go`, `cmd/synthetic-idp/main.go`; `edge/edge.go`, `edge/session/**`, `edge/events/README.md`; `trust/operator/verify.go`, `trust/modes/**`; `execution/controlplane/switch.go`; `record/reconstruct/handler.go`, `record/anchor/README.md`, `cmd/record-verify/README.md`; `migrations/0001`, `0003`, `0004`, `0006`, `0007`, `0012`, `0025`, `0026`, `0030`, `0032`, `0049`, `0050`, `0052`, `0053`, `0058`, `0080` to `0083`; `platform/db/acl_matrix_test.go`; `contracts/schemas/action-connector.v1.json`, `connector-qualification-record.v1.json`; noema#1624 `platform/connectorsdk/funcs.go`; `tools/ci/neutrality_guard.json`; `ui/package.json`, `ui/src/transport-limits.ts`, `ui/nginx.conf`; `tools/codegen/generate.py`, `ts.json`.
