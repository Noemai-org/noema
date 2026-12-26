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
