# PCK-06 · rule IDs of a policy item fail loudly (28 Dec 2026)

Follow-up to noema#1768 (carried by #1830, merged). EL's finding 2 on #1768 was never answered: `withControlRefs` read `facts["rule_ids"]` as `[]string` with the error dropped, so a policy item in another form showed no references and nothing failed.

| Review item on #1768 | State |
|---|---|
| EL 1: Blockers line against STACKED ON | Moot: #1768 was carried by #1830, which merged |
| EL 2: no silent empty | This PR: red `5af51728d`, green `1e001fa7b` |
| SR2 blocking: own red commit, mutants, allowlist at a green head | Not done on #1768; its code is on main through #1830. Open, SR2's |
| SR, Codex | Code verdict READY WITH CONDITIONS (SR); Codex's NOT READY was about stacking |

Tests: `control_refs_rule_ids_test.go` (REQ-AUD-003, INV-10): three wrong forms fail; the served form gives the item and its references. Mutant: the old `, _` assertion fails the test (seen red).
