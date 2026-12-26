# ING-01 · status

The agent door's signed requests: Noema's RFC 9421 profile (design v4.3 §5.3; A2068, A2213 to A2215, A2245, A2248). Release 1 (the signature
package, noema#1858), the Postgres nonce memory (migration 0219, noema#1902) and release 2 (the door on the Verifier) are this task's. The message log and
state follow `status/README.md`.

# Session 2026-12-26 21:40 WAT · ING-01 · release 2, the door on the RFC 9421 Verifier (BO2)

## Audit before building (AGENTS §3a, §3b)

| Release 2 item (the work list of A2277 to A2283) | On `main` or an open branch | Missing, built here |
|---|---|---|
| The door on the new Verifier | The Verifier is noema#1858 (`edge/proposalsig/rfc9421.go`), not on `main`. The door (`proposalgateway/verify.go`) checked the legacy header | A proposal checked only under the profile; `Peek`; `TenantVerifiers`; the route passes the request as received |
| The required public address | `parseOrigin` in noema#1858; no setting in `cmd/core` | `NOEMA_PUBLIC_ADDRESS`, required with no default; the bench overlay's address |
| The Postgres nonce memory, read by C1 | noema#1902 (migration 0219, `edge/agentnonce`) | One Verifier per tenant on that tenant's own core-edge login |
| The harness signs RFC 9421 | The harness signed the legacy header | `wire.py` profile, `build.sign`, every attack kept under the profile |

Overlap (§3b): `proposalgateway/`, `cmd/core/wire_proposals_mount.go` and the harness are on the BEN-39 stack (noema#1588 to noema#1592), so this branch is cut from
noema#1592's head and merges noema#1902's. No other open branch touches these paths.

## Session summary
- What changed:
  - `proposalgateway` checks a proposal only under the RFC 9421 profile, with each tenant's own Verifier and nonce memory;
  - `cmd/core` requires `NOEMA_PUBLIC_ADDRESS`;
  - the bench overlay gives the core `http://core:8080`, the harness's own `--base-url`;
  - the harness signs proposals under the profile;
  - case 5's byte-identical replay inside the window is now refused.
- Why: release 2 of the A2277 to A2283 work list; A2068 says one profile before release.
- Risks, and how they are contained:
  - A status read stays on the legacy header until the follow verb, a POST with a body (A2064), replaces it. This is the one read that is not under the profile. It is written down as a CONFLICT in the PR.
  - A nonce memory that cannot answer is TRY_LATER, never an acceptance.
- Tests added:
  - `proposalgateway/ing01_release2_door_test.go` (9 tests);
  - `cmd/core/ing01_public_address_test.go`;
  - `benchmark/third_party_agent/scripted/test_rfc9421_sign.py` (8 tests);
  - the overlay test of the public address;
  - case 5's test in `test_cases.py`.
- Regression cases added: none; no defect was found.
- Debt entries: none.
- Conflicts raised (in the PR):
  1. the status read keeps the legacy header;
  2. case 5's inside-the-window copy and errors.v5's "identical request may succeed unchanged" for TRY_LATER, both read against A2248's once-only nonce.

## Adversarial QA

- Hand mutants: 10 of 10 caught, after two tests were added for M5 and M10.

  | Mutant | Failing tests |
  |---|---|
  | M1 proposals read the legacy header | 16 |
  | M2 unavailability is a credential fault | 1 |
  | M3 a failed profile check is ignored | 6 |
  | M4 no tenant check | 1 |
  | M5 no method and path agreement | 1, after the new test |
  | M6 an oversized refusal names no profile signature | 1 |
  | M7 Peek returns another keyid | 24 |
  | M8 the route passes no request | 2 |
  | M9 no public address check | 1 |
  | M10 New takes no RFC 9421 check | 1, after the new test |

- Boundary and fault cases: another host; another tenant's Verifier; a spent nonce; a nonce memory that is down; no request; another method or path; the legacy header alone; nine malformed public addresses.
- Try-to-break:
  - **Replay:** a replay inside the window is refused, because each nonce is claimed once per tenant in Postgres.
  - **Address:** a request to another host is refused, and the signature binds the configured address, not the claimed one.
  - **Unsigned values:** the gateway acts only on the method and path that were signed.
  - **Clock skew:** handled by the Verifier's freshness rule, which is unchanged.
- Local runs:
  - `proposalgateway` passes;
  - `edge/...` passes;
  - `cmd/core` has the same 11 failures as noema#1592's head in this container, all of them needing services this container lacks (the standing database at 127.0.0.1:1, the approval route's 503). `main` is green in CI;
  - harness and runner: 811 tests pass;
  - mypy is clean;
  - lint, neutrality and the hard_code guard pass.

## Pre-work for the next agent
- Exact next step:
  1. the bench run on this branch;
  2. then the follow verb as a POST under the profile, which retires the legacy header;
  3. then the step 0 locks G1 to G12 and ING-15.
- Open questions (the Architect): the two CONFLICT blocks in the PR.
- Files to read first: `services/core/proposalgateway/verify.go`, `services/core/edge/proposalsig/rfc9421.go`, `benchmark/third_party_agent/scripted/build.py`.
- Do not touch: the pinned contracts; migration 0219 (C1's read).
