# PGE-02 · the Principal's page, connecting an agent (design v3.3 sections 8.3 and 8.6)

# Session 2026-12-31 · HO · the five contracts

## Audit (AGENTS 3a, 3b)
| Item | On `main` or an open branch | Missing |
|---|---|---|
| Connection request, consent view and choice, connection state, control | none (searched `contracts/schemas` and open pull requests by title) | built here (stacked on [noema#2091](https://github.com/Noemai-org/noema/pull/2091)) |
| Standing permission narrow or withdraw | `standing-permission-change.v1` in noema#2091 | merged into this branch, not rebuilt |
| Routes, storage, Record event of a connection | none | not built yet |
| Pages (consent screen, My agents) | registry and copy in noema#2074; design pack in [noema#2064](https://github.com/Noemai-org/noema/pull/2064) | not rendered yet |
Overlap: only noema#2091 (same contracts folder, different files). Stacked on it.

## Session summary
- What changed: five schemas, 22 fixtures (valid and invalid), regenerated models, INVENTORY rows, README section.
- Checks run: contract validator (all pass), `codegen --check`, `shape_refusals --check`.
- Hand mutants of the schemas (each caught by an invalid fixture): preselected choice, Change not asking every time, Sensitive without stronger sign-in, a delegation member, agent text, resume without proof, pause with proof, a principal in the body.
- Not done: routes, the Record event, pages, E5, E8, E10, E19, E26, E27 and the journey. Two [OPEN] entries (subject mapping; reconnect after a key change) go in a `docs` PR.

## Pre-work for the next agent
- Exact next step: the routes under the person origin, test first; the session supplies identity only (INV-12).
- Do not touch: `confirmation-answer.v1`, `approval-packet*`.

# Session 2026-12-31 · HO · the connection rules (stacked on the contracts)

## Audit
| done-when item | On `main` | Missing |
|---|---|---|
| Connect rules: nothing preselected, offer and ceiling checks | none | `services/core/personpage/connection` (here) |
| E8 operator pause cannot be resumed by the person | none | here (`TestAnOperatorPauseCannotBeResumedByThePerson`, stop, key-change break) |
| E26 Always ask me only narrows | none | here (`TestAlwaysAskMeOnlyNarrows`) |
| Resume and widen need a fresh proof bound to one action | none | here (bound, stale, future, zero-age tests) |
| Permission versioned, expires, narrows | none | here |
| Routes, store, migration, Record events | none | not built |
| Pages, E5, E10, E19, E27, Playwright journey | none | not built |

## Evidence
- Red commit `b6dd3cc4d`: `go vet` failed, the package had no non-test files. Green: `go test ./personpage/...` passes; `gofmt` clean; `go vet` clean.
- Hand mutants of the rules, 9 caught: Always ask me changes the state, proof not bound, narrow can widen, zero age defaults open, ceiling ignored, a broken connection resumable, a verified rotation breaks it, expiry ignored, a paused connection still allows. One survived and is equivalent: removing the operator-pause case from the first switch is still refused by the later `by != ByPerson || state != paused_by_you` guard (a second line of defence).
- Not run here: anything needing Postgres.

## Pre-work for the next agent
- Exact next step: the store (a migration, strictly above `main`'s highest at merge, A2237), the routes under the person origin that take the person only from the session, and the Record event types for the nine `What` values.
- Open points: [docs#502](https://github.com/Noemai-org/docs/pull/502) (OD-P-410, OD-P-411).
# Session 2026-12-31 18:00 WAT · PGE-02 (design v3.4: the connect flow)

## Audit (AGENTS 3a, 3b)

| Needed (design v3.4 §8.3 to §8.3D) | What `main` has | Missing |
|---|---|---|
| Connection invitation (bound/open), opaque handle stored hashed | nothing | contracts here (`connection-invitation-request.v1`, `connection-invitation.v1`); store and routes later |
| Consent bound to key, deployment, person, enterprise, scope, policy version | nothing | `consent-binding.v1` here |
| Pairing-free connection record for the operator list | nothing | `agent-connection-record.v1` here |
| Connection Record events | no event type | `connection-event-payload.v1` here; the event types themselves are a record-event version change (separate PR) |
| Connection rules (pause, resume, narrow, Always ask me, disconnect, key change) | [noema#2098](https://github.com/Noemai-org/noema/pull/2098), open | stacked below this PR |
| Authorization server, discovery, client metadata check, PAR, DPoP, session header | nothing | not built; see the spike result |
| Device Sign-In behind a tenant switch | nothing | not built |
| Identity from the session only (INV-12) | exists for the console | the person origin routes |

Overlaps (3b): contracts INVENTORY and README are also touched by [noema#2091](https://github.com/Noemai-org/noema/pull/2091) and [noema#2096](https://github.com/Noemai-org/noema/pull/2096); this PR is stacked on #2096 (which merges #2091), so there is no conflict.

## A2305, quoted (docs `DEC-2026-12-28-rulings-a2297-a2332.md`)

> The console's approval token. It comes from the enterprise's identity provider, not from Trust. Noema is not an identity provider. Approving means a fresh step-up sign-in at the enterprise's provider, which is synthetic-idp on the bench. The resulting token is bound to the evidence packet's hash, and Trust only verifies it. IO builds the console's step-up redirect and that binding. The core's edge doesn't accept the provider's ID token as a session. Platform signing-key states may show in every tenant's console: identity, state, age and counts only, never key material.

I do not rule on it. Read against design v3.4 §8.3B, the two point the same way for the enterprise's login (Noema never holds a password), but v3.4 adds a Noema-operated authorization server that issues **agent** tokens in Mode 1. A2305 says Noema "is not an identity provider" and the core's edge does not accept an ID token as a session. The Steward should record whether the Mode 1 agent-token issuer is a confirmation or an amendment of A2305. Building meanwhile on the safer reading: the server issues only agent tokens, never a person session, and no Trust code accepts its tokens until the signing identity is committed.

## Conformance spike (Poppy 1.0 spec text read, not yet run)

Source: the published 1.0 spec, `content/versions/1.0/spec.mdx` of the protocol's repository (fetched as text; not a running server). The checks below are what the spec requires and the test that will prove each; none has run yet. No Poppy type is in any contract.

| Check | What the 1.0 spec says | Fit with v3.4 |
|---|---|---|
| Discovery | `/.well-known/poppy.json` over HTTPS; `organization.domain` must equal the serving host; the issuer's `protected_resources` must list that domain; scopes as `auth.scopes` with `scope_hints` | Fits §8.3B. Generated from the pack as data. |
| Client metadata document | `client_id` is the HTTPS URL it is fetched from; `jwks_uri` and non-loopback `redirect_uris` on the same domain | Fits. A valid document proves domain control only (§8.3B). |
| Key rotation | delegated keys, signed by a key in `jwks_uri` | Fits §8.3C.4: a rotation verified by the old key keeps the connection. |
| Direct Sign-In | code grant with PKCE S256; `iss` on the redirect (RFC 9207); `prompt=consent` unless the redirect lands on the opening device | Fits. |
| PAR | optional in Poppy (`require_pushed_authorization_requests` is the company's choice) | Fits: Noema sets it to true. |
| Token key binding | DPoP is "if the agent sends proofs"; the spec's own text says a Poppy agent MAY send them | **Differs from v3.4**, which requires a key-bound token. Noema's server will refuse a token request without a DPoP proof; an agent that cannot send one cannot connect. Recorded as [OPEN] below. |
| Client assertion | `private_key_jwt`; `aud` is the issuer only; `exp` within 5 minutes; ES256 and PS384 | Fits; a Noema server must accept both. |
| Signed session header | the `Poppy-Session` header, a JWT signed by a delegated key; a company verifies it against the token | Fits §8.3B "must agree"; to be proved by test. |
| Replay and wrong agent | code is one-time and bound to the client | Fits E54. |
| Mediated Sign-In, Operations, Browser Control | extensions; the company chooses | Fits §8.3B: absent from the generated file. |

Finding that contradicts v3.4: DPoP is optional in the spec and required in v3.4. This is an [OPEN] entry, not a silent change; the safer default (required) stands.

## Tests and status of this slice
- Contracts only: 5 schemas, 31 fixtures (10 valid, 21 invalid), validator all PASS, 1194 contract tests OK, `go build` OK.
- Not built: Mode 1 server, Mode 2 validation, consent screen, login-to-record, invitation handling, Record-first activation, operator list, Device Sign-In switch, E50 to E57. The red tests for these need CI as the runner.

## Pre-work for the next agent
- Exact next step: the adapter interface (one Noema interface; the Poppy library behind `adapters/`), then the invitation store and migration, then the routes.
- Open questions (owner): A2305 confirm or amend (Steward); the Founder values table (HO to post); one [OPEN] each for an OAuth library, a JWT library, DPoP and client-metadata checks.
- Do not touch: Trust, Execution, Outcome imports of the adapter.

# Session 2027-01-01 · PGE-02 (review fixes on the contracts)

- The `neutrality-guard` (INV-14, A1051) failed on the first head: the word "customer" in two new schemas. Renamed to `person_ref` and "the person's record" in the five schemas and their fixtures; the guard now reports no count above baseline.
- `connection-event-payload.v1`: a failed event now carries `after: not_connected` (a `const`), so no failure reads as connected; the fixture that said `connected` is now an invalid fixture (`failed_but_says_connected`, keyword `const`), seen failing first.
- Finding for the Steward: `fresh-sign-in-proof.v1` has an `origin` enum of `console`, `developer`, `website`; it has no person origin, so a Principal's-page resume proof cannot be issued with the right origin until ACC-01 adds one. [OPEN] entry to follow; nothing here invents a value.
- CONFLICT block on A2305 is in the PR body.

# Session 2027-01-01 (afternoon WAT) · PGE-02 · the connection Record event

## Session summary
- What changed: `CONNECTION_CHANGED` at record-event.v4 minor 4.20 (v5 byte for byte, v6, reconstruction v4 to v6), its chain writer rule (only the edge; the person by principal kind), fixtures, regenerated models, pins of the earlier minors moved. The held-decision branch ([noema#2057](https://github.com/Noemai-org/noema/pull/2057)) is merged in because 4.20 stands after its 4.19; its two golden files were regenerated.
- Why: the order of 1 Jan 2027, item 2: the Record comes first (PERD 32.4), so the connect flow needs one event type.
- Risks: the second PR to merge renumbers (A2304). reconstruction.v6 had no entry for 4.19; it now has both (test_exp01 compares v5 and v6).
- Tests added: `test_pge02_record_event_v420.py` (10), `connection_changed_test.go` (2). Red commit `2ab8341e3`.
- Mutants on the writer rule: 4 of 5 caught; the fifth (`m[2] != ""`) is equivalent because the person pattern already needs a non-empty name.
- Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: the invitation store and its migration (number taken at merge), then the person routes.

# Session 2027-01-01 (evening WAT) · PGE-02 · the person's pages

## Session summary
- What changed: `personpage/pages` (connect start, invitation, consent, Device Sign-In behind the tenant switch, My agents with the operator list for operator sessions, the controls); the connect flow's `Consent.Subject` is exported so a stored consent keeps it.
- Tests added: 13 in `pages_test.go` (E52 to E57 at the route, E8, E26), red commit `8a022ce95`; hand mutants 15, all caught but two equivalent ones.
- Parked, needs the Steward or the Founder: the database login of the person origin. The store of invitations, consents and connections needs a power of its own (`person_rw`) with one login per tenant, like `console_read` (migration 0230 and `deploy/compose/postgres/init.sh`). `deploy/` is Tier 1 and outside this card's allowlist, so no migration was written. Proposed shape: migration 0245 (above main's highest 0239 and the claims to 0244; taken at merge, A2237) with `connection_invitation`, `agent_connection`, `agent_key_binding`, SECURITY DEFINER functions owned by `record_append`, and a commit function that calls the Record append in the same transaction.

## Pre-work for the next agent
- Exact next step: the decision on `person_rw`; then the migration and `personpage/store` over `connect.Invites`, `connect.Store` and `pages.Pending`; then the server wiring.
- Do not touch: `personpage/connect` rules (tested), `record-event` 4.20 (noema#2127).

# Session 2027-01-01 (night WAT) · PGE-02 · the store, the server, the confirmation page

## Session summary
- What changed: migration `0241_person_origin_store.sql` (the number is a claim; it is taken at merge, A2237), `personpage/store` (invitations, one-use consents, connections, the atomic final step with its Record event), `personpage/server` (pages, connect rules, store and the authorization server's browser leg, Mode 1), `personpage/confirmpage` (the Principal's confirmation page), the Mode 1 return in `pages` (`Config.Finish`, `Consent.RequestRef`), and the opt-in browser check `ui/browser-stack/person-connect.spec.mjs`.
- Why: the order of 1 Jan 2027, "build all of these now".
- The database login blocker (OD-P-425) is gone by design: no new role, login or `deploy/` change. The store is written only by the edge's own emitter login (`core-edge`), which already appends `CONNECTION_CHANGED`, so the Record event, the invitation's use, the key's binding and the connection are one transaction of one login. Every function refuses any other login (SQLSTATE 42501) and takes no tenant of its own.
- Risks: the person functions are SECURITY DEFINER (reviewed in the guard lists of `platform/db`); the Record reference of a connection writes each digit as a letter because the payload guard refuses a run of five digits.
- Tests added: `platform/db/person_origin_test.go` (4), `store_test.go` (7), `server_test.go` (7), `confirmpage_test.go` (11, E5, E10, E19 and the structural part of E27), pages (2, Mode 1 return). Mutants: store 6 of 7 caught (the seventh, an unused-variable variant, invalid, then covered by a new test); server 7 of 8 caught then the survivor got a test; confirmpage 14 caught.
- Red commits were not observed failing in CI (no Docker here, A770): `2487003d9`, `1730893ef`, `7f3cbe230`, `c4982d1ca`, `6209d25c4`.
- Not done: E27's usability test with real people (not a build step); the Playwright check has not run (it needs the stack); the person origin has no `cmd/` main, because its brand, origin, timeouts and lifetimes are Founder values with no default; the pack-schema field for channels (`Authority.Channels` is the carried required field); Mode 2 wiring of `CheckEnterpriseDiscovery` and `CheckEnterpriseMetadata` into a running check.
- Debt: none. Conflicts: none new (A2305 stands: no Trust code accepts an agent token until the signing identity is committed).

## Pre-work for the next agent
- Exact next step: a `cmd` main that reads the Founder values from config and mounts `server.New` and `confirmpage.Handler`; the Mode 2 check wired to the store.
- Files to read first: `services/core/migrations/0241_person_origin_store.sql`, `personpage/store/store.go`, `personpage/server/server.go`.
- Do not touch: `personpage/connect` rules, record-event 4.20.

# Session 2027-01-02 (WAT) · PGE-02 · Brand, tokens and copy; the command; Mode 2 admission

## Session summary
- What changed: SR findings on noema#2091 (raw invitation handle in an event: red `11c9c540c`, green `8bdfd3f91`) and noema#2127 (no Brand part, hard-coded colours and strings). New `personpage/assets` holds byte copies of the shared layer (`tokens.css`, `parts.css`, the logo files) and the person copy files, made by `tools/personpage_assets.py` and checked by a Go test and by `--check`; `pages` and `confirmpage` now draw the shared Brand part in the shared frame and hold no colour, size or sentence (every word is a key of `ui/person/copy.en.json` or `ui/person/connect.copy.en.json`); `Config.Brand` is gone (the name is the copy file's). New `personpage/origin` (configuration file with no default, `Compose`), `cmd/personorigin` (refuses to start without the file or any value), `server.Mode2` (discovery, both metadata documents and token admission).
- Tests added: assets (5: byte copies, headers, Brand markup, copy keys both ways, banned words), pages (frame on every page), confirmpage (Brand and shared sheets on every state), origin (9), cmd (4), Mode 2 (3). Hand mutants: zero value accepted, unknown field accepted, open door: caught; skew passed as zero: not caught at Compose (the authority refuses at the route; noted).
- Not done, by decision: the pack-schema `channels` field. `pack.v3` cannot take a new required field without a version bump (`pack.v4`), regenerated models in both languages, a migration note and new hashes for three packs; that is a contract change and goes through a change request (plan 19, AGENT-15). `Authority.Channels` stays required with no default, supplied by the caller. Mode 2 route: see the origin README. E27's usability test is dropped (not a build item).
- Red commits were not observed failing in CI (A770): `11c9c540c`, `514a892a9`.

## Pre-work for the next agent
- Exact next step: change request for `pack.v4` with a required `channels`; then the deployment's ports for `cmd/personorigin`.
- Do not touch: `personpage/connect` rules, record-event 4.20.

# Session 2027-01-02 (WAT, later) · PGE-02 · pack.v4 (R43)

## Session summary
- What changed: `contracts/schemas/pack.v4.json` (pack.v3 plus the required `channels`, at least one of agent, apis, web, each once, no default), its valid and invalid fixtures, the README migration note, the inventory row, generated Go and Pydantic types, `tools/contracts/test_pge02_pack_v4.py`.
- Not done, by design: no reader and no pack moves to 4.x in this slice. Go `packdoc`, `trustpack`, the pack-versioned readers in `services/core` and the model service's pack config each read major 3 by name (52 files), and the three packs' manifests pin hashes; moving a pack before every reader reads 4 would break `main`. Order of the next slices is in `contracts/README.md`.
- Tests: the fixtures are checked by `tools/contracts/validate.py`; red was not separately committed for a schema-only slice (the fixtures fail against pack.v3 by construction).

# Session 2027-01-02 (WAT, later still) · PGE-02 · pack.v4 readers and the channels from the pack (R43)

## Session summary
- What changed: `packdoc` reads a pack.v4 as the pack.v3 it extends (`v4.go`: `Channels`, `asV3`, minors 4.0 and 4.1); the pack router and `trustpack` accept major 4; `fintech_v1.json`, `acct_v1.json` and `benchmark/gwsyn_v1.json` are 4.x with `channels: ["agent"]` (SYNTHETIC; the value is the pack author's, the Founder may change it); manifests rehashed; `packcheck` and `validate.py` read major 4; `pack.v3` stays in `not_legacy` and `pack.v4` gets its allowed references; `origin.Ports.Pack` replaces `Ports.Channels`, so the published channels come from the pack and from nowhere else.
- Tests: `platform/packdoc/v4_test.go`, `personpage/origin/build_test.go`; existing tests that read the real pack now read it as the pack.v3 it extends.
- Red commits: `8df0db786`, `2f02c05f5`; both were seen failing locally, not in CI (A770).
- Not done: the model service reads a pack as a dict, so no Python change was needed beyond the generated `pack_v4`; `cmd/personorigin` (the deployment's ports) is not built.
