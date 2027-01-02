# Session 2026-12-26 · UI-08 · console slice 6: System health (screen 7)

Branch (local): `io/console-6`, cut from `origin/feat/UI-08-console-handoffs` (74a4bd2b7, noema#1829). Future branch: `feat/UI-08-console-system-health`; PR base `feat/UI-08-console-handoffs`, first line `STACKED ON #1829. Do not merge until #1829 has merged.` Commits are local; IO pushes.

## Session summary
- What changed: contract `console-health.v1` (+5 valid, 56 invalid fixtures, generated Go and Pydantic types, inventory row, shape refusals); migration `0223_console_health.sql` (PLACEHOLDER number, main's highest is 0216); `console/read/health.go`; `console/web/health.go` (+ `Config.Health`, one route); one line in `console/app/app.go`; the page `ui/console/src/health.ts` and `health-view.ts`, one branch in `shell.ts`, a few rules in `tokens.css`; tests and the browser harness's hand on the rows.
- Why: the Founder's order of 26 Dec 2026 (build everything in the design); spec screen 7, `console-metrics.v1.json` group `health`, A1901 to A1906.
- Risks: see "Residual risks". The console gains four SECURITY DEFINER reads and three tenant-bound policies for the owner `record_append`; it gains no table privilege and no write.
- Debt (for the debt register in `docs`): (1) the page's parser is hand-written (`tools/codegen/ts.json` has no `console` audience yet; same as slices 1 to 3); (2) the Go generated types do not enforce the contract's `if/then` rules, so `web/health_test.go` and the Python tests hold them; (3) the key reads show platform-wide public keys (Decision D-3).
- Conflicts raised: none.

## Audit (AGENTS 3a): the screen-7 items of the spec, design note 8 and the `health.*` metrics, against `main` and the base

| Item | What exists (file:line) | Built here |
|---|---|---|
| Connectors: qualification, expiry | `connector_qualification` (`migrations/0050:17`), tier gate rule `Before(validUntil)` (`orchestrator/portadapters/modegate/packcaps.go:102`) | list of the newest record per command, QUALIFIED or EXPIRED by that rule |
| Connectors: circuit state | nothing (CAP-01 open; `CIRCUIT_STATE_CHANGED` has no writer) | a `NO_SOURCE` note |
| Connectors: last success | `execution_receipt` (`0001:127`) names the capability, not the command | one tenant-wide "latest acknowledged write" with "not the same as verified" (D-2) |
| AI providers | `PROVIDER_FAILOVER` events (`understanding/interpreter/record.go:81`); availability is a metric nothing reads | failover count and newest time; availability `NO_SOURCE` |
| Voice, delivery channels, Record verification, anchoring, alerts | no stored fact (metrics file: NOT_COMPUTABLE) | five `NO_SOURCE` sections that can hold only words |
| Key status | `signing_key` (`0013:30`): public keys of the receipt signers, no tenant column | per identity: state, age, retired and revoked counts; grant and decision keys `NO_SOURCE` |
| Every shell element | slices 1 to 3 | reused unchanged |
| Read-only role, no log source | `console_read` (0100) | four functions, no table privilege |
| Trust, Execution, Outcome never link the console | nothing proved it | `console/boundary_test.go` |

## Overlap check (AGENTS 3b)
185 open PRs read by file list. Only the base chain (#1774, #1828, #1829) touches `console/web/web.go`, `console/app/app.go`, `ui/console/src/shell.ts`, `ui/src/tokens.css`, `platform/db/console_read_test.go`; many PRs edit `contracts/INVENTORY.md` and `services/core/migrations/README.md` (one new row each, own commit: conflicts trivial). No open PR touches `console-health`, `console_health`, `0230_` or `health.go`. Sibling slices 4 (approvals, cases) and 5 (dashboard, analytics) will also edit `web.go` (Config, switch), `app.go` (one composition line), `shell.ts` (one branch), `console_read_test.go` (the pinned function list) and `tokens.css`; each is a small hunk and the later merge resolves it. Migration 0223 is a placeholder chosen away from 0217 to 0229 on purpose; IO renumbers.

## Decisions (the design note leaves these open; the safest reading is built; each says what would invalidate it)
- **D-1** A command with no stored qualification record is not listed on Health (the Capabilities screen already shows it as missing). Invalid if the Architect wants declared-but-unqualified commands here (needs the pack's command list in the console).
- **D-2** "Last success" per command is not derivable: a receipt names the capability, not the connector command. One tenant-wide fact is shown, called "latest acknowledged write" (its dispatch time), with "An acknowledgement is not the same as verified" (AGENT-21). Invalid if a receipt-to-command mapping is stored.
- **D-3** `signing_key` has no tenant column: it holds the platform's public receipt-signer keys. They are shown to every tenant's console as identity, state, age and counts; no key id, public key or compromise time leaves. Invalid if the Architect rules keys are tenant-private.
- **D-4** The voice row is shown as `NO_SOURCE` (open question 6 of the design note). Invalid if voice is removed from Health.
- **D-5** An identity in a rotation overlap (two ACTIVE keys) shows the newest key's registration time.
- **D-6** More connector rows or key rows than the page size maximum is one unavailable, never a shortened list (the rule of the handoff list). The bound is the existing Founder setting `PageSizeMax`; no number invented.
- **D-7** Words are the definitions file's: `No source` and `No data` (A1903), not the phrase of A2145 ("no data source yet", slice 2's capabilities figure). Each `No source` also carries one plain sentence saying what is missing. Invalid if A2145 is meant to replace `No source` everywhere.
- **D-8** The heading is `Health`, the navigation's own word (WCAG 2.4.6, and the existing specs look for it); the first line of the page says "System health".
- **D-9** A failover count is "since the Record began" (no window): a window is a Founder value. A count of 10000 or more is said "More than 9999" so no run of five digits reaches the page (AGENT-13).
- **D-10** A qualification is shown from its stored columns, which the table's trigger binds to the signed bytes (0050); the console holds no key, so the page says it does not check the signature.

## Red first (seen failing), then green
| Behaviour | Red commit and what failed | Green |
|---|---|---|
| Contract | `e0d90d03c`: 18 failures and 86 errors in `test_console_health_contract` (no schema); `validate.py`: "no schema of that name" for both fixture folders | `6e109701b` |
| Database reads | `1e66f100a`: 5 tests fail with SQLSTATE 42883 (function does not exist) and the pinned list of `console_read` functions | `4eb0cf715` |
| Read package | `console/read/health_test.go`: does not compile (`DB.Health` undefined) | `8385fd8fc` |
| Route and words | `console/web/health_test.go`: does not compile (`Config.Health` undefined), 15 tests | `5e789152e` |
| Wiring | `771e93056`: 3 end-to-end tests, route is a 404 (needs the signing shim locally) | `1dc688a56` |
| Page parser | `5100c3147`: `ERR_MODULE_NOT_FOUND` | with the page |
| Browser | `08d65a2cd`: first of 11 specs fails against the built bundle with no screen | page commit: 11 pass |
The guards (`console/boundary_test.go`, `read/health_static_test.go`) pass at once by nature; their mutants B1 and R3 show them failing.

## QA: what I ran (observed)
- `python3 -m unittest discover -s tools/contracts -p 'test_console*.py'` OK (60); `validate.py` all PASS (175 schemas); `generate.py --check` OK; `shape_refusals.py --check` OK (1055); `tools/codegen` tests OK; `GOTOOLCHAIN=go1.24.13 go test -race ./internal/contracts` ok.
- With the CI gofmt first on PATH: `gofmt -l` empty; `go vet ./console/... ./cmd/console/... ./platform/db/...` clean; `go build ./...` ok; golint `[]`; `neutrality_guard.py` exit 0, no finding in a console file; gitleaks over the range: "no leaks found".
- `GOTOOLCHAIN=go1.24.13 go test -race -count=1 ./console/... ./cmd/console/...`: every package ok (with the sandbox's signing shim applied for the end-to-end tests, never committed).
- `go test ./platform/db -count=1` (no shim): 61 failing tests, all of the sandbox's missing `pgsodium`; the base head has the same number; sorted lists compared: identical (see "Base comparison").
- UI: `npm run typecheck`, `npm run build` clean; `node --test test/console-*.test.mjs` 208 pass; `npx playwright test -c playwright.console.config.mjs` 47 pass (all console specs, 11 of them mine), axe on every state, 320 pixel reflow, keyboard, privacy scan of the DOM on every spec.
- Boundary and fault cases: empty tenant; another tenant's rows (A and B) for each read; no login mapping; a trust login calling the reads (42501) and reading the tables (42501); five digits in a label, a window before its start, a tier D, negative counts, a zero count with a time (each makes the whole screen one 503, never a dropped row); more rows than the bound; the database down (503, nothing of the earlier read, no driver text, no fact in a log); an approver (the answer of an unknown route, nothing read), no session (401), POST, PUT, DELETE, PATCH (the one 404), every query string (400, nothing read); a poll that must not slide the idle end; kill switch on; a window that ends exactly at `as_of`.
- Try-to-break: an attacker cannot name a tenant (no argument, no query); a hostile enterprise value (a connector id of digits) cannot reach the page; an expired record cannot read as qualified (the tier gate's own rule); an acknowledged write cannot read as a verified outcome; a revoked key cannot read as active; a failover from another tenant cannot be counted; reading the screen changes nothing (the Record's event count is the same before and after).

## Hand mutants (each: the exact edit, the test that killed it, the observed failure line)
Contract (15, `python3 -m unittest tools.contracts.test_console_health_contract`, all KILLED): alerts dropped from `required` (`test_every_object_requires_every_member_it_defines`); NoSourceNote status allows SHOWN (`test_the_notes_inside_a_section_are_no_source_and_nothing_else`); `recorded_total` minimum 0 (`test_no_member_of_the_contract_can_be_the_number_zero_for_a_count_it_did_not_read`); AlertsSection source open; key item open (`test_every_object_type_states_additional_properties_false`); connectors metric id changed, tier D, keys NO_DATA may hold rows, last acknowledged may be null, failovers NO_DATA may hold a number (`test_every_invalid_fixture_is_refused_for_its_keyword`); bare title and definition text; a `public_key` member; a `token` member; circuit may be SHOWN.
Go (all KILLED):
- G1 `hl.AsOf.Before(c.ValidUntil)` to `!hl.AsOf.After(...)`: `health_test.go:152: a window that ends at as_of is "QUALIFIED"`.
- G2 drop `Total < 1`, G6 label unchecked, G10 negative counts shown, G11 window before start shown: `TestARowThePageCannotShowIsNeverDropped...` (`health_test.go:345: 200 ...`).
- G3 approver may read (`if ... && s.Role == "x"`): `health_test.go:271: an approver: 200` and `:274: an approver's request read the database`.
- G4 query accepted: `health_test.go:288: ?tenant=ten_other1: 200, want 400`. G5 no-source says no data: contract-fit failure 500 in `TestTheHealthScreenHasEight...`. G7 bound is `PageSize`: `:307: bounded at 25, want 50`. G8 "not the same as verified" dropped: `:163`. G9 raw key identity: `:243`.
- D1 `GRANT SELECT ON signing_key TO console_read`: `console_health_test.go:269: the console login read signing_key directly: <nil>`. D3 DISTINCT ON removed: `:125`. D4 any receipt state counts: `:154: A: 08:59 ... want 08:41`. D7 PUBLIC may execute: `console_read_test.go:156: console_health_keys_t() is executable by PUBLIC=true trust_rw=true`.
- D2, D5, D6 each SURVIVED alone because two independent guards protect them (the function's tenant filter and the row policy; the console check and the missing EXECUTE). The double mutants D2b (filter and policy removed), D5b (check removed and EXECUTE granted to PUBLIC) and D6b were KILLED (`TestTheFailovers...`, `TestOnlyAConsoleLoginMayCallTheHealthReads`, `TestTheHealthOfConnectors...`).
- R1 `total >= 0`: `health_test.go:124: read: the database did not answer`. R2 rows cut instead of refused: `:146: five commands with a bound of four: <nil>`. R3 a DELETE in the health read: `health_static_test.go:25`. B1 `trust/modes` imports `console/words`: `boundary_test.go:31: a power links ...console/words`.
UI (6, `node --test test/console-health.test.mjs`, all KILLED): shown zero count parses; five-digit count shown whole (`not ok 6`); no-source note may have a source; SHOWN with no row parses; digit run in a label accepted; metric id unchecked.
Not mutated: CSRF, token never in the page, wrong tenant at the session: this slice adds no write, no token and no tenant handling; those rules are slice 1's and 2's tests, which pass unchanged in the full run.

## Base comparison (platform/db without the shim)
The sorted lists of failing tests on the base head (`origin/feat/UI-08-console-handoffs`) and on mine are IDENTICAL: 61 each, all the sandbox's missing `pgsodium`; none is a console or health test.

## Residual risks
- A tenant with more commands or identities than `PageSizeMax` gets one 503 on Health (D-6), by design.
- The failover count and the acknowledged time are read at one instant but the page is not push-updated: it polls at the stated refresh interval and says when it cannot (no SSE exists in the console yet; the same as slice 3).
- The Record is read through a new owner policy `record_event_console_read`; the only function using it selects the event type, tenant and time. A later function that reads more must have its own review.
- The two partial indexes are created on the Record's table and the receipt table at migration time (a blocking build on a large table).

## Not done (exactly)
- Circuit state, per-command last success, AI and voice availability, delivery channels, Record verification, anchoring, alerts and grant/decision key state: `NO_SOURCE`, because no stored fact exists (the metrics file names what would create each: CAP-01, EXE-18, REC-05, SEC-16, OBS-04 and OBS-06, SEC-20 and SEC-24, VOI-20).
- No live stream: polling only. No CSV export or chart on this screen (none is in the spec for it).
- `ts.json` console audience (debt 1). CI wiring unchanged (the `ui-console` job runs the whole suite).
- The IO's items: push, the PR body, CI reading, renumbering 0223.

## Index rows to add (the IO adds them; I edit no shared index)
- `docs/architecture.md`: `ui/console/src/health.ts`, `health-view.ts`, `services/core/console/web/health.go`, `services/core/console/read/health.go`: "UI-08 console slice 6: the System health screen; REQ-UI-003, REQ-AUD-003; deviation: none"; `contracts/schemas/console-health.v1.json` (row already in `contracts/INVENTORY.md`).
- `services/core/README.md` and `services/core/platform/README.md`: the migration row is in `migrations/README.md` (done); nothing else.

## Pre-work for the next agent
- Exact next step: IO pushes, opens the stacked PR, renumbers 0223 at merge. C1 reads the migration; SR reads the route and the page.
- Files to read first: `migrations/0223_console_health.sql`, `console/web/health.go`, `contracts/schemas/console-health.v1.json`.
- Do not touch: the other slices' branches; `0100`, `0101`, `0103` (merged-order rules).

# Session 2026-12-28 · UI-08 console slice 6 · the number (IO)

## Session summary
- What changed: the migration is `0233_console_health.sql` (it was `0223`, then `0230`; it is no longer a placeholder). The header of the file, the ledger line of `services/core/migrations/README.md` and `console/read/health.go` say 0233. Main holds 0220 to 0227 and group A of wave 3 takes 0228 and 0229; the console stack takes 0230 (console_read), 0231 (capabilities), 0232 (handoffs), 0233 (health), 0234 (approvals and actions), 0235 (dashboard and analytics). The file differs from the one C1 read in its number and its header sentence alone.
- Tests added: none (a renumbering). Debt: none.
- Pre-work for the next agent: C1 reads 0233 once more (A685).
