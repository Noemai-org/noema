# Status · PCK-08 · the wait for a reversal on its way (G2)

# Session 2026-12-25 04:30 WAT · PCK-08

Every value here is SYNTHETIC or DRAFT and counts only when a Founder merges it (AGENT-16).

| Value | File | Where it is used | Why | If absent |
|---|---|---|---|---|
| `wait_seconds` 259200 on the pending marker of `reversal` | `recon_rules/rules.v1.json` | Trust's reconciliation: the answer waits until this long after the source's own time | REQ-RES-005. It is the length of the pack's one clock, `fin.clock.ng.nip_dispute_72h` (SYNTHETIC), so no new length is made up | the question goes to a person at once |
| row `reversal` from `fin.src.settlement`: `REVERSAL_PENDING` is `PENDING` | `evidence_mapping/mapping.v1.json` | the Evidence mapping | without it the pack marks a value no source can show | no wait |

## Session summary
- What changed: the two rows, the versions of both files and the manifest's pins.
- Why: US-13. A reversal on its way was read as no evidence at all.
- Risks: a wait permits no write and gives no verdict (INV-20). At its end the question goes to a person.
- Tests added (REQ-RES-005): `packs/tests/test_pending_wait.py`. Red `30b4d08f4`. The composed story is `services/core/cmd/core/us13_pending_wait_test.go`.
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: the Founder confirms or replaces the seconds.
- noema#1780 also changes the mapping: the second of the two to merge raises the version once more and sets the pins again.
- Do not touch: the rules themselves.
