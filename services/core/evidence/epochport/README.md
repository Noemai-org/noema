# services/core/evidence/epochport

Date: 2026-12-06 · Status: built and tested; wired in `cmd/core`

## What this is for

The Interpreter (Understanding) needs to know the "epoch" of a new intent about a transaction: how many closed cases that transaction already has, plus one. This small adapter turns the Evidence reader's case-list call (`portread.Reader.NextEpoch`) into the Interpreter's `Epochs` port. It lives under `evidence` because only execution and evidence may import the adapters' case-list types.

## Tasks and requirements

- UND-04 – Schema gate; epoch wiring (`status/UND-04-epoch-wiring.md`) – Done (tasks.csv)
- Rulings cited: A520, A513, A482 (interim, relayed). PERD REQs: REQ-INT-001, REQ-SEC-004. SoT: INV-12, INV-19, INV-14.

## What is done

- `epochport.go`: a `Setup` (case-list read, resource kind of a subject, bound of one read; every field required) and a fixed-text `ErrRefused` for a subject it will not turn into a transaction reference or a half setup.
- Wired by `cmd/core/wire_epoch.go` and `wire_understanding.go`. Tests in `epochport_test.go`.

## What is not done

- Not recorded in the files read. The adapter never returns epoch 1 for an unusable list (that is `portread`'s `ErrEpochUnknown`).

## Blockers and constraints

- Protected path `/services/core/evidence/` (CODEOWNERS), Tier 1. Identity comes from the session (INV-12); an incomplete list is never read as "none" (INV-19). No industry terms (INV-14).

## What it needs

`portread.Reader` and the pack's resource kind.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/portread` | provides `NextEpoch` | [../portread](../portread/README.md) |
| `understanding/interpreter` | consumer of the `Epochs` port | [../../understanding/interpreter](../../understanding/interpreter/README.md) |
| `cmd/core` | composition | [../../cmd/core](../../cmd/core/) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/epochport/`.

## Sources and gaps

Read: `epochport.go` header, tasks.csv, cmd/core grep. No README before; the detail of the setup fields was not read in full.
