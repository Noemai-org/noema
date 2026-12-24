# EXE-18, the pack's terminal statuses and the epoch (HO)

State: in review, pull request 3 of 3, stacked on noema#1700. Rulings A1858, A1883 (DEC-2026-12-24-rulings-a1850-a1876); PERD §27.2.

## Audit (main at `78a91b241`)

| Item | On `main` | Missing, built here |
|---|---|---|
| The epoch moves only on a terminal status | the one word `CLOSED`, in `evidence/portread/epoch.go` | `Reader.WithTerminalStatuses`, from the pack's `handoff` |
| Each pack's own statuses | one reader for every pack | `epochport.ForPack` (`evidence/epochport/forpack.go`), called for the one pack of the build and for each pack of a tenant's set |
| No status: one handoff per investigation and reason | no | `packdoc.Handoff.EpochField`: the investigation id in the key's last field |
| Packs in use keep their epochs and keys | yes | unchanged, and tested |

## Overlaps (open pull requests, 24 Dec 2026)

- `cmd/core/wire_understanding.go`: noema#1630 edits other lines (a compiler wrapper).
- `evidence/portread/reader.go`: noema#1635.
- Callers touched: `evidence/epochport` (new file), `cmd/core/wire_understanding.go`, `cmd/core/compose_packunderstanding.go`.

## The remaining step

A pack with no `handoff` keeps the word `CLOSED`, now `undeclaredTerminal` in `epoch.go`. It cannot go yet: no shipped pack declares its statuses, and taking the last word of a pack's status list would be a guess. When every pack in use declares `terminal_statuses`, delete the constant and make an undeclared list mean that nothing is terminal. A pack that declares `["CLOSED"]` keeps every epoch it has (`TestDeclaringTodaysWordChangesNothing`).

**A rule for pack changes.** A new version of a pack may add a terminal status, not drop one. Dropping one lowers the epoch of a matter that ended in it, so a new intent gets an earlier key and finds the earlier handoff instead of sending its own. Nothing is sent twice, but the new matter is not handed over. No check enforces this.

## Found: the live case client refuses every terminal status

`adapters/synthetic_tushe/case_client.go`, `wireCase.record` (line 164), accepts only the statuses `OPEN` and `ROUTED`. A list that holds a record in any other status, `CLOSED` included, is refused as malformed, so the epoch is unknown and the new intent is refused. This is so on `main` too, and it fails closed. Until that client passes the target's own word through, neither today's word nor a pack's declared status can move the epoch in a running system. That file is outside this task's allowlist; it needs an owner before the handoff's epoch can work with this client.

# Session 2026-12-24 12:00 WAT · EXE-18

## Session summary
- What changed (PR links): the pull request of `feat/EXE-18-terminal-statuses`.
- Why: which status ends a matter is the enterprise's word, and it belongs in the pack.
- Risks, and how they are contained: a wrong epoch makes a wrong idempotency key. An unlisted status never moves the epoch, a pack that cannot be read stops the build, and a key field that is not held is an error.
- Tests added (REQ, INV, US or EC IDs): `evidence/portread/epoch_terminal_test.go`, `platform/packdoc/epochfield_test.go`, `evidence/epochport/forpack_test.go`, `cmd/core/wire_epoch_terminal_test.go` (REQ-EXE-002; INV-14, INV-19, INV-20).
- Regression cases added: none; no bug is fixed.
- Debt entries: none.
- Conflicts raised: none.

## QA
- Red: does not compile, for the missing names (`WithTerminalStatuses`, `EpochField`, `packEpoch`). The two tests that build whole packs were added with the green.
- arch-lint failed in CI at `13211b540`: a test in `cmd/core` imported the adapters, which only execution and evidence may. The per-status assertions and `ForPack` moved to `evidence/epochport`; the two composition tests read through the real case client from a test HTTP server. No assertion was dropped.
- Hand mutants: 19, each built and killed. One first failed to build and was written again.
- Boundaries: no list, an empty list, two statuses, another letter case, a word that contains a listed one, today's word when the pack lists others, an epoch that is missing or below zero, an investigation id that is missing or of another kind.
- Try to break: two packs share one reader and one of them declares; the other keeps its epochs. A list changed after the reader was made changes nothing.
- The existing epoch tests and the key vectors of `platform/crypto` are unchanged and pass.
- Not applicable: a crash, replay (a read that records nothing).

## Pre-work for the next agent
- Exact next step: the plan source of a handoff takes the key's last field from `Handoff.EpochField` (today `cmd/core/compose_plansource.go` writes the epoch itself).
- Open questions (owner): none.
- Files to read first: `platform/packdoc/epochfield.go`, `cmd/core/wire_epoch.go`.
- Do not touch: the key derivation in `platform/crypto`.
