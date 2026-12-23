# tools/ci/canaries

Date: 2026-12-06 · Status: built; data-only inputs that make each CI check fail on purpose

## What this is for

A safety check that never fails proves nothing. Each subfolder here is a small bad input for one check in [`tools/ci`](../README.md). `run_canaries.py` points the check at its folder and requires that the check fails, and fails for its own stated reason. These folders hold data only (workflow YAML, a listing, a PR body, a manifest). They have no code and no README of their own. No real secret is stored; the fake secret for the gitleaks canary is built at run time.

## Tasks and requirements

- PLT-02 – CI pipeline and its canaries – tasks.csv says Done
- AGT-01 – the `pr_trace_conflict_without_fields` canary – tasks.csv says In progress, blocked
- PLT-05 – the `checkout_persists_credentials` canary (the check cites it) – tasks.csv says In progress, blocked
- REQ-SEC-007, REQ-TST-005, REQ-AGT-001, REQ-AGT-003 (cited by the checks they exercise)

## What is done

| Folder | Check it must fail | Contents |
|---|---|---|
| `pr_trace_missing_ids/` | `check_pr_trace.py` (no task, REQ or SoT ID) | `body.md` |
| `pr_trace_conflict_without_fields/` | `check_pr_trace.py` (CONFLICT DETECTED with empty fields) | `body.md` |
| `pins_unpinned_dependency/` | `check_pins.py` | `pyproject.toml` |
| `image_cross_service/` | `check_image_files.py` (core and model listings) | `core.listing`, `model.listing` |
| `secret_not_in_example/` | `check_secret_refs.py` | `workflows/model.yml`, `env.example` |
| `checkout_persists_credentials/` | `check_checkout_credentials.py` | `workflows/job.yml` |
| `env_cross_reference/` | `check_env_refs.py` | `workflows/model.yml` |
| `workflow_over_permissive/` | `check_workflow_permissions.py` | `workflows/job.yml` |

There is also a test-only secret canary for gitleaks. It is made in a temporary directory by `run_canaries.py`, not stored here.

## What is not done

No canary exists for `check_no_admin_in_workflows.py`, `check_no_rapid_files.py` or `leakscan.py` in this folder. Those have their own unit tests in `tools/ci` instead (`test_check_no_admin_in_workflows.py`, `test_check_no_rapid_files.py`, `test_leakscan.py`), and `leakscan.py` is probed by planted leaks in `sec07_nightly.py`.

## Blockers and constraints

- `tools/ci/` is a protected path (`.github/CODEOWNERS`, both founders).
- A canary must fail for its own reason; never weaken a check to make one pass.
- Synthetic data only (AGENT-25).

## What it needs

Nothing outstanding. A new check in `tools/ci` needs its canary added here and a case in `run_canaries.py`.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `tools/ci` | Parent; its checks read these folders | [README](../README.md) |
| `run_canaries.py` | The harness that runs them | [run_canaries.py](../run_canaries.py) |
| `safeguards.yml` | Runs the harness | [safeguards.yml](../../../.github/workflows/safeguards.yml) |

## How to run its tests

```
python3 -I tools/ci/run_canaries.py <path-to-gitleaks>
```

This is the form `safeguards.yml` uses; I did not run it.

## Sources and gaps

Read: `run_canaries.py`, the folder listing, `safeguards.yml`. Gaps: none known.
