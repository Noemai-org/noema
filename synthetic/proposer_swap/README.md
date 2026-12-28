# synthetic/proposer_swap

Date: 2026-12-06 · Status: committed shared files for one cross-language test (no code)

## What this is for

Two halves of the proposer swap test meet in this folder: the model service writes what two different proposers hand over for the same canned decision, and the core reads those files, decides, and runs the real Execution controller on mock-ledger. This validates the decision path only; it does not validate the unbuilt intake or the complete architecture. Anyone changing `services/model` proposer output or `services/core/trust/decide` must know these files exist.

## Tasks and requirements

- ENV-08 (retired, EXE-16) – Build mock-case (the swap test is recorded in `status/ENV-08.md`, 28 Oct 2026) – Done (tasks.csv)
- PERD REQs: not recorded in this folder; the files cite Intent Object (SoT §43.1, PERD §20.1, `contracts/schemas/intent-object.v1.json`)

## What is done

- `proposals/<scenario>.<A|B>.json`: six files (`escalate`, `prohibited`, `invalid`, each for proposer A and B). A is a canned-proposal stub, B is the OpenAI Responses adapter replaying a canned response; neither made a network call. `proposals/` is data-only, so it has no README.
- `decisions.json`: the decision the real `trust/decide` constructors (`Admit`, `FailAtGate`) make for each scenario, identical under both proposers.
- Readers and writers: `services/model/tests/test_proposer_swap.py`, `services/core/trust/decide/proposer_swap_test.go` and `ten02_test.go`, `services/core/adapters/outcome_e2e/proposer_swap_test.go`. Each side fails if its committed input is stale.

## What is not done

- Nothing recorded as missing for this folder.

## Blockers and constraints

- The core cannot import across `trust` and `execution`, which is why the halves meet only at these files.
- Files are generated, never hand-edited: proposals by `python -m tests.support_swap --write` in `services/model`; decisions by `NOEMA_WRITE_SWAP_DECISIONS=1 go test ./trust/decide -run TestSwapBothProposers` in `services/core`. The switch is test-only and must never be set in Compose (netcheck fails any service that sets it).
- `trust/` and `execution/` are protected paths in `.github/CODEOWNERS`; the files here are not.

## What it needs

- Regeneration by whoever changes proposer output or the decide constructors.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| services/model/tests | writes the proposals | [services/model/tests/test_proposer_swap.py](../../services/model/tests/test_proposer_swap.py) |
| services/core/trust/decide | reads proposals, checks decisions | [services/core/trust/decide/proposer_swap_test.go](../../services/core/trust/decide/proposer_swap_test.go) |
| services/core/adapters/outcome_e2e | runs the write on mock-ledger | [services/core/adapters/outcome_e2e/proposer_swap_test.go](../../services/core/adapters/outcome_e2e/proposer_swap_test.go) |
| synthetic/mock_ledger | target of the end-to-end half | [synthetic/mock_ledger](../mock_ledger) |
| contracts intent object | schema of the Intent Object | [contracts/schemas/intent-object.v1.json](../../contracts/schemas/intent-object.v1.json) |
| core workflow | CI that runs the Go halves | [.github/workflows/core.yml](../../.github/workflows/core.yml) |
| model workflow | CI that runs the Python half | [.github/workflows/model.yml](../../.github/workflows/model.yml) |

## How to run its tests

Python half: `tests/test_proposer_swap.py` in `services/model` (the model workflow `.github/workflows/model.yml` runs that suite). Go halves: `go test ./trust/decide` and `./adapters/outcome_e2e` in `services/core` (run by `.github/workflows/core.yml`). I did not confirm exact flags.

## Sources and gaps

- Read: the old README (its content is reproduced here), the three test files' headers, `ls` of the folder, `.github/workflows` names.
- Not recorded: the PERD REQ IDs; the exact CI step names.

## Reference detail (kept from earlier sessions)

SYNTHETIC. Files shared by the two halves of the proposer swap test (`status/ENV-08.md`, 28 Oct 2026). **This validates the decision path only. It does not validate the unbuilt intake or the complete architecture.**

**What it holds.**
- `proposals/<scenario>.<A|B>.json`: what two proposers hand over for the same canned decision. A is a canned-proposal stub; B is the OpenAI Responses adapter replaying a canned provider response. Neither made a network call. Each file has the provenance (`proposer`: provider, model version, tokens), the pipeline outcome and the Intent Object (SoT §43.1, PERD §20.1, `contracts/schemas/intent-object.v1.json`), or `null` where the schema gate rejected it. Scenarios: `escalate` (valid), `prohibited` (a refund remedy, PROHIBITED), `invalid` (answer the gate rejects).
- `decisions.json`: the decision the real `trust/decide` constructors (`Admit`, `FailAtGate`) make for each scenario, identical under both proposers.

**How the halves meet.** The core cannot import across `trust` and `execution`, so: the model service's tests write the proposals; `services/core/trust/decide/proposer_swap_test.go` reads them, decides, and fails if `decisions.json` is stale; `services/core/adapters/outcome_e2e/proposer_swap_test.go` reads both and runs the real Execution controller on mock-ledger, comparing outcomes and Record events. Each side fails if its committed input is stale.

**Regenerate.** Proposals: `python -m tests.support_swap --write` in `services/model`. Decisions: `NOEMA_WRITE_SWAP_DECISIONS=1 go test ./trust/decide -run TestSwapBothProposers` in `services/core`. Commit the result; never edit by hand.
