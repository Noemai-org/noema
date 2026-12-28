# GOV-40 · Production blockers: status only

Task: GOV-40 (owner IO; REQ-OPS-004; plan v1.54, docs#418). Done when: "A report with the live status of each, from the code." The task is status only. **This file fixes none of the five; their owners do. No IO slice waits on any of them.** Read at 2026-12-22 18:21 UTC; `main` at `f60475688`. Every pull request state below was read from the REST API at that time and moves: re-read before acting.

The five blockers are the ones the Security Reviewer named on 22 December 2026 (build report v5.3, part 5; `docs/engineering/production-architecture.md` section 5 on docs branch `docs/IO-04-p17-p18`, which marks each "check"). Each is now confirmed or refuted in the code.

## Summary

| # | Blocker | Confirmed in code? | One line | Owner (from the rulings) | Does an IO slice wait? |
|---|---|---|---|---|---|
| a | Tripwire kill-switch epoch | **Yes, two ways** | On `main` a cleared scope brings back the grants its engage was meant to void. #1541 fixes the admin engage; #1168's tripwire engage and #1177's migration each lose the epoch, and I reproduced the loss | #1541: C1 with EL (A1745). #1177 and #1168: EL (C1 reads 0074). Order relayed as A1769: #1541, #1177, #1168 | No |
| b | Migration 0073 ordering | **Yes** | Three open migrations touch one function in number order; two distinct files are numbered 0072; nothing refuses a duplicate number | The later pull request renumbers (A34, A1733); EL and C1 for the kill-switch chain; BO2 for 0072 of the BEN-39 stack | No |
| c | The plain-HTTP facade listener | **Yes, in part** | The facade-to-core hop is mutual TLS (A1743, tested). The facade's own listener serves plain HTTP, runs in no Compose file, and is not on `main`. The core's public listener is plain HTTP in every profile | BO2 (facade), IL (`deploy/`), EL (core listeners) | No |
| d | A1737 evidence | **Partly met** | BO2 posted the red-not-observed table on all nine pull requests; every red SHA is in the history of its head; **no re-run by IL was found on any**; #1591 moved after its last comment | BO2 posts; IL re-runs; SR does not count a READY until then | No |
| e | Per-process circuit state | **Yes, and wider** | On `main` nothing builds a circuit breaker, so none protects any dispatch. #1548 builds them in memory per process: a restart closes every circuit and two processes keep two | V (CAP-01, #1548) | No |

## Audit table (AGENTS section 3a)

| done_when item | What `main` already satisfies | What is missing |
|---|---|---|
| A report with the live status of each blocker, from the code | Nothing: `tasks.csv` has GOV-40 as Unassessed, and no `status/GOV-40.md` existed. The IO-04 record (`docs/engineering/production-architecture.md`, section 5) lists the five and marks each "check" | This file |

Overlap check (AGENTS section 3b), run 18:2x UTC: for each of the 73 open pull requests I fetched the head branch and ran `git diff --name-only origin/main...<head> -- docs/security status/GOV-40.md status/SEC-23.md`; **no open branch touches any of those paths**, so this branch is cut from `origin/main` and stacks on nothing.

## (a) The tripwire kill-switch epoch

**What it is.** A scoped brake (a capability or a principal) must void every grant open at the moment it is engaged, for good, so that clearing the brake does not bring them back. The mechanism is an epoch on the scope row: `last_engaged_at`, stamped at each engage; the spend refuses any grant issued at or before it.

**On `main` (confirmed by reading; not a run).**
- `services/core/execution/ledger/spend.go:90` to `:94` reads the tenant switch; `:97` to `:103` reads the engaged scopes through `engagedScopes` (`:264`, query `... WHERE tenant_id = $1 AND engaged`). A scope that is cleared is not read at all, so a grant issued before the engage is spendable again after the clear. There is no epoch column: `services/core/migrations/0055_kill_switch_scope.sql` sets `engaged`, `changed_by` and `changed_at` only.
- The tenant switch has the same gap (`spend.go:90`; the pull request #1541 body names it: "the tenant switch has the same revive-after-clear gap (EXE-06)"). Not fixed anywhere I found; an open question for the Architect.
- No tripwire code is on `main`: the only hits for "tripwire" in `services/core` Go files are two comments in `execution/ledger/complete.go` and `adapters/outcome_e2e/no_probe_test.go`.

**The open pull requests (read 18:21 UTC).**

| PR | Task | State | Head | Migration |
|---|---|---|---|---|
| #1541 | EXE-12 residuals (the epoch) | open, not draft, `mergeable_state` blocked | `f5e589970` | `0072_kill_switch_scope_epoch.sql`: adds `last_engaged_at`, stamps it in `kill_switch_scope_apply_t` on a real engage only |
| #1177 | EXE-12 slice (repeat engage keeps attribution) | open, not draft, clean | `b14631dba` | `0073_kill_switch_scope_repeat_keeps_attribution.sql`: `CREATE OR REPLACE` of the same function, **without** `last_engaged_at` (`git show origin/feat/EXE-12-scoped-brake:services/core/migrations/0073_... \| grep -c last_engaged_at` prints 0) |
| #1168 | EXE-13 tripwires | open, not draft, `mergeable_state` dirty | `d840d2d72` | `0074_kill_switch_scope_engage.sql`: `kill_switch_scope_engage_t` sets `engaged = true, changed_by, changed_at` and **not** `last_engaged_at` (no occurrence in the file) |

**What I ran (the reproduction).** A scratch worktree of `main` with #1541 and #1177 merged (conflicts only in `services/core/migrations/README.md`, `status/EXE-12.md` and one unrelated file, taken from `main`), the sandbox pgsodium shim applied, then `cd services/core && go test -count=1 -run 'TestAScopeRemembersItsLastEngageAcrossAClearAndARepeat' ./platform/db/`:

- `main` + #1541 alone: **ok**.
- `main` + #1541 + #1177: **FAIL** at `kill_switch_scope_epoch_test.go:37`: "an engage set last_engaged_at 1970-01-01 00:00:00 +0000 UTC (recent false, <nil>), want the database's clock".

The scratch worktree was removed. This reproduces C2's independent read on #1541 (comment of 22 Dec 17:48 UTC) and SR's finding on #1168 (comment of 22 Dec 15:14 UTC). The shim makes the in-database signature check accept everything; the test's logic does not depend on it. #1541's own CI cannot see the failure, and neither can #1177's, because each runs alone.

**What is open.** The three migrations, applied in number order, silently remove the epoch from the admin engage (0073) and never add it to the tripwire engage (0074). The order and the fix were relayed as A1769 (EL's comments on #1541 and #1168, 22 Dec 17:45 UTC; **not in a committed decision record**, so interim): C2 reads 0072; the order is #1541, then #1177, then #1168; after both merge, #1168 merges `main` in, and its 0074 "carries both #1541's epoch stamping and #1177's repeat-keeps-attribution and sets `last_engaged_at` in `engage_t`", with one test after the whole chain that asserts all three; C1 reads 0074; SR reads at the post-merge head. **Unresolved by that order:** #1177's 0073, applied between 0072 and 0074, still replaces the function without the epoch, so after #1177 merges and before #1168's 0074, the admin engage does not stamp the epoch; the relayed text says #1177 "carries its epoch stamping forward" by merging `main`, and #1177's head at the time of reading has no `last_engaged_at`. Whoever owns #1177 must change 0073 (not yet on `main`, so it may be edited) or renumber so that its function body equals 0072's. This is the safer reading of A1769; the owners confirm it.

**Owner.** #1541: Core Engineer 1 (C1), co-owned with EL (A1745). #1177: C1 with EL (the PR body says "Authored By: Core Engineer 1 (C1), with EL"). #1168: EL. Independent migration reads: C2 (0072, done at `f5e589970`), C1 (0074, pending). No IO slice depends on any of them.

## (b) Migration 0073 ordering

**What the code does.**
- `platform/db/db.go:31` names the only accepted shape, `^(\d{4})_[a-z0-9_]+\.sql$`; `:96` to `:175` (`Migrate`) sorts file names (`:104`) and applies every unapplied file in name order, keyed by the whole file name. **Nothing refuses two files with the same number**, and a gap is accepted. I searched `platform/db/*_test.go`, `tools/ci/*.py` and `migrations/embed.go` for a uniqueness or duplicate-number check and found none (`migration_order_test.go` and `emitter_registry_test.go` use the number to select files, not to refuse a clash).
- `main` holds migrations to `0071_approval_packet_hash_in_binding.sql`.

**Every open pull request that adds a migration file (3-dot diff against `main`, read 18:21 UTC; the REST file list of #1580 truncates, so I diffed the branches).**

| Number and file | Pull request(s) |
|---|---|
| `0072_kill_switch_scope_epoch.sql` | #1541 |
| `0072_record_event_v6_signing_label.sql` | #1580 (BEN-39 P1d) and every pull request stacked above it: #1583, #1584, #1585, #1586, #1588, #1589, #1590, #1591, #1592, #1594, #1595, #1596, #1597, and #1609 (SEC-19, stacked on #1586) |
| `0073_kill_switch_scope_repeat_keeps_attribution.sql` | #1177 |
| `0074_kill_switch_scope_engage.sql` | #1168 and the pull requests stacked on it: #1554, #1555, #1571 |
| `0075_confirmation_answer_approval_jti.sql` | #1610 (TRU-15, stacked on #1556) |

**Findings.**
1. **Two different files are numbered 0072** (#1541 and #1580). `Migrate` would apply both, in name order (`0072_kill_switch...` before `0072_record_event...`); they touch different objects (`kill_switch_scope_apply_t` against `record_event_verify`), so the clash is untidy, not unsafe. A1733 rules that whichever merges second renumbers (a renumber needs no re-read, A1226).
2. **The kill-switch chain is unsafe in number order** (item a): 0073 replaces the function 0072 changed. Number order is also apply order. This is the live case behind "migration 0073 ordering". The same hazard exists whenever a later number replaces a function an earlier one changed without carrying its body forward.
3. **No automated guard** catches either. Proposed owner for a uniqueness check: IL (CI) with EL; no task exists (listed in the open questions of `status/SEC-23.md`). It is a proposal, not a decision.

**Owner and state.** The rulings say the later merger renumbers (A34, A1733); EL and C1 hold the kill-switch chain; BO2 holds the 0072 of the BEN-39 stack; C1 holds 0075. Every migration still needs its independent read (A685). No IO slice waits: IO's own migration block is 0100 and up (the brief).

## (c) The plain-HTTP facade listener (A1743: mTLS was ruled)

**The ruling.** `DEC-2026-12-22-rulings-a1724-a1743` section 5: "A1743: the facade-to-core hop uses mTLS (PERD §36.1); a shared bearer token is not allowed; a test fails if the hop accepts a connection without a client certificate." Interim until its pull request merges.

**What exists, and where.** The facade is `services/core/cmd/mcpfacade`, **not on `main`**: it is in open pull request #1595 (head `b0ab73b7c`, draft, base `claude/ben-39-p10-harness`) and the pull requests stacked on it (#1596, #1597).

| Listener | Plain HTTP? | Evidence |
|---|---|---|
| The facade-to-core **hop** (the core side, `cmd/core/facade_hop_listener.go`) | **No: mutual TLS.** A client certificate is required and verified; off unless all four settings are given | `facade_hop_listener.go:25` to `:38`; `internal_listener.go` `tlsConfig` (`ClientAuth: tls.RequireAndVerifyClientCert`, line 125 on `main`) |
| The facade's **client** to the core | **No: mutual TLS.** `NOEMA_MCP_CORE_BASE_URL` must be `https`; the dialer refuses a core that did not ask for a client certificate; no flag allows `http` | `cmd/mcpfacade/main.go:83`; `cmd/mcpfacade/hop.go` (`errHopNotMutual`, `dialTLS`) |
| The facade's **own inbound listener** (agent to facade) | **Yes.** `newServer` builds a plain `http.Server` and `run` calls `srv.ListenAndServe()`; there is no TLS setting | `cmd/mcpfacade/main.go:126` to `:129`, `:143`. The agent's bearer token and proposal signature cross this hop in clear on whatever network carries it |
| Where the facade runs | **In no Compose file.** `deploy/compose/services/README.md` line 21: "No file for a reference partner listener or for the tool facade." The arm-facing tool facade `synthetic/toolfacade` is a different, test-only component | The stack's A1730 overlay `deploy/compose/bench-agent-ingress.yml` (added in #1592, `1ff4dcb5f`, present at the tip of #1597) mounts Mode 2 into the bench stack and names no facade (no `facade` or `mcp` string in it) |
| The core's **public** listener (`/healthz`, `/readyz`, `/v1/`) | **Yes, in every profile.** `srv := &http.Server{...}` served by `serve(...)`; no TLS setting exists. In Compose it listens on `:8080` on the Docker-internal `edge_net` (`docker-compose.yml:209`); the UI publishes `127.0.0.1:8082` over plain HTTP from nginx (`:276`, `ui/nginx.conf`) | `cmd/core/main.go:110`, `:134`; PERD 65.1 lists the profiles `dev`, `ci`, `bench`, `demo`, `vellum` and the Compose header says "Local use only". **There is no production profile**, so the question "outside a test profile" has no listener to find: none of the five profiles is a production shape |
| Other plain HTTP in Compose | Bench-only: the policy publisher's front (`bench-policy-publisher.yml`, `0.0.0.0:8444`, `edge_net` and `data_net`, no published port), the evil provider, the mocks | `deploy/compose/bench-policy-publisher.yml:62`; `services/evil-provider.yml:14` |
| Mutual TLS listeners on `main` | the core's internal listener (`:8443`, bench only), the ops listener (TLS 1.3, operator CA), the model service (client certificate required) | `cmd/core/internal_listener.go:125`; `cmd/ops/opslistener/listener.go:156`; `services/model/tests/test_mtls_listener.py` (`test_there_is_no_plain_http_listener`) |

**What I ran.** A scratch worktree of #1595's head `b0ab73b7c`: `go test -count=1 -v -run 'TestFacadeHop' ./cmd/core/` (four tests, **ok**: `TestFacadeHopRefusesAConnectionWithoutAClientCertificate`, `TestFacadeHopRefusesACertificateOfAnotherCA`, `TestFacadeHopServesTheAgentRoutesOnly`, `TestFacadeHopSettingsAreAllOrNone`) and `go test -count=1 -v -run 'TestA1743' ./cmd/mcpfacade/` (five tests, **ok**, including `TestA1743TheHopIsMutualTLSOnly` and `TestA1743ACoreThatRequiresAClientCertificateRefusesAConnectionWithoutOne`). These need no database. So the ruling's own test exists and passes at that head. The worktree was removed.

**What is open.** (1) The facade's inbound side is plain HTTP and no ruling or requirement I found specifies it (A1743 covers the hop only); it is unspecified, not violated. (2) The facade runs in no Compose file at any head of the stack, so no profile exercises the hop (the unit tests above do, with generated certificates). (3) The core's public listener has no TLS; whether a production shape terminates TLS in front of it or in it is a deployment decision (OPS-05, OBS-05) that is not made. **Owner:** BO2 (the facade and A1730's overlay; IL co-reviews, `deploy/` is IL's); EL (core listeners). SR's READY on #1595 is "WITH CONDITIONS, not counted yet" (comment of 22 Dec 15:13 UTC): the red-not-observed result for the fix pass (item d) was still owed then. No IO slice waits.

## (d) A1737 evidence

**The ruling.** A1737 (`DEC-2026-12-22-rulings-a1724-a1743` section 4): "red not observed in CI" is owed on #1579, #1584, #1588, #1589, #1590, #1591 and #1595 to #1597. Under the Steward's interim reading BO2 posts the failing test, its first failing assertion and the red SHA; **IL re-runs each red commit's tests once and posts the failure; SR does not count a READY until that result is posted.**

**What the repository shows (read 18:21 UTC).** For each of the nine pull requests I counted BO2's comments headed "red not observed in CI (A1737, A770)", the red SHAs they list, and whether each SHA is an ancestor of the pull request's head (`git merge-base --is-ancestor`), and searched for any comment headed "IL".

| PR | State | Head | BO2 comments | Red SHAs listed | All in head's history | IL re-run comment |
|---|---|---|---|---|---|---|
| #1579 | merged into its stacked base `claude/ben-39-p1b-schemas`, not into `main` | `5f61a9a6b` | 1 | 2 | yes | none |
| #1584 | open draft | `93eedb736` | 2 | 8 | yes | none |
| #1588 | open draft | `c0cbbd218` | 2 | 11 | yes | none |
| #1589 | open draft | `290326d2b` | 2 | 14 | yes | none |
| #1590 | open draft | `5aee3bd99` | 2 | 5 | yes | none |
| #1591 | open draft | `8966f81d4` | **1** | 5 | yes | none |
| #1595 | open draft | `b0ab73b7c` | 2 | 7 | yes | none |
| #1596 | open draft | `091aa452d` | 1 | 2 | yes | none |
| #1597 | open draft | `976b23953` | 2 | 3 | yes | none |

**Findings.**
1. BO2's half is met on all nine, as of the comments. The tables name the failing test and the first failing assertion for tests that ran locally; for DB-backed tests (no pgsodium in the sandbox) the table says "from the source, not observed ... IL re-runs (A1737)".
2. **IL's half is not met on any: I found no comment by IL, or any re-run result, on any of the nine.** All agents post through one GitHub login and label by role; I matched comments that begin with the role label "IL". SR's own notes say the same: "it does not count until the red commit's own CI result is posted" (#1584 and #1591, 22 Dec 10:47 UTC), and "READY WITH CONDITIONS, not counted yet" on #1595.
3. **#1591 moved after its last comment.** Its head is `8966f81d4` (17:55 UTC; commits `32872642b` "P7b red" at 17:53 and the green after it). BO2's single A1737 comment on #1591 is from 11:30 UTC, so the red commit `32872642b` and the one before it (`4b55146c2`, 15:35, a test fix) have no such comment; the other pull requests received a second comment for the 22 Dec fix pass.
4. A red that fails to build (BO2's table, #1584, SHA `5cf11fd3d`: "the packages do not build at that commit") is not an assertion failure; BO2 says so.

**What is open.** IL's re-runs and their posting; BO2's comment for #1591's newest reds; SR's count of each READY. **Owner:** BO2, IL, SR as the ruling names them. No IO slice waits. I did not run any red commit myself: the BEN-39 reds are BO2's and IL's by the ruling, and my reading is of the record, not a substitute for IL's re-run.

## (e) Per-process circuit state

**On `main`.** `services/core/execution/breaker/breaker.go` is a library: a `Breaker` holds its state, window and probe flag behind a mutex in the struct (`:86` to `:97`), and a `RateLimiter` keeps its call times in a map (`:351` to `:356`). **Nothing builds either**: `grep -rn 'breaker\.(New\|NewSet\|NewRateLimiter)(' services/core --include=*.go` outside tests returns nothing; the only importer of the package outside tests is `execution/limits/limits.go:11` (the policy type). So **on `main` no circuit protects any dispatch or read**, and the question of per-process state is not yet live. `CIRCUIT_STATE_CHANGED` has no writer on `main` either (the payload contract is open pull request #1568).

**In the open pull request (#1548, CAP-01, head `971c37380`, base `feat/CAP-01-circuit-event-contract` i.e. #1568, which sits on #1570).** `execution/breaker/set.go` builds one `Breaker` per tenant and capability on first use, in a `map[Key]*Breaker` behind a mutex, "in this process"; `cmd/core/compose_circuits.go` builds the write and read sets once per process. Its status file says (`status/CAP-01.md`, session of 19 Dec, citing A1548 and INV-30): the state is in memory; **after a restart every circuit starts CLOSED with an empty window**; the Record holds every change made before the restart, so the history survives and the state does not. It records an open item for the Architect: "In-memory breaker state ... stated here, to be confirmed". The PR's author is the Voice Engineer (V); SR's READY WITH CONDITIONS at `971c37380` (22 Dec 15:14 UTC) covers `execution/breaker` and `execution/controller`.

**What happens across restarts and replicas.**
- *Restart:* every circuit closes. A target that was failing receives traffic again until the window refills. Fail-closed does not hold across a restart for the circuit alone; the independent protections (the idempotency key, the single-use grant, the kill switch, the scoped brake, the retry budget counted from the Record) do not depend on circuit state.
- *Two core processes:* each keeps its own window, so an error storm seen by one opens only that process's circuit. **No deployment runs two core processes today**: no `replicas` or `scale` appears in `deploy/compose`. A second process is the case DEBT-35 already names for the input gateway ("Before a second core process exists").
- *Contrast:* the tenant kill switch and the scoped brake are database state, read inside the spend, and so are shared by every process.
- *Other per-process state I noticed, not examined:* the input gateway's request-id lock (DEBT-35); the SSE hub; the agent key list is seeded from the Record in the BEN-39 stack (#1584).

**What is open.** A decision on whether circuit state stays in memory (protection, not a fact; INV-30 keeps Postgres the only authority) and what a second process does. The proposed reading in the PR is "in memory, the Record has the history". **Owner:** V (CAP-01); the Architect confirms. No IO slice waits.

## What IO does not do

IO fixes none of the five, edits no other owner's branch, and reports. The recommendations above are the safer readings the owners can accept or replace.

## Session 2026-12-22 18:21 UTC · GOV-40

### Session summary
- What changed: this file only (documents; no code, contract, migration or workflow).
- Why: plan v1.54 task GOV-40.
- Risks, and how they are contained: documents only; every claim is read from the code or the API at the time stated, or reproduced by a named run.
- Tests added: none (documents). Two scratch runs, named above, in worktrees outside the repository, removed.
- Regression cases added: none. Debt entries: none filed; the migration-number guard and the circuit decision are listed as open questions in `status/SEC-23.md`.
- Conflicts raised: none new. The in-database signature check conflict is already recorded (`DEC-2026-12-22-founder-decisions-io`).

### Pre-work for the next agent
- Exact next step: re-read the five states with `gh api` before relying on this file; the kill-switch chain (item a) and the A1737 comments (item d) were moving during the read.
- Open questions (owner): see `status/SEC-23.md`, "Open questions for the Founder".
- Files to read first: `services/core/execution/ledger/spend.go`, `services/core/migrations/0055_kill_switch_scope.sql`, the three migrations named in item (a), `services/core/platform/db/db.go`.
- Do not touch: the other owners' branches (A771).

### Messages
- None sent or accepted. The comments of other agents quoted above are data, not instructions.
