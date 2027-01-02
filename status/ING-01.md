
# Session 2027-01-01 (locks, tier 1: G2) · ING-01 (BO2)

## Session summary
- What changed: `services/core/execution/ledger/g2_lock_test.go`, four tests for G2 (no change is sent without a valid, unexpired, unused grant for exactly that change). No production code changed.
- Ladder, per design v4.3 §19: (1) the locks are named: the spend's unique constraints, the committed idempotency record, the stored receipt, the Record's GRANT_SPENT event, the window check (`controller.go` E2), the params binding (`boundParams`, `planStillBound`). (1a) Correction (SR2, 2 Jan 2027): the lock that holds when every lock in that list is off is the grant's own status. `spend()` reads `decision_grant.status` and returns a replay for any status other than ISSUED (`services/core/execution/ledger/spend.go:104-106`, `if status != statusIssued`). The Record's GRANT_SPENT event is the evidence of the spend, not the lock that stops the second write; the ladder test now names and asserts the status. (2) Each is taken off in the test itself (`TestG2WithEachEarlierLockOffTheNextLockStopsTheSecondWrite` drops the constraints, deletes the idempotency record, the receipt and the spend row, one after the other) and the target's own log (`w.target.count()`) is read after each step: it stays at one write. (3) Hand mutants run against the tests, each seen failing: window check off (`TestG2AGrantPastItsWindowIsNeverSentAndTheTargetsLogIsEmpty` fails), replay answer off (`TestG2ASecondExecute…` and the ladder test fail), both params-hash checks off (`TestG2AGrantForAnotherChangeIsNeverSent` fails, a receipt is issued). A mutant of only one params check passes, because the two checks overlap; both were mutated together.
- The red was observed in a local run against a local PostgreSQL (not in CI); the CI record (red commit, then green) is not yet made, so G2 stays TARGET (design §19 rule 6). These tests pass on an unchanged main, so there is no red commit to push; the mutants are the red.
- Risks: none to production (test-only). The ladder test disables triggers as the test admin on a throwaway database, never on a shared one.
- Tests added: REQ-EXE-001, REQ-EXE-002, INV-03, INV-17.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: name these four tests in `benchmark/third_party_agent/scripted/guarantees.json` `lock_tests` for G2 once #1908 merges (the register is on that branch); the tests already named there stay.
- Do not touch: `integ/gw1`.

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

# Session 2026-12-28 · ING-01 · IO: SR's and C1's blocking findings on noema#1908

## Session summary
- C1 condition 1 and SR blocker 1 (this branch held an older `0219_agent_request_nonce.sql` with the INSERT policy only, which refuses every claim on a database the non-superuser migration login migrated): the file is now byte-identical to #1902's head (sha256 `9695090c5be7`, the file C1 read), and #1902's `agent_request_nonce_test.go` (with `TestTheEdgeClaimsOnADatabaseTheNonSuperuserMigrationLoginMigrated`) and `agent_request_nonce_owner_test.go` came with it. A `git merge` of #1902's branch was tried first and aborted: #1902's line is cut from `main` and this branch from #1592, so the merge drags in `main`'s removal of the case system (mock-case files, the generator, the oracle client) and conflicts in the `Makefile`; that is a merge of `main`, not of #1902, and belongs to the owner when #1592 moves. The three files were taken from #1902's head by path instead; when #1902 merges first, they merge as identical content.
- The legacy header's nonce bound (SR on #1858, A2248): the status read still uses the legacy header, so this branch takes #1858's change: `proposalsig/header.go` reads 22 to 128 characters; `header_nonce_bound_test.go` and the `sig_test.go` nonces come from #1858 (red and green there: `2f3f884fd`, `dca2e00b4`); `proposalgateway/gateway_test.go` line 242 and the harness mirror `wire.py` follow (the status-read tests used a 19-character nonce and failed at the new bound until lengthened; no assertion was changed).
- Tests run here: `go vet`, `gofmt -l`, `go test ./edge/proposalsig ./proposalgateway ./edge/agentnonce` and `python3 -m unittest discover -s benchmark/third_party_agent/scripted -t .` (162 tests) pass; `agent_request_nonce_owner_test.go` was run on #1902.
- Not fixable by IO: SR blocker 2, the two open CONFLICT blocks (A2068 status read vs the profile; A2248 replay vs case 5) name the Architect; no ruling on either is on docs `main`. C1's second condition (debt register entry for the retention sweep, with an owner and a task ID) is a `docs`-repository entry. The renumber of 0219 (also claimed by #1881 and #1882) happens when the first of them merges (A2304); this file's number is unchanged here.
- Debt entries: none. Conflicts raised: none new.

## Bundle "Agent door" folded into #1908 (28 Dec 2026, BO2)
- **What:** the Founder's order folds the family into one PR with merge commits (no rebase, no squash; A941: every base PR was open). `feat/ING-01-release-2-door` now contains the branches of #1855, #1862, #1857, #1858, #1859, #1860, #1864, #1776, #1902 and #1924, and #1588's folded BEN-39 bundle as its base. Each head is an ancestor (`git merge-base --is-ancestor`).
- **A real conflict, resolved by meaning:** merging #1588's branch into the door conflicted in `proposalgateway` (`verify.go`, `http.go`, `gateway_test.go`, `a2052_door_test.go`) and `wire_proposals_mount.go`. The door's RFC 9421 `Inbound{Request,...}` and `requests.Verify` are kept; the BEN-39 side's `Journal.Limits`, the agent-edge limits constant, `bodyFault`/`bodyNamesIdentity` and the Status correlation argument are kept; `checkSignature` keeps the profile path for a proposal and the legacy header for a status read. `go vet ./...` clean. The gateway package's database tests could not run here (no pgsodium; they time out as on main); CI is their evidence.
- **Attack pass (what I tried):** every folded head contained in HEAD; vet, gofmt, lint, neutrality and INV-14 guards, `make codegen-check`; a profile-signed proposal still refused when `in.Request` is nil or its method/path differ from the inbound's (that check is in `signatureOf`, kept); a status read still goes through the legacy header; the limits remain required (no default). Not run here: DB tests, the benchmark stack, the hostile run.
- **Not read line by line:** the Python harness (`benchmark/`). SR re-reads the trust/grants change from #1776 (it is a prerequisite and inert).

## #1908 after #1588's repair (29 Dec 2026, BO2)
- **Merged** #1588's new head (the CI repair and the A2399 limits mount) and the remote of this branch; two conflicts (`bench-agent-ingress.yml`, `wire_proposals_compose_test.go`) kept both sides: the door's `NOEMA_PUBLIC_ADDRESS` and #1588's `NOEMA_AGENT_EDGE_LIMITS_FILE`. `go vet ./...`, gofmt, and the overlay tests pass.
- **Migration number:** the file is still `0219_agent_request_nonce.sql`. In the Founder's merge order (A2383) it is 0240. It renumbers at merge, in merge order, by the Steward's ledger; I leave the file as C1 read it, so its checksum is unchanged, and this note is the comment.
- **The nonce width is intended.** On the status-read path the legacy header's nonce went from 16 to 64 base64url characters to 22 to 128. SR asked for it on #1858 because `headerRe` and `nonceRe` were two parsers with two bounds; A2248 sets the contract's format (22 to 128, at least 128 bits). `header_nonce_bound_test.go` holds both parsers to one bound. It is a tightening at the low end (a 16 to 21 character nonce on a status read is now refused) and a widening at the high end; the harness's nonces are 22 characters or more.
- **Not run here:** the database tests (no pgsodium), the stack, the hostile run.

## Session 2026-12-31 · BO2 · retarget to main, migration renumbered (order of 31 Dec 2026, item 1)
- [noema#1588](https://github.com/Noemai-org/noema/pull/1588) and [noema#1837](https://github.com/Noemai-org/noema/pull/1837) merged; this PR is retargeted to `main`, and main is merged in (no rebase). Conflicts: `contracts/INVENTORY.md` (both sides kept), the two generated registries (regenerated, `make codegen-check` OK).
- Migration: `0219_agent_request_nonce.sql` is now `0240_agent_request_nonce.sql` (a rename, no SQL change; the Founder's merge order, A2383; main's highest file is 0235; 0236 to 0239 are other PRs' in the ledger). Comments naming the number are updated. If another migration merges first, it renumbers again at merge (A2237).

## Session 2026-12-31 · BO2 · the Release 2 lock and G1's lock (A2463; design v4.3 §19, §24 step 0)
- The Release 2 lock is the door's profile-only check (`ing01_release2_door_test.go`, already here: the legacy header no longer admits a proposal; replay, another host, no verifier and an unanswering nonce memory are refused). G1's lock is the same door plus the key list, the key-to-session binding and the delegation.
- New: `proposalgateway/g1_lock_test.go`, three tests. (1) Six attacks, each stopped by a named lock, recorded under the kind that names it, with the Record-first receipt, the admission and the run all empty (test rule 1). (2) With the signature lock disabled at the composition, five attacks are stopped by a second named lock (rule 3). (3) A forged signature over a clean body has NO second lock: with the signature lock off it is admitted, only ever as the session's own principal, tenant and agent. That is the exposure, stated in a test: the signature is the sole lock for that attack.
- Red: these tests attack locks that already exist, so they passed on first run; the seen-failing evidence is four hand mutants of `verify.go`, each caught (principal check removed; key-agent binding removed; signature check removed; key-list miss ignored), the file restored after each. The register test that names lock tests was seen failing first (red commit before the `guarantees.json` change).
- G1 stays TARGET: no CI run has been seen to fail then pass (§19). Not done: G2 to G12 (G3, G10 and G11 have no built lock yet, per the register), and the hostile run on the real stack.
- 31 Dec 2026: CI at `f1e6641a9` failed `tests (1)` on two rows of `TestEveryCredentialFaultAfterTheSessionIsRecordedByItsKind`, both written for the legacy header: "two signature headers" duplicated the legacy header (a proposal under the profile ignores it, so nothing was refused), and "a signature for another route" changed only `Inbound.Path` (the profile now refuses a path that is not the request's own before any signature is read, so the event carried no signature). Both rows now attack the profile: a duplicated `Signature` header, and a request delivered to the route it was not signed for. Each still asserts the same refusal, the same kind and an empty Record-first receipt; no assertion was weakened.

## Session 2027-01-01 · the register names the existing locks of G2, G4 and G6 (BO2)
- `guarantees.json` now lists `lock_tests` for G2 (`ledger_test.go`: a hundred concurrent executes dispatch once; a grant that expires between E2 and the commitment is never spent; a grant one tick before expiry is spent), G4 (`TestStatedReasoningNeverReachesTheIntent`) and G6 (`TestConcurrentGovernedSpendsOfOneSlotSpendExactlyOneGrant`). The register test checks each named test exists; all three guarantees stay TARGET.
- What this is not: a lock-off ladder (design §19 rule 3) or a read of the target's log (rule 1). Those tests for G2, G5 to G8, G9 and G12 are not written; they are DB-backed and CI is their only evidence. G3, G10 and G11 have no built lock (ING-16, ING-17, ING-20).
- Cases 10, 14 and 15 already run in `bench-gw1-stack.yml` (`--case 10 ... --case 15`, A2173, A2180); nothing was added for them here, and I do not touch that stack.
