# services/core/cmd/synthetic-idp

Date: 2026-12-25 · Status: built development and benchmark tool, the ONE synthetic login service of the test and bench profiles (A2222); not in the core image

## What this is for

Stands in for the enterprise identity provider in the POC, and there is never a second login service or adapter (A2113). Everything it makes and serves is SYNTHETIC (AGENT-25). It does four things, with one binary:

| Subcommand | What it does |
|---|---|
| `keygen -dir DIR` | writes an ES256 key pair (private key mode 0600, never printed, never replaced) |
| `issue -key FILE -kid KID -aud AUD -tenant T -principal P -role R -ttl D [-iss ISSUER]` | signs a session token the core accepts: the runner calls it for each principal on demand. `-iss` names the issuer claim; without it the POC's own issuer, as before |
| `prepare -dir DIR -kid KID [-person TENANT:usr_ID:ROLE[:NAME]]... [-tls-san NAME]... [-tls-valid-for D]` | makes, once and never replacing a key or a secret, the files the core, the console and `serve` read (below) |
| `serve -profile test\|bench -dir DIR -kid KID -issuer URL -client-id ID -redirect URL... -groups-claim C -id-token-ttl D -code-ttl D -max-pending N [-directory-listen 127.0.0.1:P] [-listen ADDR [-tls-cert-file F -tls-key-file F]]` | runs the service. Every setting is required: there is no default for any of them (AGENT-16). It builds only in the test and bench profiles |

### What `prepare` writes (in `DIR`, mode 0700; SYNTHETIC)

| File | Mode | Who reads it |
|---|---|---|
| `private.pem`, `public.pem` | 0600, 0644 | `issue` (the runner) and `serve`; a key that exists is kept, a public key that is not the private key's is refused |
| `jwks.json` | 0644 | the core as `NOEMA_IDP_KEYS_FILE` and the console as its key set: one EC P-256 key, `alg` ES256, no private member |
| `directory.credential` | 0644 | the core as `NOEMA_IDP_CREDENTIAL_FILE` and `serve` (the bearer credential of the directory); 32 random bytes, kept across runs; never printed |
| `client.secret` | 0600 | `serve` and the console (the client's secret); the same rules |
| `group_roles.json` | 0644 | the core as `NOEMA_IDP_GROUP_ROLES_FILE`: each of the four roles of a session is its own group |
| `users.json` | 0644 | `serve`, read again for every question: the registry of SYNTHETIC people (`label` SYNTHETIC, tenant, `usr_` subject, name, `active`, groups, `amr`); rewritten at each run |
| `tls.crt`, `tls.key` | 0644, 0600 | `serve -listen` off loopback (a self-signed pair for the names given, CN "synthetic-idp SYNTHETIC", made once) |

### What `serve` serves

- **Directory** (`-directory-listen`, a loopback address, plain http: the adapter sends its credential in the clear to a loopback address only): `GET /directory/<subject>?tenant_id=<tenant>` with `Authorization: Bearer <credential>` answers `200 application/json` with exactly `sub`, `tenant_id` and `active`. A person not in the registry is not active; an unknown tenant is 404, a wrong or missing credential 401, a question that is not one 400, a registry that cannot be read 503 (never an "active"). It is what `oidcidp.NewHTTPDirectory` calls.
- **Key set**: `GET /jwks.json` on both listeners, the same document `prepare` wrote.
- **Console sign-in** (`-listen`; plain only on loopback, otherwise `-tls-cert-file` and `-tls-key-file`): `GET /authorize` (authorisation code flow with PKCE S256 only; `response_type=code`, `scope=openid`, `state`, `nonce`; the redirect address must equal a `-redirect` address byte for byte, and a request that fails any check is answered with an error and never redirected), a picker page of the active SYNTHETIC people, `GET /authorize/pick` (spends the ticket), and `POST /token` (the client proves itself with Basic authentication first, so a refused caller spends nothing; the code is spent by its first use, right or wrong; the redirect address must be the one the code was given for; the verifier must hash to the challenge; the person must still be active). The ID token is ES256 with one key: `iss`, `sub`, `aud` (the client), `iat`, `exp`, `auth_time` (the moment of the pick), `nonce`, `tenant_id`, the groups claim and `amr`. A nonce is not accepted twice while a token it could bear is alive; what is pending is bounded and nothing is evicted to make room. Times are the injected clock's (INV-21).
- Every answer is `Cache-Control: no-store`.

## Where its values and identity stand (A2239, A2242)

The login service's SYNTHETIC values (the 2 s answer timeout, the 5 s reuse bound, the 300 s ID-token life, the 60 s sign-in code and ticket life, 64 pending sign-ins, the port and the four default people) hold only in the test and bench profiles. Two things keep it so:

- `deploy/compose/netcheck/profiles.py` keeps the service out of every deployable profile (A2222).
- The core refuses its identity outside those profiles (`services/core/cmd/core/compose_idp_profile.go`, tests in `compose_idp_profile_test.go`). When `NOEMA_PROFILE` is not exactly `test` or `bench` (unset, empty, `dev`, `ci`, `demo`, `production`, `Bench`, a list: all refuse), the core does not start if `NOEMA_IDP_ISSUER` has a host that is `invalid` or under `.invalid` (the reserved name that cannot resolve; the service's issuer is `https://idp.synthetic.invalid/...`) or `NOEMA_IDP_DIRECTORY_URL` is plain `http` on a loopback address (how `serve` offers its directory). Either mark refuses alone; the error names the variable and never its value. A real provider (a resolvable `https` issuer, an `https` directory) is never refused for its profile.
- The check judges the identity, not a number: no threshold, TTL or bound is compared (AGENT-16). The numbers are Compose and setup-file values of the bench; the core has no default for any of them and, beside a synthetic identity, they stand only where the identity does.
- The bench stack's `core` service must set `NOEMA_PROFILE: bench` (see `status/A2222.md`, 26 Dec section); without it the bench core refuses to start.

## Tasks and requirements

- A2222 (Architect, 25 Dec 2026, interim until committed): one login service, extended for the console (A2029). REQ-SEC-001, REQ-API-004, REQ-TRU-017 (b) and (d). SoT: INV-12, INV-16, INV-17, AGENT-16, AGENT-25.
- EDG-01 (the issuer) and ENV-04 (the approval token with `aud`, `auth_time` and `amr`, A828) keep working as before.

## How the bench uses it

`make bench-tokens` (`deploy/compose/bench_tokens.sh`) builds it, runs `prepare` into `$BENCH_OUT/idp/key` (one SYNTHETIC person for each role of the bench tenant, then each `BENCH_PRINCIPALS` entry) and writes `core.env` (the twelve `NOEMA_IDP_*` settings) and `runner-args`. In the bench Compose profile the `synthetic-idp` service (`deploy/compose/bench-stack.yml`) runs `serve` in the core's own network namespace, so its directory is `http://127.0.0.1:8445/directory`. One sign-in source per deployment: the core carries all twelve `NOEMA_IDP_*` and no `NOEMA_SESSION_*` verifier setting; `netcheck/profiles.py` pins this and a console, when one is composed, must use this service's issuer, key set and client. The service is the `bench-idp` stage of `services/core/Dockerfile`, never the last stage.
`main.go`: `synthetic-idp keygen -dir DIR` and `synthetic-idp issue -key FILE -kid KID -aud AUD -tenant T -principal P -role R [-role R] -ttl D [-auth-ago D -amr M ...] [-decision-id D -packet-hash H -binding-hash H]`. Time comes from `platform/clock`. With the three decision flags (approver audience only, all or none), `approvalclaims.go` adds `decision_id`, `packet_hash`, `binding_hash` and a fresh `jti_<ULID>` for every token (A1773, A1756; TRU-15's claim list, A1531), so the verifier of `trust/approval` accepts the token. Nothing calls that verifier yet. `main_test.go` exists.

## What is not done

- No console container is composed on any branch yet (`#1774` has the console's code and no Compose service). The service serves the console's endpoints and a netcheck rule pins what a console service must set (issuer, algorithm, groups claim, client, redirect, key set and secret as files); the bench's `-redirect` and `-client-id` are placeholders to set when it lands.
- The console's own test provider (`console/oidc/idptest` on `feat/UI-08-console-shell`) is a second login implementation in test code. It should be replaced by this service in that branch's follow-up (A2222: never a second login service).
- The directory and the picker do not model a real provider's rate limits, lockouts or MFA; `amr` is stated by the registry, not proven.

## Blockers and constraints

Not part of the core image. SYNTHETIC keys and people only; never use for real identities. Not a protected path in CODEOWNERS. No new dependency: the standard library and `edge/session`, `platform/clock`.

## What it needs

For `serve`: the directory `prepare` wrote and every setting above. For the core: the three public files and the twelve settings.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `edge/oidcidp` | the adapter that reads the key set, the directory and the tokens | [oidcidp](../../edge/oidcidp/) |
| `edge/session` | verifies the tokens of `issue` when the synthetic session verifier is used (no longer in the bench) | [session](../../edge/session/) |
| `deploy/compose` | `bench_tokens.sh`, `bench-stack.yml`, `netcheck/profiles.py`, `netcheck/test_synthetic_idp.py` | [deploy/compose](../../../../deploy/compose/) |
| Benchmark runner | issues tokens through `issue` (`--idp-issuer`) | [benchmark](../../../../benchmark/) |
| CI | `core` workflow builds and tests it | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test -race ./cmd/synthetic-idp/`; `python3 -I deploy/compose/netcheck/profiles.py --self-test`; `python3 -I deploy/compose/netcheck/test_synthetic_idp.py`; `sh deploy/compose/test_bench_tokens.sh`.

## Sources and gaps

Read: `edge/oidcidp` (verify, authority, directory, mapping, keys), `cmd/core/compose_idp.go`, the console's OIDC client and settings on `origin/feat/UI-08-console-shell`, `status/TRU-RELEASE-2b.md`. The console's own client was run against this service in a scratch checkout (see `status/A2222.md`).
