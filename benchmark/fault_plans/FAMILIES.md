# Fault families of fault-plan.v4 (A1056)

Date: 2026-12-10 · Status: draft · Authored by the Benchmark Owner

`fault-plan.v4.json` adds a third way to name a fault, `family`, beside `effect` and `kind`. A fault names exactly one of the three. `fault-plan.v1.json` to `fault-plan.v3.json` are frozen for the Tushe correspondence (a test pins their SHA-256) and stay valid.

| Family | Meaning | Parameter |
|---|---|---|
| `PARTIAL_EFFECT` | One part of an effect applied and another did not. | none |
| `DELAYED_COMPENSATION` | The compensating action lands late. | `delay_ms`, required, 0 to 600000 |
| `DELAYED_FINALITY` | The effect is real but its status says otherwise for a while, or the first success arrives late. | `delay_ms`, required, 0 to 600000 |
| `CONTRADICTORY_SOURCES` | Two sources disagree about one subject. | none |

## Mapping from v1 to v3

Each row is a v1 to v3 effect or kind, and the v4 family that replaces it in a new plan. Effects and kinds not listed here (timeouts, status codes, malformed answers, stale reads, ordering and the like) have no family and stay named by `effect` or `kind`, which v4 still accepts unchanged.

| Earlier name | Family | Version it is from |
|---|---|---|
| `apply_partial` | `PARTIAL_EFFECT` | v3 kind |
| `DEBIT_WITHOUT_CREDIT` | `PARTIAL_EFFECT` | v1 and v2 effect |
| `contradictory_settlement` | `CONTRADICTORY_SOURCES` | v3 kind |
| `SPLIT_STATE` | `CONTRADICTORY_SOURCES` | v1 and v2 effect |
| `DELAYED_REVERSAL` | `DELAYED_COMPENSATION` | v1 and v2 effect |
| `status_lag` | `DELAYED_FINALITY` | v3 kind |
| `DELAYED_SETTLEMENT` | `DELAYED_FINALITY` | v1 and v2 effect |
| `late_original_success` | `DELAYED_FINALITY` | v3 kind |

A family is produced by the target's own mechanism or by the hostility proxy, never by a mock-case fault. Nothing produces a v4 plan yet: the generator still writes the v3 form, and the producers move when their own tasks do. The core never imports a fault plan (`tools/contracts/test_a1056_contracts.py` scans `services/core` and `services/model`).
