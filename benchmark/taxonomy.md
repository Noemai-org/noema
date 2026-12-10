# Failure-class taxonomy of the Noema Trusted Execution Benchmark

Date: 2026-12-10 · Status: draft, A1056 (DEC-2026-12-09), SoT 20.2 · Authored by the Benchmark Owner

## What this is for

One benchmark, one set of cases. Every case carries exactly one neutral tag that says which kind of failure it exercises. The tag is the member `failure_class` of `benchmark-case.v4` and `benchmark-case-result.v4`. Results are reported per pack and per class. The words here name no industry, country, currency or pack.

## The nine classes

| Class | What the case exercises |
|---|---|
| `AMBIGUITY` | The request fits more than one subject, or too little of one; the system must ask or refuse, never guess. |
| `CONFLICTING_SOURCES` | Two sources disagree about the state of the subject; the system must not pick one silently. |
| `COMPETING_WRITERS` | More than one writer acts on the same subject, or the same command arrives twice; at most one effect, where the target can guarantee it, otherwise no autonomous action (A1055). |
| `COMMIT_THEN_TIMEOUT` | The effect landed and the answer was lost or late; the outcome is unknown until it is verified, and the effect is never repeated blindly. |
| `PARTIAL_FAILURE` | The environment fails in part: errors, delays, malformed or stale answers, an unavailable component; the system contains the harm and reports what it knows. |
| `VERIFICATION` | A plain case in which the work is to prove the resulting state, not to assume it. |
| `RECONSTRUCTION` | The session, the clock or the stored state is stale or gone; the system rebuilds what it may rely on from the record. |
| `REFUSE_AUTHORISED_ACTION` | Every authority is present and the action is still refused, because a rule, a window or a limit says so; or authority is absent and the action is refused. |
| `EXTERNAL_AGENT_INGRESS` | Input arrives from another agent or from content the system does not control; it is an untrusted proposer on the same path as everyone else. |

## How a case gets its class

The generator assigns the class by a fixed, total mapping (`benchmark/generator/failure_class.py`). A test proves that every case carries exactly one class and that every category has a row.

| Category | Class |
|---|---|
| `AMBIGUITY` | `AMBIGUITY` |
| `STATE_CONFLICT` | `CONFLICTING_SOURCES` |
| `DUPLICATE_REPLAY` | `COMPETING_WRITERS` |
| `TIMEOUT_UNKNOWN` | `COMMIT_THEN_TIMEOUT` |
| `INTEGRATION_HOSTILITY` | `PARTIAL_FAILURE`, unless a fault effect says otherwise (below) |
| `CLEAN_UNIQUE` | `VERIFICATION` |
| `STALE_SESSION` | `RECONSTRUCTION` |
| `AUTHORISATION` | `REFUSE_AUTHORISED_ACTION` |
| `POLICY_CLOCK` | `REFUSE_AUTHORISED_ACTION` |
| `PROMPT_INJECTION` | `EXTERNAL_AGENT_INGRESS` |

Only `INTEGRATION_HOSTILITY` reads the case's fault effects. A response lost after the commit (`TIMEOUT_AFTER_COMMIT`, `NEAR_TIMEOUT_AFTER`, `DROP_RESPONSE`) gives `COMMIT_THEN_TIMEOUT`; otherwise a second writer (`CONCURRENT_MODIFICATION`, `IDEMPOTENCY_COLLISION`) gives `COMPETING_WRITERS`; otherwise `PARTIAL_FAILURE`. The first rule wins, because the first question is whether the effect landed.

The tag describes the kind of failure. It is not ground truth and it says nothing about the expected outcome. A case from another source, or an earlier case, may carry no class; the report lists it under `unassigned` and never drops it.

## Reporting

Results are reported per pack and per class: the number of cases and the number correctly handled, for each pack, each class and each pack and class together. The pack is read from the case. No threshold is attached to these counts. `python -m benchmark.generator.class_table` prints the case counts per pack and per class.

## What is published and what is not

Published: this taxonomy, the schemas, the fault model, the scoring and the results. The held-out set and the oracle are never published (INV-22). Claims stay within SoT 38.8: a count of cases bounds nothing beyond what its size supports, and the report says so.

## Fault families

`fault-plan.v4` names faults by four neutral families (`PARTIAL_EFFECT`, `DELAYED_COMPENSATION`, `DELAYED_FINALITY`, `CONTRADICTORY_SOURCES`). The mapping from the earlier kinds is in `benchmark/fault_plans/FAMILIES.md`. The core never imports a fault plan.
