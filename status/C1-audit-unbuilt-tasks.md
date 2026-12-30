# C1 audit of the tasks that were still open in C1's own list (AGENTS section 3a)

Date: 2026-12-30 · Owner: C1 · Status: written against `origin/main` `0a18483b6` (fetched 2026-12-30). Order: standing orders of 30 Dec 2026, C1 item 4: "write an audit table for each and hand the unbuilt ones to BO1, IO or BO2". SYNTHETIC: no data. `tasks.csv` status is the Steward's and is not edited here.

**Result: nothing is left to hand over.** Every done-when item below is already on `main` or its pull request was closed by order. I built nothing in this audit and I hand nothing over.

## C1 task "GW1 acct": swap case 8, the A1364 pack data, D1 to D6, the drivers for cases 7, 8 and 9, the per-pack recordings (A1362), the `status/GW1.md` section

| Done-when item | What `main` already satisfies | Missing |
|---|---|---|
| The acct pack data (A1364, A1363 sealed contact value) | `packs/acct/` on `main`: `manifest.v3.json`, `limits/governed_write_limits.json`, `limits/sealed_facts.json`, `limits/trust_limits.json`, `labels/packet_labels.json`, `evidence_mapping`, `recon_rules`, `explanation`, `templates/en-NG.json` and `en-NG.forbidden.json`, `graph`, `lexicons`; `packs/acct_v1.json` | none found |
| D1 (`packcheck` refuses acct for lack of a governed-write limits file and packet labels) | `packs/acct/limits/governed_write_limits.json` and `packs/acct/labels/packet_labels.json` exist; the default (a) was ruled by A1372 (`status/GW1.md`, line 345) | none |
| D2 to D6 (`new_value` slot, policy publication, `allowed_under_freeze`, connector ref pattern, optional `value_hash`) | each default is written with its invalidating evidence in `status/GW1.md` lines 414 to 419 and was in force through the GW1 runs; the acct cases ran in `gw1-run-58` (10 of 10 complete) and `gw1-run-101` (ten cases identical across both legs, `status/GW1.md` line 906) | I did not re-read a ruling for each of D2 to D6; they stay NON-CANONICAL defaults until the Architect rules, which is the Architect's, not a build |
| Drivers for cases 7, 8, 9 and the swap (hold, outside write, release) | `benchmark/runner/drivers.py`, `governed_world.py`, `governed_events.py`, `approval_channel.py`; `benchmark/generator/generate.py`, `test_gw1_cases.py`, `test_gw1_v2.py`; the GW1 hand-over of C1 to EL (`status/GW1.md` line 823 onward) says no further work from C1 is needed | none |
| Per-pack recordings (A1362) for `acct@1.0.0` | `services/model/tests/fixtures/replay/compile-gh50109646721/` (manifest names `acct@1.0.0`, 5 recordings, run 2026-12-17, SYNTHETIC), added by commit `335cf0c61` (UND-GW1); `benchmark/replay/gw1_acct_inputs.py`, `gw1_acct_canonical_inputs.json` and `test_gw1_acct_inputs.py` | none |
| The `status/GW1.md` section | sections of 2026-12-16 to 2026-12-19 in `status/GW1.md` (acct path, first to seventh stretch, A1425, A1443, A1451, A1524, A1539, the hand-over to EL) | none |

Recommendation: close the task. The vocabulary of those sessions ("customer", "case") is retired by standing order 13; the retired words are history in a status file and are not edited.

## C1 tasks "CI capacity" (a superseded run is cancelled, a red commit's run is not; a docs-only push skips the heavy jobs; a fault_plans-only change runs the hostility proxy; a docs-only push leaves every check green or skipped, none pending)

| Done-when item | What `main` already satisfies | Missing |
|---|---|---|
| A superseded run is cancelled, a red commit's run is not (A2183, A1737, A770) | `.github/workflows/cancel-superseded.yml`; the decision `tools/ci/cancel_superseded.py`; tests `tools/ci/test_cancel_superseded.py` (`test_a_red_a_failing_test_and_a_test_commit_are_protected`, `test_the_run_of_a_red_commit_is_not_cancelled`, `test_it_cancels_the_older_runs_and_spares_the_red_and_the_live_head`); added by `12f6ad960` (on `main`) | none |
| A docs-only push skips the heavy jobs; code, contracts, packs, migrations, deploy and `.github` always run them (A2207, A2208 items 2 to 4) | `tools/ci/docs_only.py` (`CODE_TREES`), `tools/ci/changed_gate.py`; tests `tools/ci/test_ci_capacity_gates.py` (`test_a_docs_only_push_skips`, `test_a_code_contract_pack_or_migration_change_runs`, `test_the_core_tests_never_skip_on_code_contracts_packs_migrations_deploy_or_github`) | none |
| A change only under `benchmark/fault_plans/` runs the hostility proxy (A2205) | `.github/workflows/hostility-proxy.yml` asks `changed_gate.py` with a pattern that includes `benchmark/fault_plans/`; test `test_a_fault_plans_only_change_runs_the_hostility_proxy_workflow` and `test_markdown_in_the_fault_plans_tree_is_checked_content` | none |
| A docs-only push on a green code head leaves every check green or skipped, none pending, observed in CI | observed on [noema#1956](https://github.com/Noemai-org/noema/pull/1956) at head `366b48b05` (8 files under `docs/`, 1 under `status/`): 22 completed/success, 13 completed/skipped, 0 queued or pending, read from the check-runs API on 2026-12-30 (commit dated 2026-12-28, after `12f6ad960` of 2026-12-25) | none. One observation, not a guarantee: a pull request whose runner queue is full shows `queued` until a runner frees; that is capacity, not the gate |
| Core test shards balanced on measured seconds (the sibling work) | [noema#1951](https://github.com/Noemai-org/noema/pull/1951) merged (`tools/ci/go_shards.py`, `go_shard_weights.json`) | none |

Recommendation: close #38 to #41. Nothing is handed to IO.

## C1 task "#1464 exempt by number" (A1148 item 1)

| Done-when item | What `main` already satisfies | Missing |
|---|---|---|
| `core-frozen-diff` exempts [noema#1464](https://github.com/Noemai-org/noema/pull/1464) by number | `tools/ci/core_frozen_exemptions.json` has the entry `"1464"`, ruling `A1148`, reason "the connector and the core code depend on each other" | none |
| [noema#1464](https://github.com/Noemai-org/noema/pull/1464) merged | it is **closed, not merged** (HO, 2026-12-28, on the Founder's order: 5187 commits behind `main`, it edits code `main` deleted, its base [EVD-07, noema#1466] closed on 2026-12-23; SR2 NOT READY at `4611b274d`); HO's audit of its findings A1, A3, A4, D7 against `main` is in its closing comment | nothing for C1. Whether a finding is re-cut is HO's decision in that comment |

Recommendation: close #28. The exemption entry stays (it is by number, "this pull request only", and harmless once the pull request is closed); removing it is a `tools/ci` change that is not worth a Tier 1 pull request.

## What I did not check
- I did not re-run the `gw1` suite or any bench workflow: those need the benchmark stack and a Founder dispatch.
- I did not read the oracle or the held-out set (INV-22).
- I did not verify that the older tasks #19 to #36 of C1's list are merged one by one; they were completed in earlier sessions with their pull requests.
