# Migration order ledger (C1, PLT-02, A2237, A2383)

Date: 2026-12-30 · Owner: C1 (keeps the order) · Status: current as of `origin/main` `0a18483b6`. Written from the open pull requests' own file lists (`git fetch`, the pull request file list), not from memory. SYNTHETIC: no data.

## The rule (A2237, standing order 16 of 30 Dec 2026)
- A merged migration is never edited. A migration's number is taken at merge, strictly above the highest on `main` at that moment. The pull request that merges later renumbers; a renumber needs no re-read (A2220) and only the SQL needs one (A685).
- The check that enforces it is `tools/ci/check_migration_order.py`, on pull requests and on the merge queue: [noema#1977](https://github.com/Noemai-org/noema/pull/1977) merged on 2026-12-30 (merge commit `ed13aa500`). It reads the live base, so a pull request that adds a number at or below main's highest is red until it renumbers.
- Main's highest migration is **0229** (`0229_confirmation_request_signature.sql`). `Migrate` accepts gaps, so a number that nobody holds is not a hole to fill: a number at or below main's highest fails the check of [noema#1977](https://github.com/Noemai-org/noema/pull/1977).

## Who holds which number, in merge order
"On its branch now" is what the pull request's file list shows at the head named. "Number at merge" is the Founder's ledger (standing order 16) for the first six rows, and C1's provisional continuation for the rest: the Founder's order governs and a provisional number is taken only when its predecessors have merged.

| # | Pull request (head) | Migration file (name is the identity) | On its branch now | Number at merge | Renumber needed | Independent read |
|---|---|---|---|---|---|---|
| 1 | [noema#1685](https://github.com/Noemai-org/noema/pull/1685) (`bf77ede17`) | `console_read`, `console_capabilities`, `console_handoffs`, `console_health`, `console_approvals_actions`, `console_dashboard_analytics` | 0230 to 0235 | 0230 to 0235 | no | C1: READY with notes (SQL unchanged at this head since my read) |
| 2 | [noema#1797](https://github.com/Noemai-org/noema/pull/1797) (`608c17314`) | `investigation_shadowed_end`, `signing_outage` | 0236, 0237 | 0236, 0237 | no | C1: READY, 0237 re-read after A2390a |
| 3 | [noema#1957](https://github.com/Noemai-org/noema/pull/1957) (`b5f2d93be`) | `memory_writer_login` | 0238 | 0238 | no | C1: READY |
| 4 | [noema#1837](https://github.com/Noemai-org/noema/pull/1837) (`fdd0505fd`) | `record_proposal_signature_lookup` | 0232 | 0239 | yes, the author | C1: READY |
| 5 | [noema#1908](https://github.com/Noemai-org/noema/pull/1908) (`0f0cbab56`, base `claude/ben-39-p6-routes`, stacked) | `agent_request_nonce` | 0219 | 0240 | yes, the author | C1: READY |
| 6 | [noema#1835](https://github.com/Noemai-org/noema/pull/1835) (`10077aa6a`, base `feat/SEC-21-2-receipts-verdicts`, stacked) | `receipt_digest_signing_form` | 0233 | 0241 ("next") | yes, the author | C1: READY |
| 7 | [noema#2011](https://github.com/Noemai-org/noema/pull/2011) (`0e4ea6394`) | `record_verification_result_id` | 0230 | 0242 (provisional) | yes, C1, after rows 1 to 6 | EL (A2389) |
| 8 | [noema#2008](https://github.com/Noemai-org/noema/pull/2008) (`f26ffdbf4`) | `record_verification_result_voided` | 0239 | 0243 (provisional) | yes, the author (IO) | not recorded here |
| 9 | [noema#2032](https://github.com/Noemai-org/noema/pull/2032) (`2079292e3`, stacked on #1685) | `console_health_verification` | 0240 | 0244 (provisional) | yes, the author | not recorded here |
| 10 | [noema#2040](https://github.com/Noemai-org/noema/pull/2040) (`3e1e97db8`, stacked on #2032) | `console_health_anchor_voided`, `console_action_requirements` | 0241, 0242 | 0245, 0246 (provisional) | yes, the author | not recorded here |
| 11 | [noema#2058](https://github.com/Noemai-org/noema/pull/2058) (`bbf084c58`, stacked) | `held_action` | 0243 | 0247 (provisional) | yes, the author | not recorded here |
| 12 | [noema#2060](https://github.com/Noemai-org/noema/pull/2060) (`b7f480338`, stacked) | `held_release` | 0244 | 0248 (provisional) | yes, the author | not recorded here |

One migration is carried by more than one branch, and that is not a collision: `0239_record_verification_result_voided.sql` (git blob `dd06a8de5`, 18 lines) is the same file in [noema#2008](https://github.com/Noemai-org/noema/pull/2008), [noema#2026](https://github.com/Noemai-org/noema/pull/2026) and [noema#2040](https://github.com/Noemai-org/noema/pull/2040); `0236_investigation_shadowed_end.sql` and `0237_signing_outage.sql` in [noema#2040](https://github.com/Noemai-org/noema/pull/2040) are the same blobs as in [noema#1797](https://github.com/Noemai-org/noema/pull/1797). They merge once, with the pull request that owns them (row 8 and row 2). When a stacked pull request retargets to `main`, its copy drops out of the diff and takes the owner's final number.

## Open collisions (two different files hold one number)
- 0230: [noema#2011](https://github.com/Noemai-org/noema/pull/2011) (`record_verification_result_id`) against [noema#1685](https://github.com/Noemai-org/noema/pull/1685) (`console_read`). Resolved by order: #1685 first, #2011 renumbers.
- 0239: [noema#2008](https://github.com/Noemai-org/noema/pull/2008) (`record_verification_result_voided`) against the Founder's slot for [noema#1837](https://github.com/Noemai-org/noema/pull/1837). Resolved by order: #1837 takes 0239, #2008 renumbers.
- 0240: [noema#2032](https://github.com/Noemai-org/noema/pull/2032) (`console_health_verification`) against the Founder's slot for [noema#1908](https://github.com/Noemai-org/noema/pull/1908). Resolved by order: #1908 takes 0240, #2032 renumbers.
- 0241 and 0242: [noema#2040](https://github.com/Noemai-org/noema/pull/2040) against [noema#1835](https://github.com/Noemai-org/noema/pull/1835) (0241 "next") and [noema#2011](https://github.com/Noemai-org/noema/pull/2011) (0242). Resolved by order.
- 0243 and 0244 on [noema#2058](https://github.com/Noemai-org/noema/pull/2058) and [noema#2060](https://github.com/Noemai-org/noema/pull/2060) collide with rows 7 and 8 above, the same way.
- Not a collision but a trap: [noema#1908](https://github.com/Noemai-org/noema/pull/1908) and [noema#1837](https://github.com/Noemai-org/noema/pull/1837) file numbers (0219, 0232) below main's highest. The check of [noema#1977](https://github.com/Noemai-org/noema/pull/1977) fails them until they renumber, which is the intended behaviour (the check is on `main` now).

## Answer to BO1 about [noema#1987](https://github.com/Noemai-org/noema/pull/1987)
- The ledger has no row for it: [noema#1987](https://github.com/Noemai-org/noema/pull/1987) adds no migration (its five files are `benchmark/release/*` and `status/REL-03.md`), and its base is `main` at `0a18483b6` with the highest migration 0229. No role migration is missing from its base: every role a migration on `main` creates is on `main`. The roles that exist only on open branches (`console_read` from row 1, the `orchestrator_rw`-only function grants of row 2, the memory writer login of row 3) are not used by anything in that pull request.
- The red BO1 saw on head `7c88a9fd7` (`core`, `tests (0)`: `TestECX15TheComparisonCatchesADecisionPathThatObeysMemory`, "STANDIN_DATA_LISTEN and STANDIN_CONTROL_LISTEN must differ") is not a migration fault. It is the same class of fault as the ledger harness race fixed in [noema#1977](https://github.com/Noemai-org/noema/pull/1977): the test picks two ports with `data, control := rcvFreeAddr(t), rcvFreeAddr(t)` (`services/core/cmd/core/us13_source_test.go:49`, `res04_world_test.go:85`, and `runtime, bench := ...` at `rcv06_target_test.go:126`); `rcvFreeAddr` (`rcv06_target_test.go:80`) listens on port 0, closes, and returns the address, so two calls can return the same address, and the stand-in refuses a configuration where the two are equal. The fix is a test fix in `cmd/core` (take the second address while the first listener is still open, or retry on a refused configuration), test first. It is not C1's to build now (standing order: stop building after the audits) and it touches `services/core`: whoever takes it checks `core-frozen-diff` first. BO1's head `dd0a64d07` merges main, and its CI was still running when I read it.

## How this ledger is kept
- C1 updates it when a pull request in the table merges, renumbers, closes or a new one adds a migration. An agent that needs to know its number reads this file and `git fetch origin main`; it asks C1 only if this file and `main` disagree (standing order 16).
- What this file is not: it is not authority for a number. The number is taken at merge, above main's highest.
