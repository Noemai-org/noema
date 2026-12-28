# Session 2026-12-24 · TRU-25 (a tenant's handoffs stay in the operator console)

The console is the only destination (A2043). Adding another later is a new minor of the three contracts.

## Audit and overlap
| Item (tasks.csv, TRU-25; A2043, A2046) | On `main` | Built here |
|---|---|---|
| A stored, versioned setting for each tenant, for a capability if wanted | No | `handoff-setting.v1` and two more contracts, migration 0091, `orchestrator/handoff/settings`. The only value is `CONSOLE_ONLY` |
| Every tenant gets it at set-up, as a recorded change | No | `cmd/modeinit/handoffs.go`: the same `CONFIG_CHANGED` event, by the operator whose token was verified for the first setting, once; before any mode |
| A tenant with none is safe | No | `settings.InForce` returns `ErrNone`; its handoffs stay `ESCALATING` and are listed as `NOT_CONFIGURED` |
| An operator route that changes the setting | No | Not built: there is one value, so there is nothing to change |

## Session summary
- What changed: noema#1738, on the release branch `release/EXE-18-handoff-core`.
- Red `4b645b57b`, green `d949b241e`. CI read the red: core run 51599412383 (`undefined: settings.InForce`) and contracts run 51599412170 (the fixtures).
- Risks, and how they are contained: a set-up run twice, or after an operator's change, keeps what is there. A set-up that cannot record the setting sets no mode either.
- Tests (REQ-TRU-010, REQ-TRU-017, REQ-SEC-004, REQ-AUD-001, INV-12, EC-E16): `orchestrator/handoff/settings/settings_test.go`, `cmd/modeinit/run_test.go`, 29 contract fixtures.
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants of this change, 3, each caught: set-up overrides an operator; set-up leaves the setting out; set-up is not committed. The earlier 15 mutants of the store were run before the trim and not again.
- Boundary and fault cases: another tenant's login; markup in the label; a stale version; six changes at once; the Record refuses the event.
- What this does not prove: a tenant set up before this change, by a `modeinit` that did not know it, has no setting until `modeinit` runs for it again. That run is safe to repeat.

## Pre-work for the next agent
- Exact next step: run the bench with `NOEMA_BENCH_MODES` set, so that each bench tenant is set up.
- Files to read first: `services/core/orchestrator/handoff/README.md`. Do not touch: `record-event.v3.json`.

# TRU-25 · the handoff settings and the channel network

This branch adds the network section only. The settings are built on `feat/TRU-25-handoff-settings`, which has its own section in a file of this name: keep both when they meet.

# Session 2026-12-24 WAT · TRU-25, the `channel_egress` network (HO)

State: draft, waiting for IL's review and for noema#1625.

| Needed (PERD v1.42 §65.1, REQ-OPS-001, A1874, A1877, A1900) | Before | This change |
|---|---|---|
| A network `channel_egress`, core only | None | `docker-compose.yml`; members checked on every profile |
| Closed, with an empty host list | None | `internal: true`; `channel-egress/hosts.json` is `{"hosts": []}`; a listed host is refused |
| The list fails closed | None | `netcheck/channel_egress.py`: one thing wrong and no host is allowed |
| The model has no route to it | Not applicable | Checked statically, and live with a listener on the network |

Overlap: `docker-compose.yml` is also edited by noema#1625 (stacked on it). `netcheck/profiles.py` is also edited by noema#1625, #1628, #1637, #1712, #1151 and #1160; the edits here are a few lines, the rule is a new file. SEC-24 has a branch in `docs` only today.

## Session summary
- What changed (PR links): noema#1714.
- Why no new service: closed needs only a Docker-internal network, as `edge_net` and the others have. Opening by host name does need a decision; the three choices are in `deploy/compose/README.md`, "The channel network".
- Risks, and how they are contained: the core gets one more interface, with nobody else on it. The host list is not read by any running service; the network setting is the control.
- Tests added (REQ-OPS-001, INV-29): `test_channel_egress.py`, 10 tests; red `dd5145f30` (5 failures, 1 error; for example `[] is not true : it is not internal`).
- Live check, by hand, with the probe fixtures in a throwaway Compose project: from the core's networks the host and an outside address are refused; the model's networks reach outside but not a listener on `channel_egress`, which the core's networks do reach. Control: with the network opened, the core's probe reaches both outside addresses, so the check can fail.
- Not run: `make up` and `make net-matrix` on the whole stack (the images were not built here); the CI job `compose` runs them.
- Hand mutants: 29 over the rule, the Compose file, the hook and the list; each built and was caught. One more survived first, an anchor that was redundant, and the code was made simpler.
- Boundary cases: empty, absent, a directory, not UTF-8, 200,000 brackets deep, a member given twice, a host given twice, addresses in four notations, a trailing dot and a trailing line end.
- Regression cases added: none. Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: IL reviews noema#1714.
- Open questions (Architect, IL): how the list is enforced when the first host opens (the three choices above).
- Files to read first: `deploy/compose/netcheck/channel_egress.py`.
- Do not touch: `channel-egress/hosts.json`, until a connector's own live test has passed (A1900).

# Session 2026-12-28 · TRU-25 channel network (IO, review findings on #1714 at head `1efeb29df`)

| Finding | Answer |
|---|---|
| EL P1 (25 Dec): retarget to `main` (the base #1625 merged) and update the first body line | Done earlier (the PR targets `main`; SR2 confirms, A941, A2211); the PR body's first line is updated in this round. |
| SR2 condition 1: resolve `status/TRU-25.md` (add/add) and get one green run | Resolved by merging the current `main` into this branch: `status/TRU-25.md` keeps both sections (main's first); the conflicts in `deploy/compose/README.md`, `deploy/compose/netcheck/README.md` and `test_profiles.py` are a union (main's lines, plus this PR's `channel_egress` line, `channel_egress.py` line and `load_tests` hook). `python3 -m unittest test_profiles test_channel_egress` in `deploy/compose/netcheck`: 45 tests, OK; `python3 profiles.py`: every profile ok. The green run itself comes from CI at the new head. |
| EL P2 (`netcheck/channel_egress.py:66-69`): confirm no existing profile uses `network_mode: service:` or `container:` | Confirmed by reading: every `network_mode` in `deploy/` is `none` (`deploy/vellum/compose.yml`, `deploy/compose/bench-stack.yml`, `bench-ledger.yml`, `services/webhook-relay.yml`); none is `service:` or `container:`. The profile check and `test_channel_egress.py` still hold the rule. |
| SR2 condition 2: IL's review of the `deploy/` change | Not fixable by IO: IL's. `deploy/` is a Tier 1 path; SR reads every push to it again (A1224). |
| SR2 condition 3, Codex: the channel work stays parked; the live matrix was not run | Not fixable by IO: Architect and Founder (A2043, A2191); the live matrix needs Docker, which this environment does not have. |
| #1702's SR condition: the network-isolation `done_when` has no owner | This PR is the owner of the network half (`channel_egress`, core only, closed, empty host list). The settings half is #1702. |
