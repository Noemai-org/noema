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
