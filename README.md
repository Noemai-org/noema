# Noema POC (noema)

Date: 2026-12-06 · Status: current · All POC code lives here (DEC-2026-10-13). Specifications live in [`Noemai-org/docs`](https://github.com/Noemai-org/docs); this file defines nothing.

Noema makes understanding safe to act on, makes the action happen correctly, and proves the outcome. This repository holds the code for the proof of concept: one narrow, hostile workflow (transaction-exception resolution, voice-fronted, fintech first) on a synthetic enterprise. It is not the product, and no number here is a market claim.

Read [`AGENTS.md`](AGENTS.md) first (a vendored copy of the docs original; the original wins). The authority order is the SoT, the PERD, the plan, then code. Existing code is evidence of what was built, never authority for what should be built.

## Architecture in one paragraph

Two deployables, split at the model boundary. The **Go core** (`services/core`) hosts Trust, Execution, Outcome, the Record, the Evidence Layer, the enterprise adapters and the Temporal workers; Postgres is its only authoritative store. The **Python model service** (`services/model`) holds every provider SDK and credential and returns untrusted data that crosses only the schema gate. No model sits in Trust, Execution or the Outcome verdict. No write happens without a valid, unspent, revalidated grant, and a timeout is an unknown outcome, never a retry. The as-built map of module to requirement is [`docs/architecture.md`](docs/architecture.md).

## What is built

| Folder | What | README |
|---|---|---|
| `contracts/` | Versioned JSON Schemas, fixtures, golden vectors, the inventory | [`contracts/README.md`](contracts/README.md) |
| `packs/` | The fintech pack and three conformance packs, as data | [`packs/README.md`](packs/README.md) |
| `services/core/` | Go core: Trust, Execution, Outcome, Record, Evidence, input gateway, orchestrator, workflows, adapters and the `cmd/` binaries (core, migrate, ops, record-verify, policy publisher, tenant init) | [`services/core/README.md`](services/core/README.md) |
| `services/model/` | Python 3.13 model service (FastAPI, Pydantic v2), the only home of provider code | [`services/model/README.md`](services/model/README.md) |
| `ui/` | Thin React and TypeScript front end; shows only state the backend has verified | see the folder |
| `benchmark/` | Case generator, runner, scoring, hostility proxy, evil provider, qualification records and suites. Held-out material is never here | [`benchmark/README.md`](benchmark/README.md) |
| `synthetic/` | Synthetic enterprise pieces: `mock_ledger` (the write target), `mock_customer`, `mock_switch`, `mock_destination`, `mock_record`, `standin`, `toolfacade`, `webhook_relay`, `proposer_swap` and the AT run records | each folder's README |
| `deploy/compose/` | Docker Compose, six networks, the connection matrix, local secrets and TLS scripts | [`deploy/compose/README.md`](deploy/compose/README.md) |
| `deploy/vellum/` | Vellum Bank on a pinned, unmodified Apache Fineract: the pin and its verifier are built; the compose profile is not | [`deploy/vellum/README.md`](deploy/vellum/README.md) |
| `tools/` | CI checks, architecture lint, codegen, packcheck, contract validation, vendored-copy tools | [`tools/ci/README.md`](tools/ci/README.md), [`tools/vendor/README.md`](tools/vendor/README.md), [`tools/packcheck/README.md`](tools/packcheck/README.md) |
| `status/` | Task status and the cross-session message log, one file per task | [`status/README.md`](status/README.md) |
| `docs/` | As-built notes (architecture, audits, templates) | [`docs/README.md`](docs/README.md) |

## Getting started

Prerequisites: Go 1.24 (`services/core/go.mod`), Python 3.13 (`services/model/pyproject.toml`), Node 22.22 or later 22.x (`ui/package.json`), Docker with Compose, and `make`.

```bash
make test           # core, model service and UI tests
make lint           # gofmt and go vet, mypy, UI typecheck
make arch-lint      # the architecture boundary rules (SoT §51)
make contracts-validate   # schemas, fixtures, packs and packcheck
make codegen-check  # generated Go and Pydantic types match the contracts
make up             # the dev compose profile (writes local secrets first)
make net-matrix     # proves the network connection matrix
make down
```

Benchmark targets are prefixed `bench-` (`make bench-test`, `make bench-reproduce`, `make bench`, and the named suites `bench-us`, `bench-chaos`, `bench-evil`, `bench-full`). Without an environment, `make bench` reports "not run: no access" and exits 3; nothing is faked and nothing is scored. Read the `Makefile` for the full list and the compose README for profiles (`dev`, `ci`, `bench`, `demo`).

Configuration: `.env.example` lists names only. Local secrets are file-mounted from a git-ignored path and are never committed.

## How work gets in

- One task card, one branch (`<type>/<task-id>-<short-slug>`), one pull request, against `main`. A stacked PR says so on its first line (A769).
- Every commit message starts with the task ID. The PR body carries the task ID, PERD REQ IDs and SoT IDs; run `tools/ci/check_pr_trace.py` against it before opening the PR.
- Failing test first, seen failing, for every invariant and requirement. A bug gets a regression case before its fix merges.
- Protected paths (trust, execution, outcome, record, contracts, packs, deploy, CI, benchmark) need both founders: see [`.github/CODEOWNERS`](.github/CODEOWNERS). One approval from a Founder who did not author the PR is enough to merge.
- Task status and session notes go in `status/<task-id>.md` in the same pull request as the change.
- CI lives in `.github/workflows/` (core, model, ui, contracts, compose, benchmark, safeguards with secret scan, `pr-base-guard`, `docs-drift` and others).

## Constraints

- No secret, no real customer data, no held-out benchmark material. Synthetic data only; label fixtures synthetic.
- No new money moves. The only monetary writes are the bounded corrections the SoT allows, each through a qualified connector. Resend is prohibited.
- No industry or country terms in the core; packs are data. "Vellum" never appears in core services, the model service, contracts or migrations.
- Contract changes follow AGENT-15. A decision goes in the PERD or the plan first; code cites the spec ID.
- No new dependency, service or tool without an [OPEN] entry and approval (AGENT-14).
- Vendored copies of docs files (`AGENTS.md`, `CLAUDE.md` and three more) are written only by `tools/vendor/repoint_docs.py`, re-pointed in the same change set as the docs change (REQ-OPS-005). The daily `docs-drift` workflow checks them.
- No licence file is committed. Do not assume one.

## Where to find what is open

Open work and decisions are not listed here, because a list in a README goes stale. See the board and `tasks.csv` in the plan, `status/<task-id>.md` for each task, and the open-decisions register in the `docs` repository.
