# benchmark/policies

Date: 2026-12-06 · Status: one bench-only policy document (`fin.pol@3.2`) built and checked by a test; nothing else here

## What this is for

Some benchmark cases publish a new policy version in the middle of a run, to prove that publishing voids every unspent grant of an earlier version and that the execution reads again before it spends ("void and revalidate"). Those cases need a second policy version to publish. This folder holds it: a copy of the production fintech policy with only the version number changed, kept out of the pack so that the core never sees it. Everything here is SYNTHETIC (AGENT-25).

## Tasks and requirements

- BEN-10 – Case generator with the four mutation kinds; manifest records generator version and seed – tasks.csv says Done. The session note for this folder is `status/BEN-10-policy-3-2.md`.
- Rulings and requirements cited: A796 (interim, relayed), A791, OD-P-147, REQ-BEN-001, REQ-TST-006, INV-14, INV-26 (publishing a version voids unspent grants of an earlier one), AGENT-25.
- No task ID other than BEN-10 was found for this folder in tasks.csv, status/ or the code.

## What is done

- `fintech_v1_policy_3_2.json` is `fin.pol@3.2`: the production pack `packs/fintech_v1.json` with **only the version changed**, `policy.version` `3.1` to `3.2`, and nothing else. It is pack-shaped because `cmd/policypublish` reads the policy and the vocabulary from a pack file (`--pack-dir benchmark/policies --pack-file fintech_v1_policy_3_2.json`).
- `test_policy_3_2.py` proves the document equals the production pack except for the version, that the generator's `policy_publish` events name only `fin.pol@3.2`, that the document is not listed by the production manifest, that the core names no file of this folder, and that this README labels it SYNTHETIC and bench-only.

## What is not done

- The runner has no timeline kind that publishes a policy yet: `policy_publish_after_grant` needs a trigger the runner can place between the grant and the spend (see [benchmark/runner/README.md](../runner/README.md), "Policy publication").
- Only `fin.pol@3.2` is settled. Another version needs a new ruling.

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
- **Not a pack**: nothing here is listed by `packs/fintech/manifest.v3.json` or shipped in an image. The policy-publisher overlay of the bench stack gives the core this one file by a setting (`NOEMA_POLICY_PACK_FILES`, TRU-08), so that Trust can evaluate version 3.2 once it is published; until then the core only holds it. Packs are data and the core names no file of this folder (INV-14); `test_policy_3_2.py` checks both.
- `/benchmark/` is a protected path in `.github/CODEOWNERS`. A change to the production policy means this document is re-derived in the same change.
- Agents never change a threshold, TTL or provider default (REQ-AGT-005).

## What it needs

- The runner's side of a publication (a trigger between the grant and the spend), then a driver for `policy_publish_after_grant`.
- A new ruling if a policy version other than 3.2 is wanted.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| production pack | the policy this file copies | [packs/fintech_v1.json](../../packs/fintech_v1.json) |
| pack manifest | must never list this file | [packs/fintech/manifest.v3.json](../../packs/fintech/manifest.v3.json) |
| generator | its cases emit `policy_publish:fin.pol.v3.2` | [benchmark/generator/README.md](../generator/README.md) |
| runner | would drive the publication | [benchmark/runner/README.md](../runner/README.md) |
| bench-only publisher helper | allows exactly `fin.pol@3.2` | [services/core/cmd/policypublisher/README.md](../../services/core/cmd/policypublisher/README.md) |
| policy publish command | reads this file as a pack file | [services/core/cmd/policypublish/README.md](../../services/core/cmd/policypublish/README.md) |
| benchmark CI | runs `make bench-test` | [.github/workflows/benchmark.yml](../../.github/workflows/benchmark.yml) |
| CODEOWNERS | protects this path | [.github/CODEOWNERS](../../.github/CODEOWNERS) |

## How to run its tests

From the repository root: `python3 -m unittest benchmark.policies.test_policy_3_2`. `make bench-test` runs the whole benchmark suite (what `benchmark.yml` runs).

## Changelog

- **3.2 (29 Nov 2026, A796):** only the version changed from 3.1; the same rules (eight since A1255), the same conditions, effects and reason codes. The cases that publish it (`pol_publish_before_decision`, `pol_publish_after_grant`, `pol_outage_during_publish`, event `policy_publish:fin.pol.v3.2`) prove "void and revalidate", not a behaviour change: publishing a version voids every unspent grant of an earlier one (INV-26) and the execution re-reads. An explanation of such a case says nothing about an "old" or "stricter" policy.

- **24 Dec 2026:** the document is again a full copy of the pack but for the version. Its rules had followed the pack and its lists of capabilities and intent nodes had not, so `cmd/policypublish` refused it and no case ever met a policy that changed. A test now holds the rules to the document's own lists. The pinned SHA-256 moved with it (`deploy/compose/bench-policy-publisher.yml`, `netcheck/profiles.py`).

## Keeping it equal

`test_policy_3_2.py` loads `packs/fintech_v1.json` and this document and fails if they differ in anything but `policy.version`. When the production policy changes, this document is re-derived from it in the same change (a new version number for both). It is published for a run only by the bench-only policy-publisher helper, which allows exactly `fin.pol@3.2` (IL's, A796), and never by the runner.

## Sources and gaps

- Read: the earlier README, `test_policy_3_2.py`, `status/BEN-10-policy-3-2.md`, `benchmark/runner/README.md`, tasks.csv row BEN-10.
- `test_policy_3_2.py` reads this README and checks it contains the words SYNTHETIC, bench-only, `fin.pol@3.2`, 3.1 and "only the version"; all are kept.
- Not recorded: the helper's own behaviour; `cmd/policypublisher` was located, not read.
