# OBS-01 · two metric names the SoT fixes, allowed in the neutrality guard

Task: OBS-01 (the metrics of SoT 49), the part that touches `tools/ci/`. Owner: EL.

## Why

[noema#1973](https://github.com/Noemai-org/noema/pull/1973) counts two metrics whose names SoT 49 fixes: `noema_escalation_total` and `noema_case_deduplicated_total`. The guard's `workflow_term` rule reads a string in core Go, so each name is one finding (`escalat`, `case`), above a baseline of 0 for a new file. The checks job failed at the neutrality step; reproduced locally with `python3 -I tools/ci/neutrality_guard.py` ("workflow_term:escalat 7 > baseline 0", "workflow_term:case 1 > baseline 0").

Every finding that was a name I chose is renamed (`MetricHandedToPerson`, `outcomeHandOff`; the outcome string `ESCALATE` is already an allowed name under A1859). The two that remain are SoT-fixed strings. Renaming a metric would break the SoT's name, so the guard's own mechanism is used: `workflow_allowed`, each entry an exact name with a written reason (A1407, category 2).

## What changed

- `tools/ci/neutrality_guard.json`: two `workflow_allowed` entries, each the exact metric name and a reason. No pattern, no wildcard.
- `tools/ci/test_neutrality_guard.py`: one test. Both names pass; five lookalikes still fail; a name `caseID` is still a finding.

## Attack pass

- Red commit `fe26110ac`: fails at its first assertion (`noema_escalation_total` still a finding). Seen locally only: "red not observed in CI: queue".
- Mutants: drop an entry (the test fails on that name); make an entry a wildcard (the "no other name is open-ended" test and the lookalike assertions fail); drop the reason (`test_an_allowed_or_skipped_entry_needs_a_reason` fails).
- The baseline does not move. The exemption lets a string of those two exact names through anywhere in core; it does not let a variable, a function or a longer metric name through.

## Not done

No threshold, TTL or limit is changed. `workflow_terms` is untouched.
