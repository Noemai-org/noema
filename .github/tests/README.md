# .github/tests

Date: 2026-12-06 · Status: built and in CI; offline tests for the main-merge-audit script

## What this is for

These tests check the decision logic in [`../scripts/main-merge-audit.js`](../scripts/main-merge-audit.js) without a network or secrets. A fake GitHub answers from a commit graph, so first-parent walks, compare results and the installation cutoff are computed, not scripted. A guard test also checks that every `github.rest.<ns>.<method>` the script calls is a real Octokit method, because the first version of the audit called a method that did not exist and no test noticed. The `audit-tests` workflow runs them.

## Tasks and requirements

- GOV-22 – Branch protection and its stand-in audit – tasks.csv says In progress, blocked (named in the test header)
- No PERD REQ or SoT ID found in the code.

## What is done

- `main-merge-audit.test.js`: tests using Node's built-in `node:test`, no dependencies.
- Data-only folder `fixtures/` (no README of its own): `real-pushes.json` holds push events whose `repo` field names `Noemai-org/docs`, used as real-shape inputs (whether they were captured live is not recorded); `octokit-methods.json` lists the REST method names `github-script` v7.0.1 exposes (only the namespaces the audit uses).

## What is not done

No gap recorded. I did not count the test cases.

## Blockers and constraints

- `.github/` is a protected path (both founders, `.github/CODEOWNERS`).
- No network and no dependencies; do not add either.
- Keep the fixtures free of tokens.

## What it needs

Node on the runner (`audit-tests.yml` uses the runner's Node).

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `.github/scripts` | The code under test | [README](../scripts/README.md) |
| `audit-tests.yml` | Runs these tests when `.github/scripts/**`, `.github/tests/**` or the audit workflows change | [audit-tests.yml](../workflows/audit-tests.yml) |
| `main-merge-audit.yml` | The workflow that uses the script | [main-merge-audit.yml](../workflows/main-merge-audit.yml) |

## How to run its tests

`node --test .github/tests/main-merge-audit.test.js` (from `audit-tests.yml`). I did not run it.

## Sources and gaps

Read: the test header, the first lines of both fixtures, `audit-tests.yml`. Not read: the full test file.
