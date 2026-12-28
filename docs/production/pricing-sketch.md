# Pricing sketch

Date: 2026-12-22 · Status: DRAFT for the Founder; it contains **no amount**, by design · Task: GOV-41 (P13) · Builds on: SoT §19.3 (OD-01), §38.6, §41 (product roadmap), build report v5.3 P13

This sketch records the structure the SoT already decides and the one thing the Founder asked for: pricing per verified outcome, with every billable event linked to its Record entry. Every amount, rate, volume tier and currency is `[FOUNDER VALUE]`. A price is never invented, copied from a competitor or computed by an agent.

## 1. What the SoT decides (§19.3, OD-01, decided 17 Oct 2026)

- **First pilot:** a fixed-fee paid pilot, with auditable success criteria agreed in writing in advance. `[FOUNDER VALUE: the fee]`
- **Verified outcomes are Noema's unit of measurement from day one,** counted separately as: verified success, verified safe refusal, verified escalation, and unresolved or unknown.
- **Outcome-based pricing is tested only once both sides can agree on what counted.**
- **Never per seat.**
- **A correct refusal or escalation is a paid outcome, priced below a verified success. A wrong action earns nothing.** Noema is paid for being right, never merely for acting.
- **Later,** the commercial model is expected to combine a platform commitment, execution volume, a premium for high-assurance capabilities, private or regional deployment, and support tiers. Each element is tested with design partners before it is published.
- **Roadmap line (SoT §41, "Product roadmap after the POC"):** pricing per verified outcome with every billable event linked to its Record entry.

## 2. How a billable event is defined

A billable event is one verified outcome that the Record can show. It is counted only if all of the following hold. The test for each is something the system already records or must record; where it does not yet, the last column says so.

| Counted class | What must be true | Record evidence (PERD §32.2) | Built today |
|---|---|---|---|
| Verified success | The Outcome Verdict is `ACHIEVED` (or `COMPENSATED`: `[FOUNDER VALUE]` whether it counts), reached by independent read-back, never by a write response (INV-04, AGENT-21) | The `VERDICT` event of the scenario, with `correlation_id`, linked to its decision, grant and receipt | The verdict and its Record event are built; no billing event is |
| Verified safe refusal | Trust returned `REJECT` with a reason, signed and explained, and no effect exists on the target | The decision event and its explanation | Built as decisions; counting is not |
| Verified escalation | Trust returned `ESCALATE`, the scenario was routed to a person, and no write happened | The decision event and the Record events of the escalation scenario (exact types: `contracts/perd-32-2-event-types.md`; I have not mapped them) | Built as decisions; counting is not |
| Unresolved or unknown | The verdict is `UNKNOWN` or `PENDING_EXTERNAL` at the period's close | The `VERDICT` or watch events | Counting not built. Whether it is billed at all: `[FOUNDER VALUE]` (SoT §19.3 lists it as a counted class, not as a paid one) |
| Nothing | A wrong action, a duplicate, an unverified write | Any Tier 0 breach | Earns nothing, by SoT §19.3 |

Mapping `COMPENSATED` and `PARTIALLY_ACHIEVED` to a class is not in the SoT. It is a Founder decision before any outcome-based price exists.

## 3. The link from an invoice line to the Record

Each invoice line carries the `correlation_id` of its scenario. From it the customer can ask for the scenario's reconstruction (`GET /v1/reconstructions/{correlation_id}`, PERD §39.4) and see every step, ask Noema to verify the Record's chain with its verifier job (there is no customer-facing verify route today), and check that the verdict was reached by independent read-back. A line whose scenario cannot be reconstructed is not billed. Billing code must read the Record and must never write to it, and must never call a model (INV-01).

**What does not exist:** a billing or metering component, a usage contract under `contracts/schemas/`, a counting job, an invoice format or a customer-facing usage export. A task for it is not in the plan I read. If the Founder wants it built, it needs a task card and a decision on where the count lives, and it must be a read of the Record, not a second source of truth (Postgres is the only authoritative store, INV-30).

## 4. The shape of a quote (all values blank)

| Element | Entry |
|---|---|
| Pilot fixed fee and period | `[FOUNDER VALUE]` |
| Success criteria, agreed in writing in advance | `[FOUNDER VALUE]`, from the customer's own baseline (build report Part 7 pilot measures) |
| Counted classes and their order of price (success above refusal and escalation) | Order from SoT §19.3; amounts `[FOUNDER VALUE]` |
| Platform commitment | `[FOUNDER VALUE]` |
| Execution volume tiers | `[FOUNDER VALUE]` |
| Premium for high-assurance capabilities, private or regional deployment | `[FOUNDER VALUE]` |
| Support tier | `[FOUNDER VALUE]`; see `sla-and-support-DRAFT.md` |
| Currency, invoicing period, payment terms, tax | `[COUNSEL]` and `[FOUNDER VALUE]` |
| Disputed lines | A disputed line is resolved by reconstructing its scenario from the Record. Rule and time limit: `[FOUNDER VALUE]` |

## 5. Rules

1. No value judgement about price goes in this repository without the Founder's decision record (AGENTS §2, item 3).
2. Voice is not sold (F-4); no voice line appears in any quote.
3. A saving is never claimed outside the company until a design partner's own numbers validate it (SoT §38.6 [CONVICTION]). A quote may state what is counted and how it is verified; it states no expected saving.
4. No competitor price or analyst figure is quoted here (AGENT-18).

## Sources

SoT §19.3, §38.6, §41 (line "Product roadmap after the POC"), §46 OD-01; PERD §32.2 (event types), §39.4; `contracts/schemas/enums.v1.json` (`Verdict`); build report v5.3 P13 and Part 7.
