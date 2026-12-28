# Service levels and support: draft structure

**DRAFT FOR COUNSEL AND THE FOUNDER. NOT AN OFFER. NO FIGURE IN THIS DOCUMENT IS A COMMITMENT.**

Date: 2026-12-22 · Status: structure and open fields only; every number is a blank for the Founder · Task: GOV-41 (P13) · Builds on: go-live item "agreed service-level objectives" (build report v5.3, Part 7; SoT §40.3), SoT §38.8, §39, §48, §49

The SoT's performance figures (§48) are engineering budgets for the proof of concept and are [TARGET], not achieved. Only the clean path has a budget in the POC; the other paths are measured and published, not promised (SoT §48, "Latency by path"). Build report P16 says every number stays [TARGET] until earned on a real customer's workflow. So this draft carries no number, and a number enters it only when the Founder writes it into a blank, with the evidence that supports it.

## 1. What the service is

A dedicated, single-tenant deployment of Noema in a region the customer approves (build report v5.3, P14 and S2), running the workflow family agreed for the pilot, in the operating modes the customer enables per capability (SoT §39). Voice is not part of the service (F-4: demo only, not a product). The customer's own systems stay the system of record.

Service description, workflow, capabilities and modes in scope: `[FOUNDER VALUE, per customer]`.

## 2. Measures

For each measure the Founder fills the target, the measurement method and the reporting period. The right-hand column is what exists in the repository today. **None of them is a commitment.**

| Measure | Defined in | Exists today | Target | Method and period |
|---|---|---|---|---|
| Availability of the public API | PERD §39.2; readiness checks | A `/readyz` check exists in the model service and the core's composition (OBS-05 is Unassessed; the `/v1` compatibility promise is not written) | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` |
| Time to verified outcome, by path (clean, clarification, contradictory state, timeout then verification, escalation, confirmation round trip) | SoT §38.2, §38.6, §48 | Bench measurements only, on synthetic data; OBS-02 (nightly performance report) is Backlog | `[FOUNDER VALUE]`, from the customer's own baseline (build report Part 7) | `[FOUNDER VALUE]` |
| Pending-outcome notification lag (from the authoritative change to `outcome.updated` delivered) | SoT §48 | The sender is not built (`integration-guide.md`, section 2) | `[FOUNDER VALUE]` | `[FOUNDER VALUE]` |
| Callback delivery attempts | PERD REQ-VER-005 | The retry schedule is specified (exponential from 1 s, capped at 10 min, at most 12 attempts, [ADOPTED DEC-2026-10-17]); not built | State only what is built when it is built | `[FOUNDER VALUE]` |
| Recovery time and recovery point | SoT OD-18 (OPEN) | No RTO is set. The recovery point is zero loss across a process crash and restart; zero loss against a host or storage failure holds only with synchronous multi-zone durability, and a figure must state its failure model | `[FOUNDER VALUE]` after the first restore drill | `[FOUNDER VALUE]` |
| Safety gates | SoT §38.3 | Must-be-zero gates, monitored in the benchmark. OBS-04 (alerts on them in production) is Unassessed | **Not an SLA number.** SoT §38.8: a zero is never claimed as a universal; a claim states n, method, bound and assumptions | Report the measured count and its basis, never "zero" alone |

## 3. Support

| Item | Entry |
|---|---|
| Hours and channels | `[FOUNDER VALUE]` |
| Named owner for operations and escalation | `[FOUNDER VALUE]` (a go-live item; the incident playbook needs a named owner, SoT §39) |
| Severity definitions for support tickets | `[FOUNDER VALUE]`. SoT §38.3 defines S0 to S3 for defects found in a run; whether support reuses them is the Founder's call |
| First response and update targets, per severity | `[FOUNDER VALUE]` |
| Escalation path inside Noema, and to the customer | `[FOUNDER VALUE]` |
| Kill switch: who may ask, who may pull it, how fast | The kill switch disables all writes for a tenant in one step (SoT §39). Names and times: `[FOUNDER VALUE]`. Runbook: `docs/runbooks/kill-switch-and-rollback.md` (docs repository) |
| Incident communication to the customer | `[FOUNDER VALUE]` (links to the incident-notice period in `dpa-template-DRAFT-FOR-COUNSEL.md`) |
| Exception handoffs | In GOVERNED mode, what Noema cannot do inside its caps goes to the customer's own channel with evidence and reason codes; Noema never holds the scenario (SoT §39). The customer names that channel |

## 4. Terms to settle with counsel

- Maintenance windows and notice of change: `[FOUNDER VALUE]`.
- Release and rollback procedure the customer can rely on (a go-live item): `[FOUNDER VALUE]`.
- Exclusions: the customer's own systems and their outages; a provider outage (the model service fails over between providers, BD-16; the outage path task UND-08 is In progress and blocked in tasks.csv); events outside Noema's control. `[COUNSEL]`
- Remedies, credits, caps and termination rights: `[COUNSEL]`. No credit schedule is proposed here.
- Reporting: what the customer receives each period, with n, method and bound beside every number (SoT §38.8, publication rules). `[FOUNDER VALUE]`
- Review: how and when a target is revisited once real workload exists. `[FOUNDER VALUE]`

## 5. Rules for whoever fills it in

1. A target is written only with the evidence beside it (a measured run, its n and its method). No target is copied from a vendor or another company.
2. A measure that cannot be measured today stays blank and is listed in `go-live-checklist.md`.
3. Nothing in this file may say or imply certification or regulatory compliance (SoT §50.2, §50.3).
4. An agent never sets a value here (AGENT-16, REQ-AGT-005).

## Sources

SoT §38.3, §38.8, §39, §40.3, §46 (OD-18), §48, §49; build report v5.3 Parts 4 (P14 to P16) and 7; PERD §39.2, REQ-VER-005; `docs/poc/execution/tasks.csv` rows OBS-02, OBS-04, OBS-05, UND-08 (docs repository).
