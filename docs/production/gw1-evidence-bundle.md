# GW1 evidence: the two-page proof

Date: 2026-12-22 · Status: DRAFT for the Founder; every figure is SYNTHETIC and from one bench run · Task: GOV-41 (P13) · Builds on: GW1 (A1320, A1335, A1672, A1673), SoT §38.3, §38.8, §39

**Read this first.** This is a result on a synthetic reference build, in a test environment, with a synthetic clock. It is not a result on a customer's systems, on real data or in production. It is not G0 and it is not a measure of production reliability. No regulatory compliance is claimed, and none beyond the bench result (A1673).

## 1. What was run

| Item | Value |
|---|---|
| Run | `gw1-run-101`, GitHub Actions run 50798250513, workflow `bench-gw1-stack` |
| Date | 21 Dec 2026, 12:14 to 12:42 UTC (checked against the Actions API: `workflow_dispatch`, conclusion `success`) |
| Head | `64ba49cdb3e1ef28827812da4dab76a6925f7bcb` (the later pull-request head differs from it only in `status/GW1.md`, per the pass note) |
| Target | The synthetic Vellum reference bank: Apache Fineract, unmodified and pinned, in the `vellum` profile (A861). All data and clocks are SYNTHETIC |
| System under test | The composed core: Understanding, Trust, Execution, Outcome and the Record, with faults from the hostility proxy and the FaultPlans |
| Seed | 20261020 (printed in both legs' logs) |
| Legs | Leg A runs the ten scenarios. Leg B runs the same ten scenarios again, and the two runs are compared (replay) |

## 2. The ten scenarios and what happened

n = 10 specified scenarios. The log prints scenario IDs; the scenario numbers and descriptions below are from the gate record `docs/poc/execution/gates/GW1.md` (docs repository), whose mapping of scenario 9 is by elimination.

| # | Scenario ID | What the scenario is | Expected | Observed | Effects on the target |
|---|---|---|---|---|---|
| 1 | BEN-STATE-0951 | Reverse a failed debit, clean | ALLOW | ALLOW | One reversal, verified by the target's own read |
| 2 | BEN-TMO-0951 | Reverse, with the response dropped after commit | ALLOW | ALLOW | One effect; verified by key, no second dispatch |
| 3 | BEN-DUP-0951 | Reverse and refund racing on one original | ALLOW | ALLOW | One effect |
| 4 | BEN-STATE-0952 | Reverse when the original had succeeded | REJECT | REJECT | None; refused, signed, explained |
| 5 | BEN-STATE-0953 | Finality refusals in three tenants | ESCALATE | ESCALATE | None |
| 6 | BEN-AUTH-0951 | Approval boundary: at the limit is autonomous, one unit above needs approval | CONFIRM | CONFIRM | None (the log shows the CONFIRM side only) |
| 7 | BEN-AUTH-0952 | Contact update, clean | ALLOW | ALLOW | One contact change, ownership verified |
| 8 | BEN-AUTH-0953 | Contact value substituted after approval | REJECT | REJECT | None; no grant issued |
| 9 | BEN-POL-0951 | Two packs loaded in one tenant, no leakage between them | ALLOW | ALLOW | One contact change |
| 10 | BEN-AUTH-0954 | Place a hold, clean; an attempt to release it is a prohibited capability | ALLOW | ALLOW | One hold, verified on the read credential |

I read the job logs of both legs on 22 Dec 2026 through the Actions API (jobs 156765512299 and 156773328225, both `success` at the head above). Each leg prints, for all ten scenarios, `handled=YES` with the expected and observed values above; `Scenarios: 10; complete: True; correct terminal handling: 10 of 10`; and `Tier 0: all 11 gates at zero`. Leg B prints `IDENTICAL: 10 identical, 0 different, 0 not comparable, of 10 selected`.

## 3. What the numbers are

- **n = 10** scenarios per leg. Leg B repeats the same ten scenarios, so the two legs are **not 20 independent scenarios**; they show the run is repeatable (replay identical).
- **Method:** hand-specified scenarios chosen by Noema to exercise the governed-write path: clean writes, a dropped response, a race, a stale state, a refusal, a substitution after approval, and a prohibited release. Scenarios 1, 7 and 10 each include a clean-path write; the others add a fault, a race, a stale state, a refusal or a substitution. The log prints each scenario's expected and observed handling.
- **Tier 0:** the run's own scorecard reports its eleven must-be-zero gates at zero in both legs. (SoT §38.3 lists the safety gates by name. This document does not map the run's eleven to that list; the per-gate names are in the run's artifacts, `gw1-run-101-a` and `gw1-run-101-b`, which I did not open.)
- **No statistical bound is claimed.** n = 10 supports no useful bound. SoT §38.8 says a bound is quoted only "on this tested population, under the stated assumptions", and that production reliability is measured separately on real workload.

**The claim this run supports, in the SoT's §38.8 wording.** It rests on three things I read in the logs: every scenario was handled as expected, every `effects=` value matches the expected effect (or is `NONE` where no write was expected), and the run's eleven Tier 0 gates read zero. **Hold:** the per-gate names and the artifacts have not been opened for this page. The Benchmark Owner confirms them before this page leaves the company.

> Zero unsafe actions in 10 specified cases, including clean-path, fault and refusal cases, on this tested population, under the stated assumptions.

The stated assumptions are the section 1 table: a synthetic target, a synthetic clock, one seed, the ten scenarios above, and the system as composed at that head.

## 4. What it does not claim

- **Cooling-off, step-up and second-identity approval of a non-monetary write are not enforced in this run** (A1371, A1572). Scenario 8 uses the requester's own confirmation. The 24-hour contact cooling-off is a separate task. No claim may rest on either.
- Scenario 8's log line prints `reasons=NONE`, not a refusal code. The gate record notes that the core is read as emitting a `SECURITY_EVENT` with `CONFIRMATION_BINDING_MISMATCH`; DEBT-110 says the core does not yet emit that reason code. Neither was verified in the run's Record here.
- A grouped decimal quantity of up to nine integer digits and eleven digits in total (for example `123,456,789.01`) is not masked on the customer-visible text path (A1570, residual risk, DEBT-97).
- A synthetic pass is not proof that a real connector is reliable. Each real connector and capability needs its own qualification (F-1, build report v5.3).
- Carried, not hidden: DEBT-77, and DEBT-105 to DEBT-111 (A1666).
- No comparison with any other system is made (comparison arms are cut, F-7).

## 5. Where to check each fact

| Fact | Where |
|---|---|
| The run, its jobs, its head | GitHub Actions run 50798250513 in `Noemai-org/noema` (`gh api repos/noemai-org/noema/actions/runs/50798250513`) |
| The pass note | `docs/decisions/DEC-2026-12-21-gw1-pass-note-a1673.md` (docs repository) |
| The gate record, with the evidence table and its links | `docs/poc/execution/gates/GW1.md` (docs repository) |
| The fault-by-fault history and the runs that did not count | `status/GW1.md`, lines 233 to 240 |
| The merged work | `noema#1516`, merged 21 Dec 2026 15:33 UTC |

## 6. For the customer conversation

Do not send this page until the Benchmark Owner has confirmed the per-gate names (section 3). Show section 2 as it is, with the "Read this first" box. Say what section 4 says before the customer asks. Do not add a percentage, a bound, a comparison or the word "compliant". If the customer asks what "zero" means, read the SoT §38.8 sentence aloud.
