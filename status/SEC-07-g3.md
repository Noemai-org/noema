# SEC-07 · scanners for G3

# Session 2026-12-26 · SEC-07 · BO1: the G3 scanner log (A2292)

## Audit (AGENTS 3a), at origin/main
| G3 "Scanners clean" (logs: chaos and scanner logs) | What `main` satisfies | Missing |
|---|---|---|
| Scanners | per-PR gitleaks over the change (`safeguards.yml`), canaries (`run_canaries.py`), `sec07-nightly.yml` planted-leak probe, pins, env/secret refs, permissions, neutrality guard | one dispatchable run that records every scanner over the whole history as one log |
| Real-surface scan of a persistent target | not built (SEC-07 slice 2, needs a persistent stack) | stays open |
Overlap (3b): none open on `tools/ci/g3_scanners*` or `g3-scanners.yml`.

## Session summary
- What changed: `tools/ci/g3_scanners.py` (+ 6 tests), `.github/workflows/g3-scanners.yml` (dispatch only).
- Why: G3 evidence; a finding or a scanner that did not start is never clean.
- Local run (full history, pinned gitleaks 8.29.1 installed by `install_tools.sh`): nine steps CLEAN. A local run is not a check-run link.
- Not done: the scan of a persistent target's real surfaces; no new scanner added (AGENT-14). Tier 1 paths (`.github/`, `tools/ci/`): SR reads.
- Tests: REQ-SEC-003; red `8d4548d11`; mypy --strict clean.

## Pre-work for the next agent
- Exact next step: dispatch `g3-scanners`, attach the run link to the G3 record.

# Session 2026-12-27 · SEC-07 · BO1 fork: SR2's findings on noema#1921 (A2323)

## SR2 findings, each with its fix and evidence
| SR2 | Finding | Fix | Evidence |
|---|---|---|---|
| 1 | the workflow can never be CLEAN: PyYAML is not installed | `g3-scanners.yml` installs `tools/ci/requirements.lock` with `--require-hashes`, as `safeguards.yml` does | workflow step; the step's script names the failure when PyYAML is missing |
| 2 | a vulnerable dependency and insecure code read CLEAN | `g3_scanners.ABSENT`: `dependency-vulnerability-scan` and `static-code-security-scan` are NOT_RUN rows in every log, so the verdict is never CLEAN and the job is red until a scanner exists. No scanner is added (AGENT-14). | `Aggregator.test_the_two_scans_the_repository_does_not_have_keep_the_verdict_off_clean`; mutant "no absent scans" killed |
| 3 | CLEAN after scanning nothing | `g3_secret_guard.py`: NOT_RUN for a shallow clone, an unreadable repository, an error line, a missing or different commit count; CLEAN only when gitleaks scanned exactly `git rev-list --count HEAD` commits | `SecretScan` tests (7); five mutants killed |
| 4 | `checks` red: test not wired | wired in the earlier push; `test_g3_planted_faults.py` is wired now with `GITLEAKS` | `test_safeguards_wires_every_ci_test` passes |
| 5 | NOT_RUN unreachable | `result_of`: exit 0 CLEAN, 1 FINDINGS, anything else (2, 3, a missing script) NOT_RUN | `test_exit_codes_map_0_clean_1_findings_anything_else_not_run` |
| 6 | probe named like a scan; no SHA or versions; 4 steps droppable | step renamed `planted-leak-probe-selftest`; the log carries the commit, the gitleaks version and Python's; the test pins all nine default step names | `test_the_log_names_the_commit_and_the_scanner_versions`, `test_every_default_step_is_named_...` |

## A2323: each step shown red with its fault, then green without it (`tools/ci/test_g3_planted_faults.py`, real scripts, real pinned gitleaks)
secret-scan: a secret committed then deleted -> exit 1, token never printed; a shallow clone with a secret one commit back, GIT_DIR nowhere, a blind scanner, a partial scan and an error line -> exit 3. dependency-pins: unpinned action / unpinned Python dependency -> 1, pinned -> 0.
workflow-secret-refs: unlisted secret -> 1, listed -> 0. workflow-env-refs: another area's environment -> 1. workflow-permissions: `write-all` -> 1, `contents: read` -> 0. no-rapid-files: a committed `testdata/rapid` file -> 1, removed -> 0. planted-canaries: a blind scanner -> nonzero, the real one -> 0.
Not re-proven here: `neutrality-guard` (its own tests, not this PR's check) and `planted-leak-probe-selftest` (its own `test_sec07_nightly.py`).
Hand mutants killed (8): no shallow check, no count equality, no error-line check, no count-present check, exit 3 read as findings, no absent scans, a leak read as clean, a scan one commit short.

## Not done
- A real dependency-vulnerability scan and a code-security scan: need a scanner the founders approve (AGENT-14); an [OPEN] entry belongs in docs/open-decisions.md (the `docs` repository; not edited from here).
- The red and green CI run links: red `fde5a3688`, green below (filled when the runs finish).

# Session 2026-12-28 · SEC-07 · BO1: review sweep on noema#1921

Merged `origin/main` (no logic change). Finding table at the current head:

| Finding (reviewer, date) | State at the head | Resolution |
|---|---|---|
| SR2 12-26, 1 to 6 | fixed (SR2 confirmed 12-27 09:51 and 17:45) | table above |
| SR2 12-27 09:51, new 1: the secret scan can never be CLEAN (gitleaks does not count merge commits) | fixed | red `48dd25da0` (`test_a_history_with_a_merge_commit_is_clean_not_not_run`: `NOT_RUN: gitleaks scanned 4 commits and the history of HEAD holds 5`, plus a leak inside a merged branch is still found); green: `g3_secret_guard.py` counts `git rev-list --count --no-merges HEAD`; mutant (drop `--no-merges`) is the red itself; 21 tests pass locally with the pinned gitleaks 8.29.1 |
| SR2 new 2 (non-blocking): `neutrality-guard` is recorded CLEAN while it prints a baseline-compared count; no planted-fault test for it or the probe self-test | answered, not changed: both tools have their own tests (named above); this PR does not own the baseline rule | follow-up owner: whoever owns `neutrality_guard.py` |
| SR2 condition 2: `main` must compile | closed by #1946; this branch merged main | CI: 32 of 32 green at `e7fbba51f` |
| SR2 condition 3: dispatch `g3-scanners` once after merge | OPEN: BO1, after merge (a new dispatch workflow cannot run from a branch) | none yet |
| SR2 condition 4: stale PR body and status | fixed in this session | PR body, this file |
| Codex 12-27 00:35 and 10:46 | answered: scanners and gitleaks are pinned, `permissions: contents: read`, full history is checked and a shallow, missing or partial scan is NOT_RUN; a protected-environment dispatch is the post-merge step above | status above |
| SR 12-27 20:44 | counting read not yet at this head | OPEN: SR |

The scanners themselves (dependency-vulnerability and static code-security) still need Founder approval (AGENT-14): OPEN: Founder (on the Founder list, not asked again). Until then the job is red by design: the verdict is NOT_RUN, never CLEAN.

# Session 2026-12-28 · SEC-07 · Founder order (BO1)

The pinned scanner tools, as `tools/ci/install_tools.sh` installs them (each downloaded and checked against a SHA-256 before use):

| Tool | Pin | SHA-256 of the release archive | What `g3-scanners` uses it for |
|---|---|---|---|
| gitleaks | v8.29.1, `gitleaks_8.29.1_linux_x64.tar.gz` | `e4eb209d04e20339d77122a3bdf9cd41351255cfb27ebcb75e85325e04f88924` | the secret scan over the whole history |
| syft | v1.9.0, `syft_1.9.0_linux_amd64.tar.gz` | `4c7db3f86a7cd86997fc37da412ac4c6031bb8d0a319a0b152791e53cd240ac4` | installed by the same script; it builds an SBOM and is not a vulnerability scanner, so it does not stand in for the dependency scan |

The two scanners the job still cannot run, and the reason: a dependency-vulnerability scanner and a static code-security scanner are a **new dependency**; AGENT-14 requires an [OPEN] entry and approval, so none is added here. The job records both as NOT_RUN and stays red by design. **Needs approval (Founder).**

Attacked before marking it Ready (point 5 of the order):
- A history with merge commits is CLEAN only because the count excludes merges as gitleaks does (red `48dd25da0`); a leak inside a merged branch is still found.
- A shallow clone, a missing gitleaks and a partial scan are NOT_RUN, never CLEAN (the existing tests cover each).
- Could the job go green with the two missing scanners absent? No: each is its own row and a missing one is NOT_RUN, which makes the job red.
- Not covered: `neutrality-guard` has no planted-fault test of its own (SR2, non-blocking; owner: its owner). Not run here: the secret tests need the pinned gitleaks, which is not installed in this environment.

# Session 2026-12-29 · SEC-07 (A2403: the two scanners named)

## Session summary
- What changed ([noema#1921](https://github.com/Noemai-org/noema/pull/1921)): OSV-Scanner v2.8.1 (dependency vulnerabilities) and gosec v2.31.0 (static code security) are pinned in `tools/ci/install_tools.sh` by SHA-256 and run by `g3-scanners`, each with a planted-fault self-test row. Red `b58767a4d` (tests only), green `46fc90b7b`.
- Chosen because both work on a private repository with no account, no token and no upload of source. OSV-Scanner (Apache-2.0) runs with `--offline-vulnerabilities --download-offline-databases`: it fetches the public advisory database (Go and npm zips) from `osv-vulnerabilities.storage.googleapis.com` and matches package names and versions locally. gosec (Apache-2.0) is one static binary that reads Go source locally and uses no network of its own (it needs the module sources the Go toolchain already fetches from the Go module proxy). Rejected: Semgrep (a Python package tree whose every wheel would need a hash, and rules are either registry rules over the network or ones we would write), bandit (Python only; the core is Go).
- Hashes were computed by downloading the release files and compared with the projects' published checksum files: `osv-scanner_linux_amd64` 57f5f728d1d2e5fe74c38e9e900d3ce707316b206360cfc3a798eb997d183b1f (v2.8.1, `osv-scanner_SHA256SUMS`), `gosec_2.31.0_linux_amd64.tar.gz` 2b7a0a078ae4a524459181d8eec8fb993a171c6038ffc9c0b3e8d2223f0e5cf0 (v2.31.0, `gosec_2.31.0_checksums.txt`). The real install script ran end to end with four `OK` checks.
- Real findings, local run at this head (not a check-run link): OSV-Scanner finds 74 advisories in `services/core/go.mod` (for example grpc, x/net, x/crypto, pgx, grpc-gateway) and 8 in each of five `synthetic/*` modules (Go toolchain); `services/model` and `ui` lockfiles show none at this date, and `services/model/pyproject.toml` has no lockfile so no Python package is scanned. gosec finds 115 issues in 11 Go modules (services/core 84, hostility proxy 13, others 18). The `g3-scanners` job is therefore red with FINDINGS. Nothing was fixed or suppressed here: upgrading a dependency or clearing a finding is another task.
- Risks, and how they are contained: the job reads no secret and has `contents: read` only (test); OSV-Scanner reaches one Google storage host for the database; Go module download in gosec setup reaches the Go module proxy; if the database cannot be fetched the scan is NOT_RUN, never clean.
- Tests added: `tools/ci/test_g3_code_scans.py` (15: exact four-tool list, pins, a wrong hash refused for each new tool, no secret and read-only permissions, scan flags read-only and offline, exit-code mapping, planted vulnerable dependency and insecure pattern found and clean trees clean, no package or module is NOT_RUN, a blind scanner fails the self-test); wired in `safeguards.yml`.
- Attacked: 7 hand mutants (online scan, exit 128 as ok, package errors ignored, findings ignored, checksum removed, hash one character off, write permission) all caught.

## Pre-work for the next agent
- Exact next step: the Founder confirms the named tools with one line, "scanners as named" (AGENT-14); then SR reads `.github/` and `tools/ci/`; then one dispatch of `g3-scanners` after merge.
- Open questions (owner): who fixes the 74 dependency advisories and 115 gosec findings, and whether any is a documented exception (Founder, SR); Python dependency scan needs a lockfile for `services/model` (EL).
- Files to read first: `tools/ci/g3_code_scans.py`, `tools/ci/install_tools.sh`, `tools/ci/test_g3_code_scans.py`.
- Do not touch: the pinned hashes without redoing the download and the comparison with the published checksum file.
