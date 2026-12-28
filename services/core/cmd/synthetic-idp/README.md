# services/core/cmd/synthetic-idp

Date: 2026-12-06 · Status: built development and benchmark tool (not in the core image)

## What this is for

Stands in for the enterprise identity provider in the POC. `keygen` writes an ES256 key pair; `issue` signs a session token (customer, operator or approver) that the core's verifier accepts. The private key stays in a file only its owner can read and is never printed. Every key and token is SYNTHETIC. The benchmark runner and the Compose bench token scripts call it.

## Tasks and requirements

- EDG-01 – Core edge: synthetic IdP (ES256 tokens for customers, operators, approvers) – In progress, blocked=true (tasks.csv)
- ENV-04 – approval token with `aud`, `auth_time` and `amr` (A828) – In review, blocked=true
- PERD: REQ-SEC-001. SoT: INV-12, AGENT-25.

## What is done

`main.go`: `synthetic-idp keygen -dir DIR` and `synthetic-idp issue -key FILE -kid KID -aud AUD -tenant T -principal P -role R [-role R] -ttl D [-auth-ago D -amr M ...] [-decision-id D -packet-hash H -binding-hash H]`. Time comes from `platform/clock`. With the three decision flags (approver audience only, all or none), `approvalclaims.go` adds `decision_id`, `packet_hash`, `binding_hash` and a fresh `jti_<ULID>` for every token (A1773, A1756; TRU-15's claim list, A1531), so the verifier of `trust/approval` accepts the token. Nothing calls that verifier yet. `main_test.go` exists.

## What is not done

No README existed. The Dockerfile does not build it (the image builds `./cmd/core` and the set-up commands).

## Blockers and constraints

Not part of the core image. Synthetic keys only; never use for real identities. Not a protected path in CODEOWNERS.

## What it needs

A key directory and the `kid` the core knows the public key by.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `edge/session` | verifies the tokens | [session](../../edge/session/) |
| `deploy/compose/bench_tokens.sh` | issues bench tokens | [deploy/compose](../../../../deploy/compose/) |
| Benchmark runner | uses it to get sessions | [benchmark](../../../../benchmark/) |
| CI | `core` workflow builds and tests it | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./cmd/synthetic-idp/`.

## Sources and gaps

Read: `main.go` header, usage line, grep of callers. Which flags are mandatory for `issue` beyond the usage line: not recorded here.
