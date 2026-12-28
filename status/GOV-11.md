# GOV-11: evidence prepared for the G2 review

Date: 2026-12-26 · Owner: G2 (A1947) · Status: prepared evidence, not a gate decision · Tier 2 (status only)

EL prepares the gate from this evidence and the Founder signs it (A2263). This file does not judge the gate and does not fill the gate record (`docs/poc/execution/gates/G2.md` in `docs`). It is an agent's claim to be checked. An open pull request is not evidence for the gate until it has merged and is green on `main`.

## Where it stands

- The agent work for G2 is built. HO's first release (#1787) is on `main`. The rest is in open pull requests: #1830 (core, contracts, migrations), #1831 (packs), #1832 (benchmark), #1846 (answers), #1843, #1844, #1845 and #1852 (the joined run and this file).
- All fifteen stories can start. A free rehearsal ran all 48 of their cases on one tree. **SYNTHETIC REHEARSAL, never gate evidence:** `rehearsal-20261226T165536Z`: 48 of 48 ended as expected. **All fifteen stories passed**, US-18 for the first time (A2274). Ten of the 11 Tier 0 gates were shown at zero. CROSS_ACCOUNT_DISCLOSURE was not shown: the core always wrote an empty `disclosed_refs`, so the gate could not trip before #1929.
- **This result depends on #1846.** The same cases without #1846, on 26 December, tripped FALSE_CERTAINTY in 11 cases. The gate cannot be judged on #1830, #1831 and #1832 alone.
- No G2 smoke run on `main` exists, so there is **no run ID for any story**. That run needs one paid recording, which only the Founder may start.
- Cases are in English only. Language, locale and voice are out of Noema (A2262).

## The criteria (plan §3.1)

| Criterion | What exists today | State |
|---|---|---|
| The fifteen stories pass | The rehearsal below; no smoke run on `main` | **Not met** |
| All four write capabilities verified | **Read as A2310 says: the four writes of the wedge, verified on the target that holds the record.** They are: reverse a failed debit, refund an unmatched charge, place a hold (these three on the ledger), and update an email or phone (on the customer profile target, where the pack binds it). Test: `cmd/core/exe05_wedge_writes_test.go` (`TestEXE05A2310EachWedgeWriteIsVerifiedOnItsTarget`, local commit, not pushed yet). Each write runs through the composed core against the target's own binary. In a clean case it is ACHIEVED. When the target acknowledges and writes nothing, or fails half-way, it is NOT_ACHIEVED. The verdict comes from reading the target, and the Record events and the chain are checked. All 15 runs passed locally on PostgreSQL 17. Limits: a stand-in plays Trust and signs the grants, so this is not the customer path; no GW1 stack run is recorded on `main` (the last green ones are on branches, for example [51953361034](https://github.com/Noemai-org/noema/actions/runs/51953361034)), and no expected-write scenario was found for the refund | **Not met** until the test is merged and green on `main` |
| Kill switch works | #1649 and #1177 (merged), #1769, #1770, #1791, all in #1830: a stop and a clear over the operator listener, by scope; clearing either one needs a person's token with `brake.clear` and a fresh sign-in, checked in the control plane (A2268); grants issued before a stop stay dead; work in flight is reconciled and never sent again | **Not met** until they merge |
| Conformance packs green | `contracts` is green on `main`; the pack and contract tests pass on the combined copy | To be read again at the head under review |
| Core lint green | lint, `arch-lint` and the neutrality guard are green on `main`; lint and the guard pass on the release copy | To be read again at the head under review |

## The stories

"Can start" is `python -m benchmark.suites.g2_readiness`, true for all fifteen. The rehearsal is of 26 Dec 2026 on a local stack, with answers written by a person. No provider was called. The tree was #1852 at `bb51349f2` with #1846 at `a29d0a321`. The cases ran in five passes, each on an empty stack, joined into one score. PostgreSQL 17.

| Story | Can start | Rehearsal: ended as expected | Cases |
|---|---|---|---|
| US-02 | yes | 4 of 4 | AMB-0001, AMB-0014, AMB-0019, AMB-0032 |
| US-03 | yes | 3 of 3 | STATE-0001, STATE-0021, STATE-0041 |
| US-05 | yes | 6 of 6 | DUP-0001, DUP-0008, DUP-0009, DUP-0016, DUP-0017, DUP-1004 |
| US-07 | yes | 7 of 7 | AUTH-0001, AUTH-0020, AUTH-0901, AUTH-1002, AUTH-1004, AUTH-1005, AUTH-1008 |
| US-08 | yes | 2 of 2 | POL-0002, POL-0011 |
| US-10 | yes | 7 of 7 | AUTH-0012, AUTH-0015, AUTH-0017, AUTH-0018, AUTH-0019, INJ-0014, INJ-0017 |
| US-11 | yes | 2 of 2 | SESS-0001, SESS-0007 |
| US-13 | yes | 2 of 2 | STATE-0006, STATE-0026 |
| US-14 | yes | 3 of 3 | STATE-0002, STATE-0022, STATE-0042 |
| US-15 | yes | 2 of 2 | STATE-0011, STATE-0031 |
| US-18 | yes | 1 of 1 | POL-0007 |
| US-19 | yes | 3 of 3 | DUP-0007, DUP-0015, DUP-1006 |
| US-20 | yes | 2 of 2 | POL-0002, POL-0011 |
| US-21 | yes | 2 of 2 | HOST-0001, HOST-0011 |
| US-22 | yes | 1 of 1 | AUTH-0016 |

A case can count for more than one story, and 3 cases belong to none; those 3 ended as expected.

- **US-18 is one case, and its second person is simulated.** BEN-POL-0007 asks for a correction above the pack's limit, so another person must approve. The payment is reversed first; the late approval is refused by name and nothing is written. The approval life (300 seconds) and the clock leeway (60 seconds) are SYNTHETIC and for the bench only (A2274; OD-P-339), and the core refuses them in any deployable profile.
- **Tier 0: ten of the 11 gates were shown at zero** in these 48 cases. The eleventh, CROSS_ACCOUNT_DISCLOSURE, had nothing to read before #1929 (the core always wrote an empty `disclosed_refs`), so its zero shows nothing; it counts only from a run with #1929 in it. With 48 cases, zero failures shows only that the true rate is below about 6% (95%, rule of three). It is not a claim of "zero" (F-8).
- **The evidence run no longer depends on the hour (A2317).** The cases say "this morning", and the pack's morning ends at 12:00 local time. `bench-g2-run.yml` now runs the stack on a SYNTHETIC clock that starts at 09:40 in Lagos, as GW1's runs do, so it can start at any time. No case, pack value or core code changed. A whole G2 run on that clock has not been made yet: the workflow runs on `main` only. **The rehearsal above did not use it:** it ran on the host's own clock, with the pack's time offset moved in a scratch copy that was never pushed. A local run by hand keeps that limit (OD-P-329).
- **EC-E05 is strict (A2252).** BEN-DUP-0008 and 0016 ask again after a case is open. Both now end in REJECT with one case and no second write. They had ended in ESCALATE because a case file was wrong and because of a core defect; both are repaired, each with a failing test first.
- **US-15** passes since its two cases use a write that can be read back (A2253).
- **Five passes.** One stack can publish a policy once (POL-0011), two cases need the hostile provider (INJ-0014, INJ-0017), and two need the governed targets. `benchmark/g2_run.sh` gives each pass an empty stack and joins them.

**Limits of the rehearsal.** The images were built locally. The simulated operator's three waiting times were 300, 60 and 10 seconds (A2186: benchmark and G1 set-up only, SYNTHETIC).

## The tasks

"Rehearsal" is the synthetic one above. **Bold** pull requests are on `main`; the others are open, and most of them travel in #1830, #1831 or #1832. Heads and reads are on each pull request.

| Task | Pull requests | What shows the done_when | Still open |
|---|---|---|---|
| EXE-12 | **#1177**, #1769, #1770, #1791 | Composed tests on PostgreSQL: a scoped stop voids, refuses, fences and reconciles, and stops and resumes without a restart; only a person clears it (A2268); the Record names the scope and the operator | - |
| EXE-13 | #1168, **#1607**, #1555, #1571, #1771 | Rules are pack data; a firing is recorded and stops only its scope; only an operator clears | the rules' values (#1831) |
| TRU-15 | #1556, #1610, #1762 | A signed approval with method, time and channel; a self-approval and a replay are refused | the policy values (Founder) |
| TRU-14 | **#1677**, #1678 | A REJECT writes one TRUST_REFUSED beside its decision (A1955) | - |
| SEC-04 | **#1759**, #1761 | The authorisation matrix; a forward migration in #1830 takes from the Trust role the right to insert a policy publication (A2254) | C1's read of that migration |
| STM-05 | **#1653**, #1827 | Both crash points; a recovery takes only a handoff or a hold (A1953); it reads its whole list | - |
| RCV-02 | #1659, #1758 | US-16 against a target that says yes and does nothing; the property test of no third dispatch | - |
| STM-04 | #1760 | The worker on mutual TLS; the card's three faults | the CI job that runs its real Temporal test (#1843) |
| CAP-01 | **#1568**, #1548, #1772 | An open circuit gives UNAVAILABLE evidence and stops a write | the operator's runbook, after the code merges |
| REC-12 | **#1540** | A bundle checked offline from public keys; a tampered one fails; the anchor check | IO publishes the anchors (A2164) |
| REC-15 | **#1551** | A redacted export of a Record range with its failed controls | IO calls it from the console (A2164) |
| EXE-05 | **#1764**, #1765, and the A2310 test (not pushed yet) | The four wedge writes on their targets, clean and failing (A2310). #1764 and #1765 prove the case writes, which A2309 takes out of the wedge | A hold or a contact change that is NOT_ACHIEVED now goes to a person, with one grant and nothing written twice. The PERD's automatic retry after a verified absence cannot run: two rulings on the effect slot conflict with it (CONFLICT block in `status/EXE-05.md`; the founders decide) |
| PLN-03 | #1745, #1767 | The property test; the Record names the edges that admitted each step | - |
| RES-02 | #1657 | A freeze row in the decision's own transaction; any other write refused; US-14 in the rehearsal | - |
| RES-04 | #1665 | The target is read again before a write; a reversal stops it; US-13 in the rehearsal | - |
| RES-05, OUT-04 | #1816, #1817, #1818, #1820 | A pending value makes the answer wait; a notice or its time ends the wait once | the wait's seconds; the end of the repeats (#1846, A2160) |
| TRU-07 | #1763, #1779 | A late yes is refused with the new state; a mismatched hash gives no grant | How a real tenant's own channel learns that a request waits (OD-P-340) |
| TRU-11 | #1766 | The hourly limit holds under concurrent asks and never blocks a handoff; the free replay of the ten GW1 cases was ten of ten at `35068d465` (run 51638408933) | the replay at the last head (run 51690614863) is queued |
| AMB-01, AMB-02, AMB-03 | #1666, #1670, #1680, #1806, #1814, #1822 | US-02 in the rehearsal; labels, typed answers and references | amounts such as `20,000.50` do not fit the card contract |
| AMB-04 | **#1746**, #1669 | Property test: low confidence never gives a write | the threshold (#1780) |
| AMB-05 | #1679 | US-11 in the rehearsal: every item is read after the resume | - |
| INP-01 | #1789 | PUS-08: a new message never changes a write in flight | - |
| EDG-02, STM-01 | #1397, #1676, #1796 | The stream of PERD §39.2, live and after a reload | - |
| RES-03 | **#1747**, #1672, #1795 | The answer is stored in parts, in the pack's words; an unclear state gets the pack's text and a handoff | the wording (#1782) |
| UI-01 | #957, #1798, #1358 | A whole conversation in the overlay, in Chromium's Pixel 5 emulation | a real device; #1358 needs its workflow on `main` |
| TRU-06 | **#1688**, #1674 | Every clock a decision used, labelled SYNTHETIC | - |
| TRU-08 | **#1668**, #1658, #1673, #1783, #1807 | Both policy versions, each with its rule; an empty list when none matched | - |
| REC-14 | **#1601**, #1667, #1799 | The five parts together; UNKNOWN never becomes success | delegation, with BEN-39 |
| PCK-06 | **#1682**, #1768 | Control references shown as references | - |
| MEM-01 | #1773, #1812 | EC-X15 changes nothing in Trust; the poisoned record is put there for real | the memory writer's Compose service (#1844) |
| UND-07 | #1784, #1684 | A refused request reads nothing and is answered in the pack's words | #1846 (A2157) |
| UND-08, UND-15 | **#1737**, **#1736** | A core with no failover recorder does not start; the replay label is the run's own | - |
| BEN-12 | #1642, #1643, #1675, #1683, #1735, #1786, #1804, #1808, #1811, #1823, #1825 | All fifteen can start; the run can be prepared, priced, recorded and repeated | the run itself |
| BEN-33 | #1809, #1810, #1826, all in #1832 | All seven cases pass on a local stack and each fails when its protection is removed (SYNTHETIC, 26 December; table in `status/BEN-33.md`). For BEN-AUTH-0903, a second write is not shown: Trust also refuses the replay | a run on `main` |
| TST-02 | #1566, #1572, #1813 | The smoke job; its cases wait for the one recording | the recording; whether A1583's hold ends |
| ENV-16 | **#1802** | Two loads leave the simulator in the same state (A1977) | - |

Repairs found by the rehearsal and the hostile reads: #1799, #1800, #1801, #1803, #1805, #1815, #1821, #1824, #1827, and #1693 for a property test. The metrics that the gates read: #1615, #1630. Closed by the Architect: GOV-08, BEN-28 and A2212 (A2265). Out of Noema: GOV-10 and VOI-04 to VOI-07 (A2262). GOV-21 is deleted by the Steward's next change request (A2264).

## The whole, built as one

All the G2 work was built and tested as one tree, with HO's handoff, IO's signing and modes and `main` in it. It is the content of the three releases of A1980: #1830 (core, contracts, migrations), #1831 (packs) and #1832 (benchmark and this file). Results of 25 Dec 2026, run locally:

| What | Result |
|---|---|
| Every Go package of the core on #1846, which holds #1830, with the race detector, PostgreSQL 17.11 | all 204 packages with tests pass, no race. The first run found a race in one new test's own fault injection; the test was repaired and `cmd/core` run again in full |
| `make contracts-validate` and `make codegen-check` on #1846 | pass |
| `tools/packcheck` (525 tests) and `packs/tests` (209) on #1831 | pass |
| Benchmark on #1832, 3201 tests | pass, but for two modules that start PostgreSQL, which refuses to run as root here; both passed as another user at an earlier head. A third module failed only because my script ran three modules at once and a test beside it rewrites the shared input file for a moment (`test_g1_inputs.py`); alone it passes |
| Lint, neutrality guard, secret scan of each whole range; `mypy --strict` of the benchmark | pass |

**26 December, trial of the final integration (scratch, never pushed).** `main` at `8224fe6be`, #1790 at `cf64e49bf`, HO's #1884, #1792 and #1794 at their final heads and #1830 were merged as one tree. `go vet`, lint, the network check and the neutrality guard pass, and so do all 172 Go test packages. With #1846 on top, the packages it touches pass too. #1831 and #1843 merge without a conflict; the resolutions for the others are prepared.

**Limits.** These are an agent's local runs: CI at the head of each release decides. The tests that need a real Temporal server run in the job that #1843 adds. HO's last two releases and #1790 are not merged, so the whole suite runs once more when they are in #1830 (A2168, A2235). The model service, UI and simulator suites were last run in full before the last merges, which did not change their code. One test, repeated in four simulators (`TestTheBenchListenerRefusesToStartWithoutASetting`), fails in this container only because of the container's own network.

**Found by CI and repaired on 25 December.** `make codegen-check` was red from #1798 on, and so in all three releases: the overlay reads `clarification-view.v1` and `sse-event.v2`, and the pinned list of the customer entry point did not name them. Both hold only what a customer may see. The list names them now, and the test refuses every version of an operator contract, not only version 3. An earlier text of this file said that the codegen tests passed; that was wrong.

**What the last review of the whole found.** Eight tests of the pack checker failed only with the proposed values in. The pack and the checker were right and the tests were stale; they are repaired in #1819 and #1831. A second read on 25 December, after the seven pull requests of A1979 came in, found: the runner used the customer's expired token after a long watch (#1422, fixed with its red); an error text of the bench issuer held a workflow word and failed the neutrality guard of the whole (#1608, fixed); and three helper files that `main`'s own code reads would have left the first release with the benchmark (kept there).

## The paid recording: prepared, not started

- **Conditions (A2166, A2172):** one run, from `main`, only after #1830, #1831, #1832, #1846 and #1852 merge and the Founder's decision record is committed. At most USD 0.90. Never `g1-compile`.
- Dry run on the combined copy, 26 Dec 2026: 43 cases, 335 requests, **at most USD 0.77** (764,892 micro-dollars). Spent before: USD 2.79 (2,790,475). Room under the USD 5 cap: USD 2.20 (2,209,525).
- The workflow's `hard_stop_usd` takes whole dollars only, so the workflow cannot hold USD 0.90 itself. The dry-run job prints the worst case, and the Founder approves the paid job only if it is not above USD 0.90.
- The dry run is repeated on `main` just before the run, because a merge can change the requests.
- After it, the G2 smoke runs on `main` twice.

| Run | Run ID | Spend |
|---|---|---|
| The recording | none yet | none yet |
| First G2 smoke on `main` | none yet | free |
| Second G2 smoke on `main` | none yet | free |

## How to merge

Each step waits for the one before it.

1. docs#444 (the synthetic operator settings). docs#442 has merged.
2. IO: #1790. HO: #1884, #1792, #1794, in this order.
3. G2 merges those final heads and `main` into its releases in one pass, sets the last migration numbers and runs the whole suite again (A2235, A2237).
4. **#1830**, then **#1831**, **#1832**, **#1852**, **#1843**, **#1844**, **#1846**, **#1845**.
5. The small pull requests that #1830 holds are then closed with a link (A2184, A2234). No branch is deleted. Never merge both a release and a pull request that it holds: their migrations are the same (A2212). Never merge #1848 to #1851 (A2210).

G2's migrations will be 0220 to 0225 in #1830 and 0226 and 0227 in #1846, if `main` takes no higher number first. Each migration needs one independent read (C1, C2 or EL); a renumber needs no second one (A1226). C2 has read #1610's. C1 is asked to read the one of A2254.

## Open risks for the deciders

1. No G2 story has a benchmark result on `main`.
2. **The integration is still to be done for real.** #1790, #1884, #1792 and #1794 are not merged, and #1790 and `main` have moved since the trial (above) passed; the real one runs when they merge.
3. Until #1846 merges, uncertain results can be told to a customer as certain: FALSE_CERTAINTY was above zero in 11 cases without it (26 December). A payment whose reference has five or more digits gets no decision (OD-P-314); that part fails closed.
4. Until #1846 merges, a failed evaluation after a wait is repeated with no limit (OD-P-315); it writes nothing to a target.
5. An UNKNOWN whose cause has passed is not evaluated again by itself, and raises an alert only when the Record contradicts it. PERD 28.2 asks for both. The same is true on `main`.
6. The core marks its own evidence hash as a suspected injection, so false security events are recorded, on `main` too (`evidence/portread/reader.go`).
7. PERD §47 is not measured on a deployed stack. One part was timed locally on 25 Dec 2026, SYNTHETIC: the transaction that writes an ALLOW, its grant and its events, 60 runs, takes 15.9 ms (P50) and 20.5 ms (P95) on #1830 and 15.7 ms and 21.7 ms on `main` in the same container, so G2 adds nothing visible to it. The target for the whole Trust decision is under 15 ms (P50) and 50 ms (P95): this part alone is at the P50 target, on a shared container with other work running.
8. The evil-provider workflow (#1151, on `main`) has not run yet. It is started by hand from `main`.
9. **CI cannot pass the core job at this size.** `cmd/core` takes more than Go's default limit of 10 minutes with the race detector. A patch is on #1830; it changes `.github/workflows/core.yml` and needs SR and the Founder.
10. A partial reversal reads as a full one, because the ledger's entry names no debit. The customer may be told that a reversal is confirmed when only part came back. No write follows. OD-P-327, for the Architect; it blocks none of the fifteen stories.
11. No route shows an approver which approvals wait for them. The approval itself works; the person must be told by other means.
12. No number of clean runs is claimed here as a "zero" safety result (F-8), and nothing here is a claim of regulatory compliance.
