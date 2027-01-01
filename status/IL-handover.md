# Hand-over · IL (stood down as a builder, 2026-12-30)

IL builds nothing more. Owners below take over each open item (AGENTS §11, A771: IL pushes nothing further to these branches). Every claim is read at the head named; "unread" means CI was not read.

| Item | PR | Head | Owner now | State |
|---|---|---|---|---|
| Flaky "address already in use" fix (`internal/testport`, bounded retry; `res04_world_test.go` and `us13_source_test.go` not yet converted) | [noema#1996](https://github.com/Noemai-org/noema/pull/1996) | `a017fa042` | IO | Draft; CI unread. [noema#1691](https://github.com/Noemai-org/noema/pull/1691) and [noema#1977](https://github.com/Noemai-org/noema/pull/1977) take it by merging `main` |
| The one `.github` PR (A2404): journeys mode in `bench-g1-stack.yml`, `edited` trigger on `core-frozen-diff`, `workflow_call` and a pair mode on `bench-stack-suite.yml`; carries the branch of [noema#1358](https://github.com/Noemai-org/noema/pull/1358) | [noema#2002](https://github.com/Noemai-org/noema/pull/2002), stacked on [noema#1975](https://github.com/Noemai-org/noema/pull/1975) | `7613dead2` | IO | Draft; CI unread; workflows never run (no Docker): the first `mode: journeys` and `twice: true` dispatches are the proof and need the Founder's limits (A2400). Status file `status/PLT-02-workflow-edits.md` |
| G0-N Noema-side evidence, the `contracts-v1.0.0` tag instruction, the REL-02 plan | [noema#2051](https://github.com/Noemai-org/noema/pull/2051) | `409891d35` | BO1 | Draft; CI unread; documentation only. The Founder pushes the tag; REL-02 step 9 (three scenarios) is unnamed |
| Tushe removal change request | [docs#475](https://github.com/Noemai-org/docs/pull/475) | n/a | Steward closes it | duplicate of [docs#476](https://github.com/Noemai-org/docs/pull/476); the comment on docs#475 holds the exact fix |

## Not done, and not started
- The oracle symlink and alternate-mount check (`status/BEN-38.md` row, deploy/netcheck). Nothing was written; if built, edit mounts only and never read `benchmark/oracle_client` (INV-22).
- `bench-suites.yml`'s `twice` input still says its stack legs are NOT RUN; pointing it at the new `workflow_call` is a change in the bundle's own file.
- The `mock_channel` CI step was cancelled (nothing to build).
- [noema#1948](https://github.com/Noemai-org/noema/pull/1948) is closed (its measurements are in the comment on it); [noema#1951](https://github.com/Noemai-org/noema/pull/1951) carries the shard weights.

## Subscriptions
None active. The system created several automatically; each was removed ([noema#1996](https://github.com/Noemai-org/noema/pull/1996), [noema#2002](https://github.com/Noemai-org/noema/pull/2002), [noema#2051](https://github.com/Noemai-org/noema/pull/2051), [docs#475](https://github.com/Noemai-org/docs/pull/475) and the earlier ones).

## Do not touch
The shared checkout's one unrelated stash. The held [noema#1572](https://github.com/Noemai-org/noema/pull/1572).
