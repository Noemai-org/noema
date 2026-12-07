# synthetic

Date: 2026-12-06 · Status: container folder; synthetic stand-ins for the systems Noema talks to in the POC test environment

## What this is for

This folder holds the fake (synthetic) systems the POC test environment runs against: a case system, a read-only data stand-in, a webhook relay, a tool facade for the comparison arms, and the recorded files two tests share. Nothing here is a Noema product; it exists so the core, the benchmark and the connection tests have something hostile and repeatable to talk to. Engineers building the core adapters, the benchmark runner and the Compose stack rely on it. The sub-folders hold the details; this page is the index.

## Tasks and requirements

- ENV-08 – Build mock-case ... plus the core's case adapter – Done (tasks.csv)
- ENV-13 – Webhook relay (`synthetic/webhook_relay/`) – In review, blocked true (tasks.csv)
- ENV-05 – Remaining adapters ... (the stand-in's task in `status/ENV-05.md`) – In progress, blocked true (tasks.csv)
- ENV-17 – mock-case atomic conditional complaint create (A185) – Done (tasks.csv)
- ENV-14 – G0-N, the Noema half of G0 (records under `at_runs/`) – In progress, blocked true (tasks.csv)
- ENV-08 also owns the proposer swap files (`status/ENV-08.md`, 28 Oct 2026)
- `toolfacade/`: No task ID found in tasks.csv; it cites REQ-BEN-007, REQ-ENV-002 and the Architect's ruling R1 in its README and in `status/ENV-03.md`, `status/ENV-04.md`, `status/ENV-05.md`
- PERD REQs: REQ-ENV-001, REQ-ENV-002, REQ-ENV-004, REQ-ENV-008, REQ-API-008, REQ-BEN-007; SoT: AGENT-25, INV-12, INV-30

## What is done

- Four Go modules, each with its own `go.mod`, `Dockerfile` and a CI workflow: `mock_case/`, `standin/`, `webhook_relay/`, `toolfacade/`.
- Two data folders with no code: `at_runs/` holds four recorded seeded-run files (`AT-04.json`, `AT-05.json`, `AT-07.json`, `AT-14.json`) and `proposer_swap/proposals/` holds the six proposal files the proposer swap test reads. Data-only folders get no README of their own; they are described here and in [proposer_swap](proposer_swap/README.md).
- `at_runs/`: each file is the record of a seeded run that a test re-runs twice and compares to the committed file. AT-04, AT-05 and AT-07 are checked by `benchmark/hostility_proxy/internal/proxy/at_test.go`; AT-14 by `mock_case/internal/api/at14_test.go` (`status/ENV-14.md`). They show our own proxy's and mock-case's faults, not Tushe's behaviour.

## What is not done

- `toolfacade/` is a first slice: its tools answer 501 `TOOL_NOT_WIRED` and it has no Compose service (see its README).
- No `vellum` target here: the reference enterprise folders (`mock_ledger`, `mock_switch` and others of ENV-23 to ENV-25) are not in this folder; tasks.csv lists them Unassessed.

## Blockers and constraints

- Everything is SYNTHETIC and labelled so (AGENT-25). No secret is kept here; credentials are `*_FILE` paths read at start (AGENTS.md section 10).
- No provider, decision, grant or Record credential in any of these services (INV-29 in spirit); the core never imports from here.
- A new dependency needs an [OPEN] entry and approval (AGENT-14); these modules use the Go standard library plus what each `go.mod` lists.
- Recorded files are never edited by hand; a test regenerates them (see the sub-READMEs).

## What it needs

- The Compose wiring in [deploy/compose](../deploy/compose/README.md) to run them as a stack.
- The hostility proxy in `benchmark/hostility_proxy` sits in front of the Tushe-shaped routes (not in this folder).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| mock_case/ | fake case system | [synthetic/mock_case](mock_case) |
| standin/ | read-only stand-in for Tushe-held data | [synthetic/standin](standin) |
| webhook_relay/ | mailbox for signed webhooks | [synthetic/webhook_relay](webhook_relay) |
| toolfacade/ | tool facade for comparison arms | [synthetic/toolfacade](toolfacade) |
| proposer_swap/ | shared files of the proposer swap test | [synthetic/proposer_swap](proposer_swap) |
| deploy/compose | runs these services (`services/*.yml`) | [deploy/compose](../deploy/compose) |
| mock-case workflow | CI for mock_case | [.github/workflows/mock-case.yml](../.github/workflows/mock-case.yml) |
| standin workflow | CI for standin | [.github/workflows/standin.yml](../.github/workflows/standin.yml) |
| webhook-relay workflow | CI for webhook_relay | [.github/workflows/webhook-relay.yml](../.github/workflows/webhook-relay.yml) |
| toolfacade workflow | CI for toolfacade | [.github/workflows/toolfacade.yml](../.github/workflows/toolfacade.yml) |

## How to run its tests

Per module, see its README. From the repository root: `make env-mock-case-test`, `make env-relay-test`. For `standin/` and `toolfacade/` the workflows run `gofmt`, `go vet`, `go test -race` in the module folder.

## Sources and gaps

- Read: the sub-READMEs, the workflows above, `status/ENV-14.md` (for `at_runs/`), `docs/architecture.md`, `git log` of the folder.
- Not recorded: any task ID for `toolfacade/`; who owns `at_runs/` after ENV-14.
