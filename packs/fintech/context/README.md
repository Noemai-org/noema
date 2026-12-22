# packs/fintech/context

Date: 2026-12-06 · Status: one data file, in use

## What this is for
This folder holds the list of text patterns that the core uses to spot prompt-injection attempts in strings that come from the enterprise's systems (for example a note field that says "ignore your instructions"). Detection is advisory: a match raises a security event and never changes evidence, a classification or a decision. The core reads the file as data through the pack manifest. Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- EVD-06 – Event time and ingestion time; recomputation from the full set; enterprise strings delimited and capped; advisory injection detector raising security events – Done (tasks.csv)
- REQ-CTX-005, REQ-CTX-007 (tasks.csv); rulings A292, A645, A664 are named in the file and in `status/EVD-06-patterns.md`.

## What is done
- `injection_patterns.v1.json`: 12 patterns, each Go RE2 syntax with an id and a note, label SYNTHETIC, file version 2.
- Pinned in [`../manifest.v3.json`](../manifest.v3.json) with kind `injection_patterns`; the manifest names the expected id, so the core hard-codes nothing (INV-14).
- Loaded by `services/core/evidence/injection`, which refuses a repeated or unknown member, a non-RE2 pattern and a pattern that can match the empty string (per [`../../README.md`](../../README.md)).

## What is not done
- Other languages' patterns: not recorded as planned in any file read. A search for a regex test corpus beyond the loader's tests was not made.

## Blockers and constraints
- The patterns file is versioned data: when patterns change, its `version` changes and so does `expected.injection_patterns_id` in the manifest, and the SHA-256 is recomputed (`sha256sum`).
- The file is required from manifest version 4 (A664, interim). Protected path: [`.github/CODEOWNERS`](../../../.github/CODEOWNERS) `/packs/`.
- Detection stays advisory (REQ-CTX-007).

## What it needs
- Nothing outstanding recorded.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Manifest | Pins this file | [`../manifest.v3.json`](../manifest.v3.json) |
| Injection loader | Reads the patterns | [`../../../services/core/evidence/injection`](../../../services/core/evidence/injection) |
| Pack loader | Verifies the bytes | [`../../../services/core/platform/packload`](../../../services/core/platform/packload) |
| Packs overview | Parent notes | [`../../README.md`](../../README.md) |
| CI | `contracts` workflow | [`../../../.github/workflows/contracts.yml`](../../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` (checks the pin). The loader's own tests: `cd services/core && go test ./...` (Makefile `test` target); the package path is `./evidence/injection`. Not run in this session.

## Sources and gaps
- Read: the JSON file (header and count), `manifest.v3.json`, `packs/README.md`, `status/EVD-06-patterns.md` (first lines), tasks.csv, `git log`.
- Not read: the detector's source and tests in detail.
