# tools/ci

Date: 2026-12-06 · Status: built and in use; CI safeguard scripts, their tests and their canaries

## What this is for

This folder holds the small programs that guard the repository in CI. Each one checks a rule that the Source of Truth ([SoT](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md)) or the plan sets: pinned dependencies, no secrets in the repository, no cross-service files in an image, a traced pull request body, no leaked values in logs and the Record. The `safeguards`, `regression-link`, `sec07-nightly`, `bench-g1-stack` and `core` workflows call them. Most are Python standard library only. The one outside dependency is PyYAML, hash-pinned in `requirements.lock`. The two pinned scanners (gitleaks and syft) are downloaded by `install_tools.sh`.

## Tasks and requirements

- PLT-02 – CI pipeline: build, unit tests, secret scan, pinning, SBOM, codegen diff, image file list, environment references, PR trace – tasks.csv says Done
- PLT-05 – Secrets: file-mounted locally; `.env.example` lists names only – tasks.csv says In progress, blocked (the checkout-credential and workflow-permission checks here cite it)
- SEC-03 – Masking and redaction on every surface; leak-scanner stub (`leakscan.py`) – tasks.csv says In review, blocked
- SEC-07 – Scanners on logs, traces, API output, explanations and the Record (`scopescan.py`, `sec07_nightly.py`, `sec07/`) – tasks.csv says In progress, blocked
- AGT-01 – Task-card and PR templates; the CONFLICT block check in `check_pr_trace.py` – tasks.csv says In progress, blocked
- MEM-02 – Regression pipeline (`check_regression_link.py`) – tasks.csv says Done
- PERD REQs cited in the code: REQ-TST-005, REQ-SEC-007, REQ-AGT-001, REQ-AGT-003, REQ-SEC-003, REQ-SEC-004, REQ-MEM-002, REQ-BEN-006, REQ-AUD-003 (the G1 record-access check). SoT: AGENT-13, AGENT-25, AGENT-27 (cited in script headers).
- The G1 checks (`g1_leakscan.py`, `g1_record_access.py`) cite noema#436 and the G1 evidence items. They are used by BEN-05 (tasks.csv says In progress); the code does not name a task ID for them.
- Task IDs found only in `status/` notes: `status/PLT-02.md`, `status/PLT-05.md`, `status/SEC-07.md`, `status/MEM-02.md`.

## What is done

Each check below has a Python test beside it (`test_*.py`) and, where marked, a canary.

| Check | Script | Fails when |
|---|---|---|
| Dependency pins | `check_pins.py` | a Go module has no `go.sum`; a Python dependency lacks `==` or hashes; an npm version is not exact or has no lock; a Docker base image lacks a digest; an Action is not a full commit SHA |
| Image file list (R2) | `check_image_files.py` | an image carries files of another service |
| Environment references (R3) | `check_env_refs.py` | a workflow references another area's GitHub Environment |
| Secret names | `check_secret_refs.py` | a workflow reads `secrets.NAME` and `.env.example` does not list `NAME` (a trailing `*` covers a prefix; `GITHUB_TOKEN` is built in; a secret looked up by an expression fails) |
| Leak scanner (SEC-03) | `leakscan.py` | run on logs, traces, API output, stored text, explanations or Record dumps: digit runs of 5 or more, card numbers, secrets, or a seeded canary (REQ-SEC-003). Never prints a value. A scan that looked at nothing exits 2; a symlink, a gzip or a non-UTF-8 file is a finding; the fingerprint is a per-run salted HMAC. Known gaps: dot- or slash-split numbers, encoded forms, secrets with no secret word in the name |
| Cross-scope disclosure and planted leaks on every surface (SEC-07) | `scopescan.py`, `sec07_nightly.py`, `sec07/` | a value of one scope (a tenant, or one principal of a tenant) is on a surface of another; a leak of any kind on a real surface. Before every scan the driver plants a canary, an account number, a card number, an `api_key` value, a JWT-shaped value, a bearer token and another scope's token on every surface and requires each to be found; a miss is NOT RUN (exit 3), never clean. Counters are `noema_cross_scope_disclosure_total{surface}` and `noema_leak_scan_findings_total` |
| G1 leak scan and Record access (noema#436) | `g1_leakscan.py`, `g1_record_access.py`, `g1_leakscan.allow`, `g1_joblog.allow` | the leak scan finds a leak, or cannot show it can see a planted one (exit 3); the core's `RECORD_ACCESSED` log lines do not match the run's own request record |
| Persisted checkout credential (PLT-05) | `check_checkout_credentials.py` | any `actions/checkout` step under `.github/` lacks `persist-credentials: false`. Reads parsed YAML (`yamlload.py`), so no spelling hides it |
| Tushe administrator credential | `check_no_admin_in_workflows.py` | any YAML under `.github/` names the Tushe administrator secret or Environment, comments included (SEC-02, OD-16) |
| PR trace | `check_pr_trace.py` | the PR body lacks a task ID, a PERD `REQ-` ID or a SoT ID; or it starts a `CONFLICT DETECTED` block and a field of PERD REQ-AGT-003 is missing, empty or still the template placeholder. A body with no marker is not checked for conflicts |
| Regression link (MEM-02) | `check_regression_link.py` | a fix PR has no `Regression case: <ref>` line naming a benchmark case that exists in the checkout |
| Secret scan | gitleaks via `gitleaks_range.py` | a secret is in the commits of this change (`base..head`); config is `/.gitleaks.toml` |
| Workflow permissions (REQ-SEC-007) | `check_workflow_permissions.py` | a workflow has no top-level `permissions:` mapping, grants `write` outside `ALLOW_WRITE` (two reviewed issue filers), uses `pull_request_target`, or names `id-token` |
| No added file over 1 MB (A1106) | `check_added_file_size.py` | any commit of the change brings in (adds, renames, copies or grows) a new file over 1,000,000 bytes, even one a later commit removes (A1144); or the base cannot be read |
| No committed `rapid` counterexamples (A798) | `check_no_rapid_files.py` | a tracked file sits under `testdata/rapid/` and is not in the script's reviewed `BASELINE` |
| Docs-only skip (A770) | `docs_only.py` | not a failure check: prints `run=false` so heavy jobs skip when a pull request changes only `.md` or `status/` notes; safe by default |
| Component gate (A2207, A2208) | `changed_gate.py <event> <base> <regex>` | not a failure check: prints `run=false` for a pull request that changes only documentation (the `docs_only.py` rule) or nothing of the component's tree; every later step of the component workflow reads it, so a skipped job reports success. Tests: `test_ci_capacity_gates.py` |
| Cancel superseded runs (A2183, A2208) | `cancel_superseded.py [--dry-run] [PR \| all]` | not a failure check: run by `cancel-superseded.yml`; cancels the queued and running runs of a pull request's older heads unless the head's commit message says red, fail or `: test`. Tests: `test_cancel_superseded.py` |
| Go test shards | `go_shards.py`, `go_shard_weights.json` | not a failure check: splits the core's Go packages into balanced shards for `core.yml` |
| Tests on a real Temporal server (STM-04, A2164) | `temporal_gate.py` | in `core-temporal.yml`: a core test that names `NOEMA_TEST_TEMPORAL_ADDRESS` is absent from the log, skipped or failed; or `deploy/compose/docker-compose.yml` does not pin exactly one Temporal image |
| YAML parser (OD-P-95) | `yamlload.py`, `requirements.lock` | PyYAML 6.0.3, hash-pinned, `safe_load` semantics, refuses a repeated key; the two workflow checks fail when it is missing |
| SBOM | syft (CycloneDX JSON) | uploaded per image as an artifact by `safeguards.yml` |

`run_canaries.py` proves each check can fail. It points each check at its own folder under `canaries/` (see [canaries/README.md](canaries/README.md)). The fake secret is built at run time. `install_tools.sh` downloads gitleaks and syft from pinned releases and verifies their SHA-256.

Data-only folder: `sec07/` holds `registry.synthetic.json` (a synthetic scope registry) and `surfaces.selftest.json` (the five self-test surfaces). `sec07-nightly.yml` passes both to `sec07_nightly.py`. Nothing runs from it by itself.

## What is not done

- The scan of a persistent target's real surfaces for SEC-07 is "the next slice" (`.github/workflows/sec07-nightly.yml` header, `status/SEC-07.md`); the nightly run only does the probe on synthetic surfaces.
- `test_check_pr_conflict.py` runs in `safeguards.yml` (A973). `test_g1_record_access.py`, `test_reduce_compile_recordings_workflow.py` and `test_regression_link_workflow.py` also have no direct reference by file name; the last is run as part of `python3 -m unittest tools.ci.test_check_regression_link tools.ci.test_regression_link_workflow` in `safeguards.yml`.
- **Not enforced yet: oracle and fixture secrets only in `bench`.** No oracle or fixture credential has been issued, so `.env.example` lists none and the check lets no job read one. When it is issued, add the name to `.env.example` and the bench-only rule (a job-aware check, allowed only in a job with `environment: bench`) in the same pull request. A version was built in commit `803e027` of noema#29 and is in its history.
- Leak-scanner gaps stay open: dot- or slash-split numbers, encoded forms, secrets without a secret word in the name.

## Blockers and constraints

- `tools/ci/` and `.github/` are protected paths in `.github/CODEOWNERS`: both founders review. A pull request touching them is Tier 1 (AGENTS.md section 11).
- The leak scanner never prints a found value (REQ-SEC-003, AGENT-13). A scan that looked at nothing is never a pass.
- A check is never weakened to make a canary pass; canaries are excluded by pointing each check at its own folder.
- No new dependency without an [OPEN] entry (AGENT-14).
- Synthetic data only (AGENT-25).
- Checks that read workflows must use parsed YAML (`yamlload.py`), not regular expressions (OD-P-95, A283).

## What it needs

- The credential decision (OQ-09, PLT-05) before the bench-only secret rule can be built.
- A persistent target with real surfaces for the SEC-07 real-surface scan.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `canaries/` | One failing input per check, run by `run_canaries.py` | [canaries/README.md](canaries/README.md) |
| `safeguards.yml` | Main caller of most checks and tests | [safeguards.yml](../../.github/workflows/safeguards.yml) |
| `regression-link.yml` | Runs `check_regression_link.py` | [regression-link.yml](../../.github/workflows/regression-link.yml) |
| `sec07-nightly.yml` | Runs `sec07_nightly.py` every night | [sec07-nightly.yml](../../.github/workflows/sec07-nightly.yml) |
| `bench-g1-stack.yml` | Runs the G1 leak scan and Record access check | [bench-g1-stack.yml](../../.github/workflows/bench-g1-stack.yml) |
| `core.yml` | Uses `go_shards.py` | [core.yml](../../.github/workflows/core.yml) |
| `core-temporal.yml` | Uses `temporal_gate.py` | [core-temporal.yml](../../.github/workflows/core-temporal.yml) |
| `arch-lint.yml`, `contracts.yml`, `compose.yml` | Use `docs_only.py` | [arch-lint.yml](../../.github/workflows/arch-lint.yml) |
| `benchmark`, `compose-scripts`, `core`, `hostility-proxy`, `mock-case`, `model`, `standin`, `toolfacade`, `ui`, `webhook-relay` | Use `changed_gate.py` (one regex each) | [core.yml](../../.github/workflows/core.yml) |
| `cancel-superseded.yml` | The only workflow with `actions: write` (reviewed in `check_workflow_permissions.py`) | [cancel-superseded.yml](../../.github/workflows/cancel-superseded.yml) |
| Gitleaks config | Used by the secret scan | [.gitleaks.toml](../../.gitleaks.toml) |
| Pull request template | Read by the trace check's tests | [pull_request_template.md](../../.github/pull_request_template.md) |
| CODEOWNERS | Protection of this path | [CODEOWNERS](../../.github/CODEOWNERS) |
| Status notes | History of the tasks | [status/PLT-02.md](../../status/PLT-02.md) |

## How to run its tests

`safeguards.yml` runs each test as `python3 -I tools/ci/test_<name>.py`. For example:

```
python3 -I tools/ci/test_check_workflow_permissions.py
python3 -I tools/ci/run_canaries.py <path-to-gitleaks>
```

The full list is in [safeguards.yml](../../.github/workflows/safeguards.yml). I did not run them for this README.

## Sources and gaps

Read: the old README, every script header in this folder, `run_canaries.py`, `.github/workflows/safeguards.yml` and the other workflows that call it, `.github/CODEOWNERS`, `status/SEC-07.md`, tasks.csv rows. Gaps: the exact tasks for `g1_*` are not recorded in the code; tasks.csv says PLT-02 is Done while the old README listed items as not yet run (the pr-conflict tests). The old README said the `codegen-diff` job was disabled until CON-03; `safeguards.yml` now runs `make codegen-check` there, so that line was removed.
