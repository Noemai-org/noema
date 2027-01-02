# BEN-36 · the soak-write qualification record: what exists, what is missing (BO1, 2026-12-29, A2381)

Nothing here is a qualification. No record below is signed, posted or valid. SYNTHETIC.

## The finding (the soak's connector is `gwsyn`, not Fineract)
The 3,000-write soak ([#1914](https://github.com/Noemai-org/noema/pull/1914), BEN-36) writes through the three governed writes of the benchmark pack `packs/benchmark/gwsyn_v1.json`. Each is bound by `adapter_binding` to the native synthetic connector `gwsyn` (`adapters/gwsyn/binding.json`), not to Apache Fineract. The tier gate finds a record by (connector_id, command).

## What exists (checked at the bundle head)
| Piece | Where | State |
|---|---|---|
| Record format | `contracts/schemas/connector-qualification-record.v1.json`; required: `schema_version`, `connector_id`, `command`, `tier`, `qualified_at`, `valid_until`, `absence_conditions`, `missing_guarantees`, `kit_run_sha256`, `sig` | exists |
| Unsigned-record driver | `benchmark/connector_kit/qualify_gwsyn.py` (BEN-36, on `main`; `status/BEN-36-gwsyn-binding.md`) | exists; writes `signed: false`, `posted: []`; refuses any `sig`; has no way to post |
| A measurement | `status/BEN-36-gwsyn-binding.md`: reverse_failed_entry tier A (min A), place_hold A (min B), update_channel B (min B, `UNFENCED_OTHER_WRITERS`) | recorded by the earlier session, local, unsigned; NOT re-measured here |
| Signed record for `gwsyn` | none found in the repo or open PRs | missing |

## Why I did not draft the record file
`python -m benchmark.connector_kit.qualify_gwsyn --out FILE` needs `go` and PostgreSQL server binaries run as a non-root user. This container is root with PostgreSQL 16; a run as `nobody` was stopped by file permissions on the built synthetic target. I will not hand-write a tier or a `kit_run_sha256`: both must come from a real kit run (REQ-TST-012; the tier is never an argument).

## Exactly what the soak needs, and who decides
1. A kit run of `qualify_gwsyn` in CI or a non-root shell (anyone; the command is above). It produces the three unsigned records with `kit_run_sha256`. [EL or any non-root run]
2. A signed post of each record through the ops process for tenant `ten_gwsynbench`, after the decision record DEC-2026-12-28-gwsyn-adapter-binding (docs#466) merges and SEC-21 ([#1853](https://github.com/Noemai-org/noema/pull/1853)) settles. The signing key and the person who posts are not an agent's. [EL or a cleared person; Founder for the key]
3. The `attestations` field (minor version 1.1: a named person vouches for what the kit does not measure) for `update_channel` (`UNFENCED_OTHER_WRITERS`), if the Founder wants that write qualified. [Founder decides; EL names the person]

Until step 2, the tier gate has no record for any `gwsyn` write and refuses it (`errTierUnbound`, fail closed). That is the right refusal, and the soak stays a DRY RUN.
