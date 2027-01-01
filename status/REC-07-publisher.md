# REC-07: the running publisher in `deploy/` (gap 2) and SEC-16 (gap 3): audit and the two stops

## State
Audit only. Nothing is built for these two gaps: each needs a decision or a secret that is not mine (AGENTS section 14). Written on the branch of https://github.com/Noemai-org/noema/pull/2005 so the next reader finds it next to the run-boundary slice.

## Session 2026-12-29 · C2 · REC-07 (Founder's standing rule A2381)

### Gap 2: a running publisher in `deploy/`
| What a running publisher needs | What the repository has (read on the bundle head, https://github.com/Noemai-org/noema/pull/1975) | Missing |
|---|---|---|
| The command in an image | `services/core/Dockerfile` builds `cmd/core ... cmd/memoryrecorder`; `cmd/record-anchor` is not in the list | one more `./cmd/record-anchor` in the build line |
| Its settings (no defaults, AGENT-16) | `cmd/record-anchor/README.md`: DSN file, writer file, limits file (`packs/fintech/limits/anchor_limits.json` exists), pack id, run timeout | a service that mounts them |
| A database login that may read the Record and write nothing | `noema_verify` (member of `record_verify`) in `deploy/compose/postgres/init.sh` | its password as a mounted secret of the service |
| A route to the store | the store client reaches AWS S3 only (`record/anchor/s3.go`: the endpoint is derived from the region; `newS3At` is not exported) | **a route out of the stack** |
| The store's values | none restored | **SEC-16, a Founder action** (below) |

**Why I stopped.** The publisher must reach the write-once store, which is outside the stack. `deploy/compose/netcheck/profiles.py` (rule 5) allows exactly three non-internal networks: `provider_egress`, `ui_publish_net` and `tushe_egress`; PERD section 65.1 lists the networks, and `provider_egress` is the model service's one route out, so putting the publisher on it would break INV-29's separation. A new egress network, or another place to run the publisher, changes a boundary of PERD section 65.1 and the static topology check, which no task card of mine allows. A service on `data_net` alone starts, cannot reach the store, and would only ever report a missed anchor.

**Options for the Architect (my recommendation first):**
1. Run the publisher as a scheduled job in the `anchor-store` Environment (the place that already holds the six `ANCHOR_*` values and runs `anchor-aws.yml`), against the production-like database the job can reach; no change to the Compose topology. Needs a `.github` workflow (SR and a founder).
2. Add a seventh Compose network `anchor_egress` for the publisher alone, with the rule in `profiles.py` and PERD section 65.1 amended in the same pull request (a decision record). More moving parts in the stack the benchmark runs on.
3. Keep the publisher out of Compose and out of CI until the real store exists, and let every run say NOT_CONFIGURED (what https://github.com/Noemai-org/noema/pull/2005 does today).

CONFLICT DETECTED (PERD 65.1 against REQ-AUD-007 "anchored on a schedule"): affected IDs REQ-AUD-007, PERD 65.1, INV-29; evidence above; blast radius: Compose topology, `profiles.py`, the egress of the stack; decision required: which of the three options.

### Gap 3: SEC-16
`tasks.csv` SEC-16 ("N8 · Anchoring confirmed running", owner SR): "a Founder restores the six `ANCHOR_*` values in the `anchor-store` Environment and the weekly check on the real bucket is read green"; A825 repeats that until a Founder restores them SEC-16 cannot pass. That is a secret and a Founder action, so I build nothing for it and invent no value (AGENTS section 14: a secret). The status stays "unknown, not pass".

## Pre-work for the next agent
- Exact next step: the Architect picks an option for gap 2; if option 1, a `.github` workflow whose first step runs `record-anchor publish-once` and whose second runs `record-anchor verify`, test first.
- Do not touch: `deploy/compose/netcheck/profiles.py` without the decision.

# Session 2026-12-30 · C2 · hand-over to BO2 (standing orders of 30 Dec: C2 is not building)

## Session summary
- What changed: nothing built. This section is the hand-over. The owner of https://github.com/Noemai-org/noema/pull/2005 stays C2 for this one edit (A771); BO2 is named co-author in the PR body and takes over the anchor publisher and SEC-16 (order F of 30 Dec).
- State of https://github.com/Noemai-org/noema/pull/2005 at head `9d4f63da3` (read 30 Dec): 46 checks success, 1 skipped, `core` queued (unread), `pr-base-guard` failure (expected: stacked on https://github.com/Noemai-org/noema/pull/1975, red until the retarget to `main`). Not green: `core` is unread.
- https://github.com/Noemai-org/noema/pull/1993 (proof wiring) is superseded by the bundle (https://github.com/Noemai-org/noema/pull/1975, commit `148c91f82`); it still reads open on GitHub at head `90f5b357c`. The order says it stays closed; I did not close it. Its red checks were not mine to fix.
- Tests added (REQ-AUD-007): `benchmark/runner/test_record_anchor.py` (13), `record/anchor/publisher_test.go` (6 Boundary tests), `cmd/record-anchor/job_test.go` (5). Hand mutants caught: 8 (4 Go, 4 runner).

## Open decisions, stated
1. **The publisher's place (resolved by the order of 30 Dec, F):** a scheduled job in the `anchor-store` Environment, one `.github` workflow (Tier 1, SR), no new network path from `deploy/`. My earlier option 1 in this file. Nothing about `deploy/compose/netcheck/profiles.py` changes. The earlier CONFLICT block above is closed by that order, once it is committed (AGENTS section 2.3).
2. **SEC-16 needs the Founder:** a Founder restores the six `ANCHOR_*` values in the `anchor-store` Environment; then the weekly `anchor-aws` check on the real bucket is read green at a named run ID. Until then the real store is UNKNOWN, not pass. Build against fields and test with injected values; never invent a value.

## Pre-work for BO2
- Exact next step: a `.github` workflow whose first step runs `record-anchor publish-once` and whose second runs `record-anchor verify`, with the six `ANCHOR_*` values read from the Environment and the run's settings (DSN file, writer file, limits file `packs/fintech/limits/anchor_limits.json`, pack id, run timeout) given with no defaults. Test first.
- The run-boundary slice (`publish-boundary <run-id>` and the runner flags `--record-anchor-command`, `--record-anchor-timeout-s`) is in https://github.com/Noemai-org/noema/pull/2005; the publisher job can call the same command.
- Decisions of mine that the Architect has not confirmed: a start anchor that is not stored stops the run (exit 3); an end anchor that is not stored turns exit 0 into exit 1; no command given = `NOT_CONFIGURED`, never ANCHORED.
- Files to read first: `services/core/cmd/record-anchor/README.md`, `record/anchor/publisher.go`, `benchmark/runner/record_anchor.py`, `status/REC-07-run-boundary.md`.
- Do not touch: `deploy/compose/netcheck/profiles.py`; the bundle's files outside this PR's list.
- Known not mine: `benchmark/suites/test_body_limit.py` mypy errors (BEN-40, bundle).

# Session 2026-12-30 · BO2 · the anchor publisher workflow (order F of 30 Dec 2026)

## Audit (AGENTS 3a, 3b)
| done_when item | What `main` and this branch satisfy | Missing before this session |
|---|---|---|
| a command that anchors, verifies and reports | `services/core/cmd/record-anchor` (`publish-once`, `verify`, `status`, `publish-boundary`), `job_test.go` | nothing |
| something runs it on a schedule | none | a scheduled job; the place was open (CONFLICT block above, PERD 65.1 against REQ-AUD-007) |
| overlap | no open PR touches `.github/workflows/anchor-publisher.yml`; `deploy/compose/netcheck/profiles.py` untouched | none |

## Session summary
- What changed: `.github/workflows/anchor-publisher.yml` (Tier 1, SR) and `tools/ci/test_anchor_publisher_workflow.py` (14 tests). Red commit `537973a1e` (workflow absent: 9 failures, 1 error), green is the next commit.
- Why: the order of 30 Dec 2026, F: a scheduled job in the `anchor-store` Environment, one `.github` workflow, no new network path from `deploy/`. This closes the CONFLICT block above once the order is committed (AGENTS 2.3); until then the safer reading holds (nothing in `deploy/` changes).
- The job runs only from `main` in the Environment (the Founder is its required reviewer): it refuses a missing field first (exit 2, names the field, never a value), builds `record-anchor` outside the tree, writes the settings files under `umask 077`, then `publish-once`, `verify`, `status`. Every field is the Environment's; none is written here and none has a default (AGENT-16).
- The cron is minute 23 of every hour; the test ties "hourly" to the pack's `anchor_publisher.interval_s` (3600, SYNTHETIC, the Founder's value). A change of one without the other fails the test.
- SEC-16 is NOT satisfied: no real store value exists, so no real anchor has been published and the weekly `anchor-aws` check on the real bucket has not been read at a run ID. Needs the Founder: restore the six `ANCHOR_*` values (`ANCHOR_BUCKET`, `ANCHOR_REGION`, the writer key ID and secret, the verifier key ID and secret) in the `anchor-store` Environment, and set the five run fields this workflow reads (`ANCHOR_RECORD_DSN`, `ANCHOR_RESULT_DSN`, `ANCHOR_PACK_ID`, `ANCHOR_RUN_TIMEOUT_S`, `ANCHOR_CURRENCY_TOLERANCE_S`). Until then the first run exits 2 and the store reads UNKNOWN, not pass.
- Risks: a Tier 1 `.github` path (SR reads); the job holds database logins, so they are file-mounted privately, never echoed, never an artifact, and the workflow token reads contents only.
- Tests added (REQ-AUD-007, REQ-AUD-005, REQ-OPS-003; INV-11): the shape test reads the parsed workflow: triggers, main-only, Environment, token, pinned actions, the guard before any build or write, no default, order, no hidden failure, private files, no artifact, build outside the tree, no overlap, no `deploy/` path.
- Hand mutants: see the QA section below.
- Debt: none. Conflicts raised: none new.

## Pre-work for the next agent
- Exact next step: after the Founder sets the fields, dispatch the workflow by hand once from `main` and read its run ID; then read the weekly `anchor-aws` run. Nothing in the run-boundary slice depends on it.
- Do not touch: `deploy/compose/netcheck/profiles.py`.

## Moved from noema#1993 (31 Dec 2026, BO2; ruling 10 and carry-over 1)
- [noema#1993](https://github.com/Noemai-org/noema/pull/1993) is closed in favour of this PR. Of its three files, `services/core/record/verify/signatures_test.go` and `status/REC-07-writer-identity.md` are byte-identical on this branch already (read with a diff, empty). The third, `status/REC-07-proof-wiring.md` (C2's audit and QA of the tenth fault's wiring), was in no other PR and is added here unchanged. Its `tools/ci` and workflow edits are already in the bundle ([noema#1975](https://github.com/Noemai-org/noema/pull/1975): `wrong_writer_identity_accepted` is in `FAULTS`, `UNPROVED` is empty, the workflow runs it) and the bundle carries the same test under another name, so nothing else moves.
- 31 Dec 2026: CI at `1be7352eb` failed `checks` (`secret-refs`): the workflow's two database secrets, `ANCHOR_RECORD_DSN` and `ANCHOR_RESULT_DSN`, were not listed in `.env.example`. Both are now listed (names only, no value). The `added-file-size` lines in the same log are a checker's own negative tests, not a finding.

## Session 2027-01-01 · published >= 1, verify before publish (BO2)
- Founder order of 31 Dec 2026, item 3: `RunBoundaryAnchors` (`benchmark/runner/record_anchor.py`) now reads a boundary as ANCHORED only when the command exited 0 AND its `RECORD_ANCHOR_RESULT` line reports `published` of at least one. Exit 0 with `published` 0, or with no result line, is NOT_ANCHORED (unknown is never a pass, INV-11). The workflow runs `verify` before `publish-once`, then `status`.
- Red commit first: `test_an_exit_of_zero_that_published_nothing_is_not_anchored_never_a_pass` and `test_it_verifies_then_publishes_then_reads_the_status_in_that_order` both failed before the change (seen locally; CI read pending).
- Consequence to read: with `verify` first, the very first run on an empty store has nothing to verify against; what `verify` prints for an empty store is the verifier's own answer and is not assumed here. If it exits non-zero the first publish needs the Founder's decision (an [OPEN] for the Architect), not a workaround.

## Session 2027-01-01 (2) · the first publish follows a store listing; concurrency group (BO2)
- Ruling 5: new verb `record-anchor store-count` (Go, `store_listing_test.go`, five tests, red first: exit 2 "usage" before the verb existed). The workflow lists the store (`id: listing`), publishes first only when `anchors == '0'`, runs `verify` in both cases with nothing masking its exit code, then publishes after verify when `anchors != '0'`, then prints the status. `tools/ci/test_anchor_publisher_workflow.py` runs the listing step's own script against a stand-in binary in four cases (empty, populated, unreadable, unparsable).
- CI failure at `c1b0f1145`: `test_workflow_concurrency` needs `github.run_id` in a non-pull-request group; the group is now `anchor-publisher-${{ github.run_id }}` (cancel-in-progress stays false). Two overlapping publishes are safe: each writes its own write-once anchor.
- Local database: the DB-backed tests of `cmd/record-anchor` ran locally after installing a LOCAL-ONLY shim of the one pgsodium function the migrations call (Ed25519 verify in plpgsql, checked against a Python-signed vector; it lives outside the repository and is never a CI or production component).
