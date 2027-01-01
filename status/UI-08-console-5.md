# UI-08 · CONSOLE-5: the operator console's Dashboard (screen 1) and Analytics (screen 2), plus the definitions page

State: built end to end on a local branch `io/console-5` cut from `origin/feat/UI-08-console-handoffs` (`74a4bd2b7`, noema#1829). The future branch is **`feat/UI-08-console-dashboard-analytics`**, PR base `feat/UI-08-console-handoffs` (stacked). Not pushed by this agent. CI not read.

Requirements: REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-AUD-003; SoT v1.18 §39, INV-04, INV-12, INV-25, AGENT-13, AGENT-15, AGENT-16, AGENT-21; A1901 items 1 and 2, A1903, A1904, A1905, A2028 (interim until the Steward commits them).

## Audit (AGENTS §3a): the specification's items against the base
| Item | On the base | Built here |
|---|---|---|
| Contracts for the two screens, fixtures valid and invalid, generated types | design note and nine contracts only (no dashboard, no analytics) | `console-measure`, `-dashboard`, `-analytics`, `-definitions` (+ fixtures, INVENTORY rows, `make codegen` output) |
| Read side over the read-only role | `console_read`, shell, capabilities, handoffs functions (migrations 0100, 0101, 0103) | migration `0225_console_dashboard_analytics.sql` (placeholder number, above main's 0216): eight `SECURITY DEFINER` functions, column-listed grants and tenant-bound policies for the owner; `console/read/analytics.go` |
| Counting, "No data", never zero, per-currency money | none | `console/metrics` |
| Routes, role gating, uniform 404, closed query, CSV export | none | `console/web/analytics.go`, `export.go` |
| Page (React/TS strict, in-house SVG charts, table views, definitions links, lost-connection notice) | shell, capabilities, handoffs | `ui/console/src/{measure,dashboard,analytics,definitions,charts,figures-view,*-view}.ts`, tokens in the one `tokens.css` |
| Trust/Execution/Outcome never import analytics (A1904) | no rule | `console/metrics/boundary_test.go` (Go parser over trust, execution, outcome, record) |
| Writes | the existing action path | none: these screens write nothing (POST/PUT/PATCH/DELETE are the one 404, tested) |
| Playwright + axe per screen | shell, capabilities, handoffs | `ui/browser-console/dashboard.spec.mjs`, `analytics.spec.mjs` |

## Overlap check (AGENTS §3b)
Open PRs read (list at the time): none touches `console/metrics`, `console/definitions`, `internal/testpg/consoleseed`, `ui/console/src/{dashboard,analytics,charts,measure}*`. #1797 (TRU-RELEASE-2b, DECISION_MADE gains `mode` and `write_needed`) is the fact the two named rates lack; not on this base, so the rates stay `No source` (Decision 3). Shared files touched on the stack: `console/web/web.go`, `console/app/app.go`, `console/read/read.go`, `console/settings/settings.go` (one new required setting), `cmd/console/boundary_test.go` (two packages added to the allow-list), `platform/db/{console_read,rls_paths}_test.go` (reviewed lists extended, nothing weakened), `ui/console/src/shell.ts`, `ui/src/tokens.css`, `docs/design/console-metrics.{md,v1.json}`, `contracts/INVENTORY.md`. Migration 0225 renumbers at merge (A34, A2008).

## Decisions (each with what would invalidate it)
1. **Empty view is `No data`, a zero only when the view is not empty.** Every count has a universe (the rows the metric ranges over in the period); empty universe is NO_DATA. Invalid if the Architect wants zero for "nothing happened today".
2. **Requests' time is the Record's INPUT_RECEIVED** (joined by `investigation.input_received_ref`), read in a function owned by record_append with a console policy on `record_event` (column-listed). The Record view of the design note is not built. Invalid if SR refuses a policy on a Record table (then `admitted_intent.created_at`).
3. **Verified-resolution, handoff, refusal, unknown and autonomy rates: `No source`** with the reason (no stored per-action `needs_write`, and the mode of a refused action is not stored). The metric file is unchanged on this. Becomes computable when #1797 merges (a follow-up reads the DECISION_MADE payload).
4. **The four handoff metrics are now computable** (the handoff record exists, EXE-18): read through `handoff_item`; SHADOW items are never counted as handoffs. The definitions file and note were corrected (62 metrics now; four added: connector circuit, requests per day, completed-without-a-person per day, autonomy by capability).
5. **Periods are three presets** (today, last 7 days, last 30 days; UTC day of the backend clock). Display choices, not safety values; default for the analytics is 7 days. Comparison is the previous equal period on counts; breakdowns are current-period only.
6. **Reason filter** narrows actions and decisions; figures that have no decision to filter by (receipts, approvals, handoffs, money, speed of approvals and handoffs) say `No source: a filter by reason does not apply` rather than show an unfiltered number. The page never sees a reason code: filters use an opaque key.
7. **Ranking by the first reason code** of each decision (so rows add up to the decisions); a code the pack does not describe is `Reason not available`, none is `No reason recorded`.
8. **Verified corrected amount is the reservation** of the remedy (the metric's caveat, question 3 of console-metrics.md); only currency units are money; other units are said apart. Not shown: the "verified then contradicted" proxy (not approved), prohibited-executed (the pack's prohibited list is not read by the console), voice-provider health.
9. **Money is written as grouped integer minor units** ("USD: 12,345 verified"): a decimal point would join digits into a run the digit-run rule refuses.
10. **A new required setting `NOEMA_CONSOLE_ANALYTICS_ROWS_MAX`** (no default; the Founder's page budget): a window with more rows of one kind is refused whole (503), never cut. Recommendation: set from the first measured run.
11. **Definitions**: the console embeds a generated extract (`definitions.v1.json`) of the one definitions file, held equal by `tools/contracts/test_console_definitions.py`; each metric got a `plain` sentence (no table, column or code), and the page links every figure to `/definitions#<metric id>`.
12. **The control service's facts** (capabilities by mode, connector health) come from the same ops facts the capabilities screen uses; when it does not answer, those figures say `No source`.
13. Speed: pairs whose clocks ran backward are left out and said; open pairs are counted beside, never as zero. Median/95th percentile are linear (percentile_cont), whole seconds.

## Found by running it, not by reading it (honest)
The generated Go types check the **shape** of a body, not the length or pattern of a text, so the Go "fits its contract" check did not catch an empty label (an approval with no capability label) or "1 capabilitie". The browser run did (the page's parser refused it). Fixed, with a red test (`everyText` in metrics and web tests) and the page's masked-reference rule corrected (it refused an underscore). Debt: the UI parsers are hand-written (no `console` codegen audience; carried from slice 1).

## Red-first record
Red commits (each seen failing; the green follows): `2e8e6004d` contracts (12 failures, 7 errors), `7ebffc201` db functions (with the local pgsodium shim, never committed), `6cc0d59f9` counting (did not compile), `2232849bb` routes (did not compile), `e11abdefe` setting (did not compile), `6c9f3342b` page parsers (module missing), `2dfc2605d` texts (3 failures), and the definitions extract test (2 failures, 3 errors, then the generator). **Not red-first, said plainly:** `console/read/analytics_test.go` (independent queries), the Playwright specs, `boundary_test.go`; their value is carried by the mutants below.

## Evidence (what I ran; observed)
- `go test -race ./console/... ./cmd/console` all ok; `go vet`, `gofmt -l` (CI toolchain 1.24.13) empty, `golint` `[]`, `neutrality_guard.py` passes (after replacing words in the seed), `generate.py --check` ok, `validate.py` ok, `python3 -m unittest` of the console contract, figures, metrics and definitions tests ok (57 + 20), gitleaks over `74a4bd2b7..HEAD` clean.
- `platform/db`: my tests and the reviewed lists pass under the shim. The whole package under the shim fails only tests that need real pgsodium behaviour (forged receipts, event trigger, search path of an extension) and the same ones fail on the base: **I did not run the base's full set side by side**; I ran the listed names only (stated, not claimed).
- `node --test "test/*.test.mjs"` 614 pass; `npx playwright test -c playwright.console.config.mjs` **54 passed** before the startup spec was fixed for the new setting, startup spec 4 passed after; dashboard and analytics specs 20 passed, axe (wcag2a, 2aa, 21aa, 22aa) clean on every screen state incl. phone and tablet, privacy scan every test.
- Independent queries: `console/read/analytics_test.go` holds requests, verified resolutions, refusals, unknown (new and open), approvals waiting, missed deadlines, handoffs, how-ended by a CASE, money per currency (verified and held), percentile_cont, approval rates and stale evidence to administrator SQL over the seeded set (open, unknown, expired, answered-without-an-action, SHADOW, USD and EUR, another tenant). The browser harness answers `/truth` by its own SQL and the dashboard specs compare the page to it.

## Hand mutants (edit; killing test; first failing line)
M1 `if universe == 0 {` to `if false {` (zero for an empty view): `TestNothingToCountIsNoDataNotZero`. M2 count SHADOW handoffs (`if h.Mode != "SHADOW" {` to `true`): `TestTheDashboardCountsTodayAgainstTheDayBeforeFromTheFacts`. M3 unknown outcome not shown open: `TestTheAnalyticsHowRequestsEndedAddsUpToTheRequestsAndNeverCallsUnknownASuccess`. M4 `den == 0` to `den < 0`: `TestTheFiltersNarrowEveryFigureTheSameWay`. M5 role gate open (approver reads): `TestOnlyOpsAndAuditReadTheseScreensAndEveryoneElseGetsTheOneAnswer`. M6 export formula prefix removed: `TestTheExportIsAggregatesOnlyWithItsDefinitionsAndCannotBeUsedToInjectAFormula`. M7 verified amount window removed: first **survived**; added `TestAnAmountVerifiedBeforeThePeriodIsNotInThePeriodsVerifiedAmountButIsStillHeld`, then killed. M8 handoff wait counts SHADOW: `TestEveryAnalyticsNumberEqualsAnIndependentQueryAndTheTwoCurrenciesStayApart`. (A first M5 did not compile and was redone.) Not mutated: tenant isolation of the functions (carried by the two-tenant DB tests, not mutant-checked), CSRF and token-in-page (no write here; slice 1 and 2 mutants stand).

## Adversarial QA checklist
Wrong tenant (B's figures are its own; a login reads no other tenant: DB and read tests). Wrong role (one 404, same body as a missing path). Missing session (401). Replay/duplicate (GETs only; no token). Huge input (closed query, 128 characters, row bound refuses whole). Empty (No data everywhere). Concurrent (one repeatable-read transaction for all eight reads). Clock skew (pairs that ran backward left out and said). Try-to-break: a card number or formula in a pack label (digit rule; CSV cells made inert); a reason code in the page (never: words or "Reason not available"); a driver message in a log (test). `git diff --stat` stays on the console, contracts, ui, docs/design, the migration and the tests listed; `.github/`, `deploy/`, CODEOWNERS, index files untouched.

## CONFLICT DETECTED (none new)
The metrics note said four handoff metrics were not computable; EXE-18 has since built the record. Applied: updated the file and note (Decision 4).

## Not done
- **Capabilities-by-mode and connector tiles show data only when the control service answers**; in the browser harness it does not (the harness's ops facts route is not wired to a pack), so those tiles say `No source`/`No data` there and the Playwright run does not exercise a value for them (the Go web test does, with a fake).
- Actions, approvals, health screens (other slices). Rollups (not needed; no measurement taken, so no page budget claimed). Anchor of "since" for the kill switch (slice 1 debt). Console codegen audience for TS (debt). Real-time push (the polling fallback only, like handoffs). The SHADOW figures and agreement with staff are `No source`. No first-person review of WCAG with a screen reader: automated axe only; no compliance claimed.
- The Playwright suite is not run in CI by this slice (`.github/` out of allowlist; slice 1's workflow job runs `npm run test:console`, which now includes these specs and the harness seed).

## Questions for the Founder / Architect
1. Zero versus `No data` for an empty day (Decision 1). 2. The three period presets and the 7-day default. 3. `NOEMA_CONSOLE_ANALYTICS_ROWS_MAX`: value from the first measured run (no default). 4. Accept the reservation as the "verified corrected" amount (note question 3). 5. Show the "verified then contradicted" proxy? (hidden). 6. #1797 first, so the two rates can be computed.

## Index rows to add (the IO adds them)
- `docs/architecture.md`: `console/metrics`, `console/definitions`, `console/read/analytics.go`, `console/web/{analytics,export}.go`, `internal/testpg/consoleseed` (tests only) -> REQ-UI-003, REQ-AUD-003, REQ-SEC-004 -> SoT §39, INV-12, AGENT-21; migration 0225 -> REQ-SEC-004.
- `services/core/README.md`: the same packages. `docs/db_schema.md`: the eight `console_*_t` functions.

## Pre-work for the next agent
Exact next step: wire the control facts in the browser harness (a pack for `ops` facts) so the capabilities and connector tiles carry values in Playwright; then Actions and Health on the same `read`/`metrics` pattern. Read first: `console/metrics/figures.go`, `console/read/analytics.go`, `migrations/0225`. Do not touch: the texts' rules (`everyText`), the definitions extract (generate, never edit).

# Session 2026-12-26 · UI-08 CONSOLE-5 (R3: rename to actions, like-with-like comparison)

## Session summary
- What changed: merged the renamed console base (`feat/UI-08-console-handoffs`, 5d2f0a37e) into #1907 (A2307, A2308); the dashboard/analytics contracts, fixtures, metrics catalogue, Go, SQL (migration 0225 in place), seed and UI now say action (`console-actions-list`, `console-action-detail`, `open_actions`, `ActionFact`, `console_action_attrs`, `console_analytics_actions_t`). Generated types and `shape_refusals.json` regenerated, not hand-merged. A2306: the comparison window is the same elapsed part of the previous period (`BoundsOf`: `PrevTo = PrevFrom + (min(as_of, To) - From)`); no new contract member (`previous_to` now means that point); basis reads "Compared with the same part of the previous period"; section title "Today against the same part of the previous period".
- Why: A2306, A2307, A2308.
- Red first: `tools/contracts/test_console_no_case_word.py` code scan fails on 0d03e74d3 (first finding `services/core/console/metrics/analytics.go:22`); commit b16c235d9 is red for A2306 (`TestTheComparisonIsTheSameElapsedPartOfThePreviousPeriod`: "TODAY: the comparison window is 24h0m0s long, the figures' window is 9h0m0s"; Python `TheComparisonIsLikeWithLike`).
- Seed and test facts of the 25th (c9, rcp_4, h3, the policy publication) moved from 10:00/11:00 to 07:00/08:00 so that the previous window (00:00 to 09:00) still holds them; the independent-query test compares with `[day25, as_of - 24h)`.
- A period with no row in either window still says `No data`, never zero (existing tests, plus the new one).
- Pre-existing red on #1907 (also on 0d03e74d3, not caused by this work, NOT fixed here): `platform/db` `TestEverySecurityDefinerFunctionThatTakesATenantArgumentHasBeenReviewed` (console_action_attrs, was console_case_attrs), `TestEveryFunctionThatTouchesARegistryTableHasBeenReviewed` (console_exposure_limits_t, console_versions_t), `TestNoRuntimeCodeAltersTheSessionsTenantBinding` and `TestEveryCoreStatementOverATenantTableIsInAReviewedFile` (internal/testpg/consoleseed). Each needs a reviewed entry with proof, the IO's call.

## Pre-work for the next agent
- Exact next step: IO pushes and decides the four pre-existing platform/db reviews above.
- Do not touch: the period presets and NOEMA_CONSOLE_ANALYTICS_ROWS_MAX.

# Session 2026-12-26 · UI-08 CONSOLE-5 (R7: the four PLT-11 guard failures of #1907)

## Session summary
- Red first (the guards themselves, on 9c6bbb8c0, run with the pgsodium shim; first failing line of each):
  1. `TestEverySecurityDefinerFunctionThatTakesATenantArgumentHasBeenReviewed`: `tenant_reach_test.go:131: console_action_attrs is SECURITY DEFINER, takes a tenant argument and has not been reviewed`
  2. `TestEveryFunctionThatTouchesARegistryTableHasBeenReviewed`: `tenant_reach_test.go:196: console_exposure_limits_t() reads or writes a registry table and has not been reviewed` (and console_versions_t)
  3. `TestNoRuntimeCodeAltersTheSessionsTenantBinding`: `non-test code alters the session's binding: internal/testpg/consoleseed/consoleseed.go: "ALTER TABLE execution_receipt DISABLE TRIGGER ..."; "SET session_replication_role = replica"`
  4. `TestEveryCoreStatementOverATenantTableIsInAReviewedFile`: `internal/testpg/consoleseed/consoleseed.go runs SQL over tenant tables (...) and is not reviewed`
- Fixes:
  1. console_action_attrs: chose to REMOVE the argument (migration 0225 is not merged, edited in place). It now takes no tenant: it reads `console_tenant_required()` (= console_login_tenant(), refused when none) inside, so nothing can hand it another tenant; it stays owner-only (REVOKE from PUBLIC, no grant to console_read, which the existing test TestNoFunctionOfTheDashboardMovesWhatItReads asserts). Its six callers pass nothing. A review entry would have kept a function that accepts a tenant; removing the argument is the safer reading.
  2. console_exposure_limits_t and console_versions_t now call `console_login_tenant()` directly (and refuse a login with no mapping with 42501, the same text as console_tenant_required), so they match the guard's reviewed form "login_tenant"; reviewed entries added (executors record_append: owner; console_read's grant is outside the guard's role list, like console_shell_t). DB tests: B reads none of A's policy/pack rows through console_versions_t, B reads no limits of A, a trust login is refused (42501) for both.
  3 and 4. `internal/testpg/consoleseed` is test support only (imported by _test.go files; Seed runs as the administrator of the throwaway test database). Followed the existing pattern: two exact literals in `reviewedSessionStatements` (the SET session_replication_role and the DISABLE TRIGGER; the ENABLE ALWAYS TRIGGER is not a forbidden statement) and one line in `testdata/tenant_sql_inventory.txt` with pool class test-support, the exact table list and 0 unfiltered statements the guard reported. No guard weakened, no blanket exemption.
- Not run: browser Playwright suite (no UI change); the Python/TS checks are unaffected by this change but are listed in the report.

## Pre-work for the next agent
- Do not touch: the migration's number (the IO renumbers at merge, A2304).

# Session 2026-12-27 · UI-08 (R8: the seed package is a test aid)

## Session summary
- What changed: `services/core/internal/consoleseed` moved (git mv, package name unchanged) to `services/core/internal/testpg/consoleseed`, the one prefix where test aids may be imported by non-test files; every import path, the `reviewedSessionStatements` key, the `tenant_sql_inventory.txt` line (re-sorted) and the no-case-word guard's path updated. `declaredWriters` in `record/chain/writer_versions_test.go` gains `internal/testpg/consoleseed/consoleseed.go:Seed` with the types it appends: INPUT_RECEIVED, DECISION_MADE (the third `typ`, "OPEN", is a handoff row the seed writes outside the Record). No guard weakened, no new exemption.
- Red (the two guards on head 2bc030a1a, before the fix): `internal/recordsig/boundary_test.go:41: internal/consoleseed/consoleseed.go imports ".../internal/recordsig": a test aid, never production code` (and `.../internal/testpg`); `record/chain/writer_versions_test.go:118: internal/consoleseed/consoleseed.go:203 Seed: the event type is not a constant and not a parameter ...; declare the writer in declaredWriters`. The red is the head's own CI failure, not a separate commit.
- Green: both pass after the move and the entry; the table held both types without a disagreement.
- Tests: REQ-SEC-004, REC-18 (A1136), INV-12 guards above.

## Pre-work for the next agent
- Seed is test-only; keep it under `internal/testpg/`.

# Session 2026-12-28 · UI-08 CONSOLE-5 · a receipt never checked, and the number (IO)

## Session summary
- What changed:
  - **Blocking defect (SR, SR2; AGENT-21, INV-04), fixed.** `console_analytics_actions_t` built its receipt count and "all achieved" from `outcome_verdict` alone, so a receipt no check ever reached was ignored and an action with one achieved receipt and one unchecked receipt counted as verified; `console_exposure_t` did the same for the verified amount (an inner join to the verdicts). Both now start from `execution_receipt` (the receipts of the action come through `decision_grant` and `decision_record`) and LEFT JOIN the latest verdict: a missing verdict is NOT achieved (`COALESCE(verdict, '') = 'ACHIEVED'`). `metrics/actions.go` was right (COMPLETED and Receipts > 0 and AllAchieved); its input was wrong, so it is unchanged. The migration is unmerged, edited in place; C1 reads it again.
  - **The number.** The migration is `0235_console_dashboard_analytics.sql` (it was 0225, then 0232). `docs/design/console-metrics.v1.json` cites no console migration (its evidence paths are 0001, 0007, 0032, 0058, 0209 and Go files), so no evidence path moved.
- Tests added: `TestAnActionWithAReceiptNeverCheckedIsNotVerifiedAndItsAmountIsNotAchieved` (a real database: a second receipt of the same grant with no verdict; the action reads Receipts 2 and not all achieved, the achieved USD amount falls, the dashboard's verified resolutions fall from 2 to 1). Red `7f9d837d0` (three assertions fail), seen failing locally, not in CI (A1737). Hand mutants killed: the receipts join made inner again (actions), the verdict join made inner again (exposure), the COALESCE removed.
- Risks: the receipts of an action are read through the grant and the decision record (columns already granted to the function's owner for the login's own tenant by this migration); no new table, grant, policy or function.
- Debt: none. Conflicts raised: none.

## Pre-work for the next agent
- C1 reads `0235_console_dashboard_analytics.sql` again (edited in place after its first read, A685). SR reads the two functions again.
- #1904 and #1907 both touch console files; the files they share are listed in the report of the same date (the later merge resolves them).
