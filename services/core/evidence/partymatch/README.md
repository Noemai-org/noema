# services/core/evidence/partymatch

Date: 2026-12-10 · Status: built and parity-tested; no caller outside tests yet. Renamed from `evidence/recipientmatch` (PCK-07, A1050): package, directory and imports only; the `RecipientMatcher` port name, the pack kind `recipient_matcher` and the fixture `recipient_match_vectors.json` keep their names until the pack.v3 `party_matcher` work moves them.

## What this is for

When a person says "send to Tunde", core needs a number for how well a stored counterparty name matches the spoken one. `Matcher.Match(surface, name)` returns that as an exact fraction in [0, 1], computed from pack data with no model. It is the matcher the Candidates reader takes through its `RecipientMatcher` port. It must give the same answer as the Python reference in the model service.

## Tasks and requirements

- EVD-04 – Principal-scoped candidate API (the Go matcher) – Backlog, blocked=true (tasks.csv); code is on main
- Orders A710, A695 and OD-P-117 (interim) are cited.
- PERD REQs: REQ-AMB-003, REQ-CTX-006. SoT: INV-01 (no model), INV-14 (no name knowledge in code), INV-21 (exact, replayable); AGENT-13, AGENT-16.

## What is done

- `Load(data)` builds a `Matcher` from `packs/fintech/lexicons/recipient_matcher.json` (pack data, kind `recipient_matcher`, required from manifest version 5; `platform/packload` returns the verified bytes). The loader refuses a file of any other shape (`ErrData`).
- `Match` and `Score(query, name, phonetic)` normalise (NFC, case folding, NFKD, marks dropped, the pack's folding map), split into at most eight tokens, score each pair at its best tier (exact, folded, alias, phonetic, initial) and take the best one-to-one assignment over the number of query tokens, in exact fractions (`math/big`).
- Parity is the acceptance: `contracts/fixtures/recipient_match_vectors.json` holds 644 synthetic cases; `matcher_test.go` and the Python test `services/model/tests/test_matcher_vectors.py` must both give the same fraction. The old README says the expected values come from the Python reference.
- A share that does not fit an `int64` is `ErrShare`.

## What is not done

- The phonetic tier through the port: the Candidates request has no `phonetic` member, so the port scores with it off. Adding one is a contract question for the Architect.
- No composition builds the reader with this matcher; no non-test importer found.

## Blockers and constraints

- Protected path (CODEOWNERS), Tier 1. No default for a number (AGENT-16); no name in an error.
- A change to the algorithm needs the Python reference and the vectors changed together.

## What it needs

EL composition; the Architect on the `phonetic` member; the pack file pinned by the manifest.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `evidence/candidates_api` | takes this matcher through a port | [../candidates_api](../candidates_api/README.md) |
| Model service reference | Python matcher it must equal | [../../../model](../../../model/) |
| Pack data | matcher file | [../../../../packs/fintech/lexicons](../../../../packs/fintech/lexicons/README.md) |
| Vectors | shared fixture | [../../../../contracts/fixtures/recipient_match_vectors.json](../../../../contracts/fixtures/recipient_match_vectors.json) |
| CI | core workflow | [core.yml](../../../../.github/workflows/core.yml) |

## How to run its tests

`cd services/core && go test ./evidence/partymatch/`.

## Sources and gaps

Read: old README, `data.go`/`matcher.go` file list, fixture listing, tasks.csv. Not recorded: that the Python test passes today.
