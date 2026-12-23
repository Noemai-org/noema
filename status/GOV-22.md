# Status · GOV-22 (Session A) · vendored-copy drift guard

> **Note, 31 Oct 2026 (Repo Steward; founder decision: the plan ID is the authority).** Plan row GOV-22 is branch protection, which this file does not describe. The work described here (the `docs-drift` guard and `repoint_docs.py`, REQ-OPS-005) is the current task OPS-07. The text below is unchanged.

Updated 2026-10-24.

## State
- Merged: the daily `docs-drift` workflow (read-only `DOCS_READ_TOKEN`), the secret-name check, `repoint_docs.py` (header and body), and `test_repoint_bodies.py` (#56). `docs-drift` is green at `48f93f7`.
- Governing requirement: REQ-OPS-005 (PERD v1.15).

## Open
- OD-P-68: automating the re-point (proposal, not built).

## Messages
See `status/OPS-07.md`.

# Session 2026-12-22 18:00 WAT · GOV-22 (re-point for docs IO-03)

Done by the Integration Owner for `Noemai-org/docs` PR IO-03 (stacked on docs#417), because REQ-OPS-005 says a docs change touching vendored text carries the matching re-point in the same change set.

## 3a audit

| done_when item (re-point of vendored copies) | `main` | Missing |
|---|---|---|
| `AGENTS.md` copy equals the docs original | Copy of docs commit `a3da205` | Re-point to docs `1322d38` (arms line removed, signing bullet, key row, voice row) |
| `CLAUDE.md`, `contracts/state-registry.md`, `contracts/perd-32-2-event-types.md`, `perd-28-2-state-machine.md` | Match their originals | Header commit only |

## 3b overlap check

`git diff origin/main...origin/<branch>` for the five paths across the open noema PRs: none of the BEN-39 stack (#1575 to #1597) or other open PRs lists these five files. No overlap.

## Session summary

- What changed: ran `python3 tools/vendor/repoint_docs.py --docs /home/user/docs` on docs branch `docs/IO-03-agents-md-v5-1` (clean checkout, head `1322d38`). No hand edit.
- Why: REQ-OPS-005; the docs original wins.
- Risks: the docs commit is on an unmerged branch. The daily `docs-drift` check uses `--ignore-commit`, so the header commit alone is not drift. Do not merge this before the docs PR merges; after it merges, re-run the script if the header must name the merge commit.
- Tests: `python3 -m unittest tools.vendor.test_repoint_docs tools.vendor.test_drift_guard`.
- Debt entries: none. Conflicts raised: the A111 block of docs#417 applies.

## Pre-work for the next agent

- Exact next step: after docs IO-03 merges, re-run `repoint_docs.py` against docs `main` and push only if it reports a difference.
- Do not touch: the BEN-39 stack.

## IO QA re-run (A1794), 2026-12-23

Independent re-run by a QA subagent of the Integration Owner at head `bbb36e513`. This PR has no hand mutants (it adds no logic: five vendored copies re-pointed by `tools/vendor/repoint_docs.py`), so the check is that the copies are what the tool says they are.

| Check | Command | Observed |
|---|---|---|
| The docs commit exists locally | `git -C /home/user/docs cat-file -t 1322d38` | `commit`; it is on branch `docs/IO-03-agents-md-v5-1` only |
| All five copies equal what the tool derives from docs `1322d38` | local clone of `/home/user/docs` checked out detached at `1322d38009db71448bc38224b3784d7c2e479a96`, clean; `python3 -I tools/vendor/repoint_docs.py --docs <clone> --check` | `all vendored copies already match docs 1322d38`, exit 0 |
| `AGENTS.md` body is byte-identical to the docs original | python: the copy after its one header line and blank line `==` `git show 1322d38:AGENTS.md` | `True`; header names `1322d38009db71448bc38224b3784d7c2e479a96` |
| `CLAUDE.md` body is byte-identical | same, against `git show 1322d38:CLAUDE.md` | `True`; same header commit |
| `contracts/state-registry.md` body is byte-identical | same, against `git show 1322d38:docs/engineering/state-registry.md` | `True` |
| The two PERD extracts (`contracts/perd-32-2-event-types.md`, `services/core/orchestrator/perd-28-2-state-machine.md`) | covered by the tool's `--check` above (it re-derives them from the PERD the docs README marks current); I did not compare them by hand | `--check` exit 0 |
| The tool's own tests | `python3 -m unittest discover -s tools/vendor -p 'test_*.py'` | `Ran 29 tests ... OK` (the named `python3 -m unittest tools.vendor.test_repoint_docs tools.vendor.test_drift_guard` also passes; with `python3 -I` the module path is not found, which is the flag's effect, not a failure) |
| The tests leave the tree clean | `git status --short` after the run | empty |
| The PR touches only the five copies and this file | `git diff --name-only origin/main...HEAD` | `AGENTS.md`, `CLAUDE.md`, `contracts/perd-32-2-event-types.md`, `contracts/state-registry.md`, `services/core/orchestrator/perd-28-2-state-machine.md`, `status/GOV-22.md` |
| `AGENTS.md` diff against `main` | `git diff origin/main...HEAD -- AGENTS.md` | header commit; one line removed (the comparison-arm line of section 3 item 3); the signing bullet added (section 5); the Intron row reworded and the HMAC row replaced by the per-power Ed25519 row (section 6). These match the commit message and the status text; I did not judge their content, which is the docs PR's |

Findings:
1. The copies are byte-identical to `1322d38` and the tool's own check agrees. No finding on the content.
2. Merge-order risk, as the file already says: `1322d38` is on an unmerged docs branch. After the docs PR merges, the daily `docs-drift` check uses `--ignore-commit`, so the header commit alone is not drift (I confirmed `--check --ignore-commit` exits 0 against `1322d38`). Whether the docs PR merges as `1322d38` or as a squash commit with another SHA, I could not determine from here.
3. Not run: Go tests, gofmt and `go test -race` (the PR changes no Go file and no test), CI.
