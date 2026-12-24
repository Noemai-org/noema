# adapters/webhook

Date: 2026-12-24 · Task CON-15 · **Status:** built, not wired. **Tested against a simulator** (the webhook face of `synthetic/mock_channel`), never against a real receiver (A1877).

**Implements:** the handoff delivery to one signed webhook (A1870 to A1873, A1889); REQ-CAP-007, REQ-EXE-010, REQ-OPS-006; INV-07, INV-37, INV-38; AGENT-07, AGENT-08, AGENT-13, AGENT-21. It is a Target of the connector SDK (`platform/connectorsdk`). Standard library only.

## What the receiver must offer

All below `BaseURL`:

| Route | Credential | Answer |
|---|---|---|
| `POST /deliveries` | `Noema-Signature: t=<unix seconds>,v1=<hex HMAC-SHA-256(signing secret, t + "." + body)>` | `{"receipt": {receipt_id, reference, delivery_reference, body_sha256, received_at}}` |
| `GET /deliveries/{handoff_ref}` | status token | `{system, tenant, reference, state, deliveries: [receipt], as_of}`; `state` is `RECEIVED` or `NOT_RECEIVED` |
| `GET /identity` | status token | `{system, tenant}` |

Every success answer carries `Receipt-Signature`, made in the same way with the receipt secret. The receiver judges the time of our signature when it takes the delivery, and answers 401 with `{"error": "outside_replay_window"}` when it is too old.

The body holds `type`, `reference` (the handoff), `delivery_reference` (the handoff, the idempotency key and the digest of the payload), `decision_ref`, `reason`, `unresolved`, `evidence_refs` and `target_ref`: codes and references only.

## What counts as a delivery

Only the signed status read, by our reference. A bare 200 does not count, and **neither does a receipt alone**, even one that verifies: a receiver can sign a receipt and keep nothing. A receipt is checked (signature, handoff, delivery reference, body digest) and has one effect: after a receipt that verifies, absence is never proven for that delivery.

| What happens | Answer |
|---|---|
| The status holds the delivery | APPLIED, or DUPLICATE for the same key again |
| Success or no answer, and the status does not hold it | TRANSPORT_UNKNOWN; `find_effect` is NOT_YET_KNOWN |
| A 4xx other than 408, 409, 425 and 429 | REFUSED |
| A status that is unsigned, about something else or in conflict with itself | nothing is concluded; an apply sends nothing |
| Another tenant, subject, command, parameter name or shape | REFUSED, nothing sent |

## Absence

Without `Config.Absence`, absence is never proven. With it, the receiver's operator declares `ReplayWindow`, `StatusLag` and `SoleSender`. `find_effect` then answers ABSENT_AUTHORITATIVE only if this process signed the delivery, no receipt for it verified, and a signed `NOT_RECEIVED` has an `as_of` later than the time in our signature plus the window plus the lag. Example: signed at 09:00:00 with a window of 300 seconds; a status with `as_of` 09:05:00 proves nothing, one of 09:05:01 does.

The proof is only as good as the declaration. A window declared shorter than the real one would allow a second delivery.

**Nothing is resent.** Within one process, a handoff whose last delivery may still land is not sent again: the same request is TRANSPORT_UNKNOWN and another key is REFUSED, until the delivery is refused or proven absent. That memory is lost at a restart. After a restart, a delivery the status holds is found, and absence is not provable. A new apply for a delivery that is not visible would then send again, so the caller must send no second apply while the outcome is unknown (AGENT-07, AGENT-08).

## Address safety

Covered: https (plain http only with `Synthetic`), the host exactly as configured, no redirect, no proxy of the environment, bounded answers, and a check of the resolved IP address at the moment of the connection, so a name that later resolves to a loopback, private, link-local, shared or reserved address is refused with nothing sent.

Not covered: a public address that forwards to a private network, and an outbound allowlist, which belongs to the deployment. A receiver on a private address is refused; allowing one would need a decision.

## Guarantees, as the conformance suite measured them on the simulator

All 23 safety checks pass; tier C. Missing without a declared absence: `NO_ATOMIC_APPLY`, `NO_DEDUP_WINDOW`, `NO_PER_ORIGINAL_RULE`, `UNFENCED_OTHER_WRITERS`, `NO_AUTHORITATIVE_ABSENCE`, `FINALITY_UNKNOWN`. With one, the last two are not missing. `NO_INDEPENDENT_VERIFICATION` is missing in neither.

## Configuration

`Config` has no defaults; a missing value is refused. Values to be decided by their owner: `Timeout`, `MaxAnswerBytes`, and per receiver `ReplayWindow` and `StatusLag`. The three credential files must hold different words.

## Tests

`cd services/core && go test ./adapters/webhook` builds and runs the simulator. The conformance reports are printed with `-v -run Conformance`.
