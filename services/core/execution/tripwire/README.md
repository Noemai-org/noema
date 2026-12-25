# execution/tripwire

The tripwire engages a scoped brake by itself when a pack's rule fires (EXE-13; REQ-EXE-008, REQ-OPS-002, REQ-AUD-001; SoT INV-03, INV-12, INV-17). It engages and never clears: only an operator clears (`cmd/ops/SCOPED_BRAKE.md`). Dated 25 December 2026.

## What it does

1. **Rules.** `LoadAtStart` reads a pack's `limits/tripwires.json`, pinned by the manifest (schema `packs/schemas/tripwires.v1.json`). Every threshold, window, number of principals and scope is the pack's. There is no default in code (AGENT-16). With no document there is no tripwire. A document that is present and wrong is refused whole; so is a rule on a capability the pack does not register or prohibits (a typing error in `scope.key`).
2. **Observe.** The grant store tells the `Observer` of a stale-version void after its receipt has committed. An event counts only with a verified principal (A1530). It carries the tenant and the capability of the voided grant: a rule on a capability counts only that capability's events. Example: with one rule on capability alpha and one on beta, voids of beta's grants engage beta's scope and never alpha's.
3. **Sweep.** For each rule that fires, `PGEngager` engages the rule's scope with the tenant's execution login (`kill_switch_scope_engage_t`, migration 0074, which has no way to clear), then `PGRecorder` appends `TRIPWIRE_FIRED` with the rule, its signal, the scope and the hash of the rule document. Each act is done once; what failed stays owed and is tried again.

`cmd/core/compose_tripwire.go` gives each tenant its own rules, observer, engager, recorder and goroutine. A mistake there is refused, never acted on: an observer refuses another tenant's event, the engage does nothing over another tenant's login, and the recorder refuses another tenant's firing.

## A refused document (A1960)

The writes of that tenant are blocked at E6 (`WRITES_DISABLED`), whatever its switch says. The Record gets `SECURITY_EVENT` `TRIPWIRE_RULES_REFUSED` with a fixed reason and `OPS_ALERT_RAISED`, and the log gets one error line. The core starts and the other tenants run. Correct the pack and restart to lift it; there is no other way.

Example: a rule with `"threshold": 0` refuses the document with the reason `the rules are not well formed`.

## The signals of the task

| Signal | Fires today | Why |
|---|---|---|
| Chain-verification failure | yes, with no rule | the Record verifier stops the tenant's whole switch on every break (A1529) |
| Repeated stale-version rejections | yes, by a pack rule | the void's event names the grant's verified principal |
| Spike of `UNKNOWN` verdicts | no, a rule is refused | the verdict's event names no verified principal |
| Injection surge | no, a rule is refused | the detector's event names no verified principal |
| Tenant-wide velocity | no, a rule is refused | a rule never engages the whole tenant (A1529) |

## Limits

- The counts are in memory. A restart starts them at zero; a firing that is owed at a clean stop is done before the logins close, and one that is owed at a crash is lost.
- The sweep runs just after the void, not inside it: a write already past its spend is not stopped, it is reconciled (EXE-12).
- A commit whose answer is lost is tried again, so a firing can then be on the Record twice. It is never engaged twice.

## Tests

`go test ./execution/tripwire` (the rules, the observer, the sweep, the refusals) and, on PostgreSQL, `go test -run 'Firing|TripwireEngaged|StopSweeps|RuleSet|ARefusal|TamperedChain|PinnedDocument|VoidsOfOneCapability|TripwireComposed' ./cmd/core`.
