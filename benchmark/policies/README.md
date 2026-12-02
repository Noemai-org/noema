# benchmark/policies

Bench-only policy documents (A796, interim, relayed; OD-P-147). **SYNTHETIC** (AGENT-25). **Not a pack**: nothing here is listed by `packs/fintech/manifest.v1.json`, loaded by the core or shipped in an image. Packs are data and the core names no file of this folder (INV-14); a test (`test_policy_3_2.py`) checks both.

| File | What it is |
|---|---|
| `fintech_v1_policy_3_2.json` | `fin.pol@3.2`: the production pack `packs/fintech_v1.json` with **only the version changed**, `policy.version` `3.1` to `3.2`, and nothing else. It is a pack-shaped file because `cmd/policypublish` reads the policy and the vocabulary from a pack file (`--pack-dir benchmark/policies --pack-file fintech_v1_policy_3_2.json`). |

## Changelog

- **3.2 (29 Nov 2026, A796):** only the version changed from 3.1; the same seven rules, the same conditions, effects and reason codes. The cases that publish it (`pol_publish_before_decision`, `pol_publish_after_grant`, `pol_outage_during_publish`, event `policy_publish:fin.pol.v3.2`) prove "void and revalidate", not a behaviour change: publishing a version voids every unspent grant of an earlier one (INV-26) and the execution re-reads. An explanation of such a case says nothing about an "old" or "stricter" policy.

## Keeping it equal

`test_policy_3_2.py` loads `packs/fintech_v1.json` and this document and fails if they differ in anything but `policy.version`. When the production policy changes, this document is re-derived from it in the same change (a new version number for both). It is published for a run only by the bench-only policy-publisher helper, which allows exactly `fin.pol@3.2` (IL's, A796), and never by the runner.
