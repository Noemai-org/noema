# services/core/execution/signing/signingtest

Date: 2026-12-06 · Status: test helper package (non-production); no test of its own

## What this is for

This package makes synthetic Ed25519 signing keys for tests: a key ring on disk as the deploy step would write it, and the registration of its public keys in a test database. Nothing here is used outside tests and no key it makes is a secret. It is not a folder of data; it is Go code, so it has this README.

## Tasks and requirements

- EXE-07 – W3: Ed25519 receipt signing in core-execution: private key outside PostgreSQL from the secret store – tasks.csv says In progress (blocked: true)
- EXE-08 – W4: database-side verification of receipts with the approved extension – tasks.csv says In progress (blocked: true)
- No separate task ID found in tasks.csv, status/ or the code; the parent package cites EXE-07 and EXE-08. SoT: AGENT-25 (label synthetic fixtures).

## What is done

- `signingtest.go` and `ctx.go` build a ring and register public keys in a test database (the equivalent of the deploy step's key registration).

## What is not done

- No tests of its own and no dedicated `status/` file found.

## Blockers and constraints

- Test use only; never import from production code. Every key is SYNTHETIC (AGENT-25).
- Keys and secrets are Tier 1 paths; `/services/core/execution/` is protected in CODEOWNERS.

## What it needs

- A test PostgreSQL for the registration helper.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| execution/signing | the code it supports | [services/core/execution/signing/README.md](../README.md) |
| internal/testpg | creates the test database | [services/core/internal/testpg](../../../internal/testpg) |
| Core CI | runs the Go build and tests for `services/core` | [.github/workflows/core.yml](../../../../../.github/workflows/core.yml) |
| Architecture lint | enforces the import boundaries and the term rules | [.github/workflows/arch-lint.yml](../../../../../.github/workflows/arch-lint.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../../../../.github/CODEOWNERS) |

## How to run its tests

No test command found for this package alone; it is used by other packages' tests (see the `signing` README).

## Sources and gaps

- Read: `doc.go`/file heads and the importer grep (not exhaustive).
- Not recorded: the full list of importers.
