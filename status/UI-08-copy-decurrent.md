# Session 2027-01-01 · UI-08 (IO, the old name off the console screens; the Architect's rulings of 1 Jan 2027, item 10)

## Session summary
- What changed: every string literal of `ui/console/src` that said the old product name now says Decurrent (shell, actions, approvals, analytics, capabilities, definitions, handoffs, health, session), with the console page title, the analytics export's first line and file name (`decurrent-analytics.csv`), the server texts of `console/web` (stop and release, approvals, capabilities) and every test that read them. Wire identifiers stay (`X-Noema-CSRF`, header names, import paths). The banned-word label "Verified resolution rate" is now "Verified completion rate" in the metric source, the definitions, the fixtures, the design metrics file and the browser spec (the metric id `verified_resolution_rate` is an identifier and is not renamed here).
- Red first: `ui/test/console-vocabulary.test.mjs` failed on 22 strings at the sources as they were.
- Tests: `ui/test` 677 pass; `go test ./console/web ./console/opsclient ./console/metrics ./console/definitions` pass; `tools/contracts` 1194 pass; codegen `--check` and `validate.py` clean. Playwright did not run here.
- Not touched, named: the customer overlay (`ui/src`, `ui/index.html`, `SHELL_TITLE`) still says the old name on its own screen; it is another surface with its own tests and needs its own ruling. Comments and the metric id stay.
- Tier 1: `contracts/` fixtures are touched; SR reads it.

## Pre-work for the next agent
- Exact next step: SR reads the fixture and Go text changes; a reviewer confirms "Verified completion rate" is the wanted word.
