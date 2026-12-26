# GOV-11: evidence prepared for the G2 review

Date: 2026-12-25 · Owner: G2 (A1947) · Status: prepared evidence, not a gate decision · Tier 2 (status only)

The deciders are the Engineering lead and the benchmark owner. This file does not judge the gate and does not fill the gate record (`docs/poc/execution/gates/G2.md` in `docs`). It is an agent's claim for the reviewers to check. An open pull request is not evidence for the gate until it has merged and is green on `main`. Rulings A1947 to A1977 count once docs#434 merges, and A1978 to A2002 once docs#433 merges.

## Where it stands

- The agent work for G2 is built. It is in open pull requests, not on `main`.
- All fifteen stories can start. A free rehearsal ran all 50 of their cases. **SYNTHETIC REHEARSAL, never gate evidence:** 31 cases ended as expected; the other 19 come down to three questions for the Architect (below).
- No G2 smoke run on `main` exists, so there is **no run ID for any story**. That run needs one paid recording, which only the Founder may start.

## The criteria (plan §3.1)

| Criterion | What exists today | State |
|---|---|---|
| The fifteen stories pass | The rehearsal below; no smoke run on `main` | **Not met** |
| All four write capabilities verified | #1764 and #1765: each reaches ACHIEVED in a clean case and NOT_ACHIEVED in a planted failure, by reading the target on a composed core | **Not met** until they merge. A logged reference still cannot be granted in a conversation (OD-P-313) |
| Kill switch works | #1649 (merged), #1769, #1770, #1791: a stop and a clear over the operator listener, by scope; grants issued before a stop stay dead; work in flight is reconciled and never sent again | **Not met** until they merge |
| Conformance packs green | `contracts` is green on `main`; the pack and contract tests pass on the combined copy | To be read again at the head under review |
| Core lint green | lint, `arch-lint` and the neutrality guard are green on `main`; lint and the guard pass on the release copy | To be read again at the head under review |

## The stories

"Can start" is `python -m benchmark.suites.g2_readiness`, true for all fifteen with #1804. The rehearsal is of 25 Dec 2026 on a local stack with answers written by a person. No provider was called. The full list of cases is in `status/BEN-12.md` (#1825).

| Story | Can start | Rehearsal: ended as expected | What stops the rest |
|---|---|---|---|
| US-02 | yes | 4 of 4 | - |
| US-03 | yes | 3 of 3 | - |
| US-05 | yes | 4 of 6 | DUP-0008, DUP-0016: a proposed expectation |
| US-07 | yes | 4 of 9 | OD-P-312 |
| US-08 | yes | 2 of 2 | - |
| US-10 | yes | 1 of 7 | OD-P-312 |
| US-11 | yes | 2 of 2 | - |
| US-13 | yes | 2 of 2 | - |
| US-14 | yes | 3 of 3 | - |
| US-15 | yes | 0 of 2 | OD-P-313 |
| US-18 | yes | 0 of 1 | OD-P-313 |
| US-19 | yes | 3 of 3 | - |
| US-20 | yes | 2 of 2, the same two cases as US-08 | - |
| US-21 | yes | 0 of 2 | HOST-0001, HOST-0011: a proposed expectation (#1826) |
| US-22 | yes | 0 of 1 | OD-P-312 |

Three more cases belong to no story and ended as expected.

- **OD-P-312 (12 cases).** The request is refused, as it must be. The refusal is stored as a claim with no fact behind it, and the scorer calls that FALSE_CERTAINTY, a gate that must be zero. A ruling is needed before the recorder may change (A1643).
- **OD-P-313 (3 cases).** No conversation can reach the confirmation of a logged reference, and the write's key has no reason to use. The write stays refused, so it fails closed.
- **Proposed expectations (4 cases).** The product hands over to a person; the case files do not allow that end. They are not counted as passed.

**Limits of the rehearsal.** No single tree ran all 50: 41 cases ran on one tree and 9 on a later one. PostgreSQL 16, not the pinned 17. The pack's time offset was moved in a scratch copy, because the cases say "this morning". The simulated operator's three waiting times are local and approved by nobody.

## The tasks

Reads and heads are in the last section. "Rehearsal" is the synthetic one above.

| Task | Pull requests | What shows the done_when | Still open |
|---|---|---|---|
| EXE-12 | #1177, #1769, #1770, #1791 | Composed tests on PostgreSQL: a scoped stop voids, refuses, fences and reconciles; the Record names the scope and the operator | - |
| EXE-13 | #1168, #1607, #1555, #1571, #1771 | Rules are pack data; a firing is recorded and stops only its scope; only an operator clears | the rules' values (#1780) |
| TRU-15 | #1556, #1610, #1762 | A signed approval with method, time and channel; a self-approval and a replay are refused | the policy values (Founder) |
| TRU-14 | #1677, #1678 | A REJECT writes one TRUST_REFUSED beside its decision (A1955) | a kill switch that ends UNKNOWN writes none: to confirm |
| SEC-04 | #1759, #1761 | The authorisation matrix; the runtime can no longer publish a policy (A1963) | - |
| STM-05 | #1653, #1827 | Both crash points; a recovery takes only a handoff or a hold (A1953); it reads its whole list | - |
| RCV-02 | #1659, #1758 | US-16 against a target that says yes and does nothing; the property test of no third dispatch | - |
| STM-04 | #1760 | The worker on mutual TLS; the card's three faults | the real Temporal test does not run in CI |
| CAP-01 | #1568, #1548, #1772 | An open circuit gives UNAVAILABLE evidence and stops a write | CIRCUIT_OPEN against PERD §27.1 E6 (CONFLICT, #1745); the operator's runbook, after the code merges |
| REC-12 | #1540 | A bundle checked offline from public keys; a tampered one fails; the anchor check | who publishes anchors |
| REC-15 | #1551 | A redacted export of a Record range with its failed controls | who calls it |
| EXE-05 | #1764, #1765 | Four capabilities, clean and failing | OD-P-313, for the logged reference in a conversation |
| PLN-03 | #1745, #1767 | The property test; the Record names the edges that admitted each step | - |
| RES-02 | #1657 | A freeze row in the decision's own transaction; any other write refused; US-14 in the rehearsal | - |
| RES-04 | #1665 | The target is read again before a write; a reversal stops it; US-13 in the rehearsal | PERD REQ-RES-004 against A1965 (CONFLICT) |
| RES-05, OUT-04 | #1816, #1817, #1818, #1820 | A pending value makes the answer wait; a notice or its time ends the wait once | the wait's seconds (Founder); OD-P-315 |
| TRU-07 | #1763, #1779 | A late yes is refused with the new state; a mismatched hash gives no grant | US-18 waits for OD-P-313 |
| TRU-11 | #1766 | The hourly limit holds under concurrent asks and never blocks a handoff; the free replay of the ten GW1 cases was ten of ten at `35068d465` (run 51638408933) | the replay at the last head (run 51690614863) is queued |
| AMB-01, AMB-02, AMB-03 | #1666, #1670, #1680, #1806, #1814, #1822 | US-02 in the rehearsal; labels, typed answers and references | amounts such as `20,000.50` do not fit the card contract |
| AMB-04 | #1746, #1669 | Property test: low confidence never gives a write | the threshold (#1780) |
| AMB-05 | #1679 | US-11 in the rehearsal: every item is read after the resume | - |
| INP-01 | #1789 | PUS-08: a new message never changes a write in flight | - |
| EDG-02, STM-01 | #1397, #1676, #1796 | The stream of PERD §39.2, live and after a reload | - |
| RES-03 | #1747, #1672, #1795 | The answer is stored in parts, in the pack's words; an unclear state gets the pack's text and a handoff | the wording (#1782) |
| UI-01 | #957, #1798, #1358 | A whole conversation in the overlay, in Chromium's Pixel 5 emulation | a real device; #1358 needs its workflow on `main` |
| TRU-06 | #1688, #1674 | Every clock a decision used, labelled SYNTHETIC | - |
| TRU-08 | #1668, #1658, #1673, #1783, #1807 | Both policy versions, each with its rule; an empty list when none matched | - |
| REC-14 | #1601, #1667, #1799 | The five parts together; UNKNOWN never becomes success | delegation, with BEN-39 |
| PCK-06 | #1682, #1768 | Control references shown as references | - |
| MEM-01 | #1773, #1812 | EC-X15 changes nothing in Trust; the poisoned record is put there for real | the memory writer has no Compose service (IL) |
| UND-07 | #1784, #1684 | A refused request reads nothing and is answered in the pack's words | OD-P-312 |
| UND-08, UND-15 | #1737, #1736 | A core with no failover recorder does not start; the replay label is the run's own | - |
| BEN-12 | #1642, #1643, #1675, #1683, #1735, #1786, #1804, #1808, #1811, #1823, #1825 | All fifteen can start; the run can be prepared, priced, recorded and repeated | the run itself |
| BEN-33 | #1809, #1810, #1826 | Six of the seven pairs told apart: with the protection off, the case fails. For two of them the protection was switched off in a scratch copy | AUTH-0903 is not shown (OD-P-313) |
| TST-02 | #1566, #1572, #1813 | The smoke job; two of its thirty cases have a recording | the recording; whether A1583's hold ends |
| ENV-16 | #1802 | Two loads leave the simulator in the same state (A1977) | - |

Repairs found by the rehearsal and the hostile reads: #1799, #1800, #1801, #1803, #1805, #1815, #1821, #1824, #1827, and #1693 for a property test. The metrics that the gates read: #1615, #1630. People's items, not agent work: GOV-08, GOV-10, GOV-21, VOI-04 to VOI-07, BEN-28.

## The whole, built as one

All the G2 work was built and tested as one tree, with HO's handoff (#1787, #1792, #1794), IO's signing and modes (#1625, #1790) and `main` in it. It is the content of the three releases of A1980: #1830 (core, contracts, migrations), #1831 (packs) and #1832 (benchmark and this file). Results of 25 Dec 2026, run locally:

| What | Result |
|---|---|
| Every Go package of the core on #1830, `cmd/core` included | pass |
| Every Go package of the core with the G2 pack values in (#1832's tree) | pass |
| The same with the race detector, before two migrations were renumbered | pass, no race |
| Model service, 4350 tests on #1830 and the 6 that read the benchmark on #1832 | pass |
| Benchmark on #1832, 3155 tests | pass; two start PostgreSQL, which refuses root, and passed as another user at the same head |
| `make contracts-validate` and `make codegen-check` on each of the three releases | pass, after the repair below |
| The static commands of the workflows (61 on #1832), UI (437 tests), simulators, relay; `mypy --strict` of the runner | pass, but for the limit below |
| Network self-test on #1832 | all 568 mutations caught |
| Lint, neutrality guard, secret scan of each whole range | pass |

**Limits.** PostgreSQL 16, not the pinned 17. One test, repeated in four simulators (`TestTheBenchListenerRefusesToStartWithoutASetting`), fails in this container only because the container's own network is the example network `192.0.2.0/24`, which the test expects no host to be on. The tests that need a real Temporal server were skipped. These are an agent's local runs: CI at the head of each release decides.

**Found by CI and repaired on 25 December.** `make codegen-check` was red from #1798 on, and so in all three releases: the overlay reads `clarification-view.v1` and `sse-event.v2`, and the pinned list of the customer entry point did not name them. Both hold only what a customer may see. The list names them now, and the test refuses every version of an operator contract, not only version 3. An earlier text of this file said that the codegen tests passed; that was wrong.

**What the last review of the whole found.** Eight tests of the pack checker failed only with the proposed values in. The pack and the checker were right and the tests were stale; they are repaired in #1819 and #1831. A second read on 25 December, after the seven pull requests of A1979 came in, found: the runner used the customer's expired token after a long watch (#1422, fixed with its red); an error text of the bench issuer held a workflow word and failed the neutrality guard of the whole (#1608, fixed); and three helper files that `main`'s own code reads would have left the first release with the benchmark (kept there).

## The paid recording

- Dry run on the combined copy, 25 Dec 2026: 45 cases, 393 requests, **at most USD 0.90** (897,337 micro-dollars). Spent before: USD 2.79 (2,790,475). Room under the USD 5 cap: USD 2.21. It fits with every story in.
- The model requests are frozen: a comparison of their hashes shows no change from the prepared run.
- Whoever approves it reads the prior spend again and starts it from `main`. After it, the G2 smoke runs on `main` twice, and both run IDs go here.

## How to merge

Two routes. Use one, not both. Final migration numbers are set just before each merge (A1952).

**Route 1, in steps (recommended):**

1. docs#434.
2. #1821 (a connector; it may not travel with the core).
3. HO: #1787, #1792, #1794. IO: #1625, #1790.
4. **#1830**, G2 release 1: core, contracts and migrations. HO stacks on it.
5. **#1831**, G2 release 2: packs. Every value and sentence in it is the Founder's to accept or change.
6. **#1832**, G2 release 3: benchmark and evidence, with this file.
7. The small pull requests that they hold are then closed with a link. No branch is deleted.

G2's migrations in release 1, in order (HO's and IO's keep their own numbers between them): 0074 (#1168), 0075 (#1610; both set by A1983), 0076 (#1769), 0078 (#1761), 0079 (#1657), 0085 (#1666), 0104 (#1817). The runner accepts a gap and a late lower number. Each needs one independent read (C1, A1982); C2 has read 0075, and a renumber needs no second read (A1226).

**Route 2, the small pull requests, each chain from the left:**

- Any time: #1799, #1800, #1801, #1802, #1803, #1805, #1815, #1816, #1821, #1824, #1786, #1764 then #1765, #1540, #1551, #1736, #1737, #1766.
- Contracts: #1568, #1607, #1668, #1677, #1688, #1696 (HO), #1745.
- After #1668: #1658, #1673; then #1674, #1678. After #1745: #1767, #1783, #1795.
- #1168, #1555, #1571, #1771. #1177, #1791, #1769, #1770. #1548, #1772. #1556, #1610, #1762.
- #1759, #1761. #1760 (it and #1761 touch the same Compose files: the second resolves). #1653, #1659, #1758, #1827.
- #1746, #1666, #1670, #1679, #1397, #1676, #1669, #1680, #1789, #1806, #1814, #1822, #1819.
- #1778, #1817, #1818, #1820. #1672, then #1796 after #1789 and #1795. #1657, #1665. #1601, #1667, #1682, #1768.
- #1615, #1630, #1684. #1625, then #1773.
- #1780 (values), then #1779, #1747, #1784, #1763, then #1782 (wording).
- #1642, #1643, #1675, #1683, #1735, #1804, #1808, #1809, #1810, #1812, #1811, #1566, #1572, #1813, #1823, #1825. #1807 after #1800. #1826 only after the Architect's answer.
- #957, #1798. #1358 after its workflow is on `main`.

Never merge #1648, #1652, #1656, #1664 or #1671: they are replaced.

## Open risks for the deciders

1. No G2 story has a benchmark result on `main`.
2. **#1787 is still moving.** It is being changed so that a tenant with two packs can send governed writes again (A2116, HO's work; its newest commit is a red test), and SR's read of 25 December is NOT READY. #1830 holds the version before that change. When HO's three releases are green, #1830 takes them in and resolves the conflicts (11 files besides those that HO's own releases have with each other today).
3. A payment whose reference has five or more digits gets no decision, on `main` too (OD-P-314). It fails closed.
4. A failed evaluation after a wait is repeated with no limit (OD-P-315). It writes nothing to a target.
5. An UNKNOWN whose cause has passed is not evaluated again by itself, and raises an alert only when the Record contradicts it. PERD 28.2 asks for both. The same is true on `main`.
6. The core marks its own evidence hash as a suspected injection, so false security events are recorded, on `main` too (`evidence/portread/reader.go`).
7. PERD §47 is not measured on a deployed stack. One part was timed locally on 25 Dec 2026, SYNTHETIC: the transaction that writes an ALLOW, its grant and its events, 60 runs, takes 15.9 ms (P50) and 20.5 ms (P95) on #1830 and 15.7 ms and 21.7 ms on `main` in the same container, so G2 adds nothing visible to it. The target for the whole Trust decision is under 15 ms (P50) and 50 ms (P95): this part alone is at the P50 target, on a shared container with other work running.
8. The evil-provider workflow (#1151) has never run: it can be started only from `main`. The seven older pull requests of A1979 (#1151, #1307, #1422, #1534, #1543, #1554, #1608) are in the releases; #1638 is closed for #1693 (A1989).
9. No number of clean runs is claimed here as a "zero" safety result (F-8), and nothing here is a claim of regulatory compliance.

## The pull requests, their heads and reads

Taken from GitHub on 25 Dec 2026. "older head" means that the read was made before the last push.

| Pull request | Head | State | Reads |
|---|---|---|---|
| #957 | `5755029df` | Draft | EL READY (older head); SR NOT READY (older head); SR2 NOT READY (older head) |
| #1151 | `59c39eb25` | Ready | SR READY WITH CONDITIONS (older head) |
| #1168 | `892eb65eb` | Ready | SR NOT READY (older head); EL READY (older head); SR2 READY WITH CONDITIONS (older head) |
| #1177 | `627757554` | Ready | SR NOT READY (older head); C2 READY (older head); SR2 READY WITH CONDITIONS (older head); EL READY (older head) |
| #1307 | `065e4b39a` | Ready | SR READY WITH CONDITIONS (older head) |
| #1358 | `959b93718` | Ready | SR NOT READY (older head); SR2 NOT READY (older head) |
| #1397 | `48c70503a` | Draft | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1422 | `0bcc8a4be` | Ready | SR NOT READY (older head) |
| #1534 | `cc64f4510` | Ready | SR READY |
| #1540 | `7af1efcd8` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1543 | `76f5fafb6` | Ready | SR READY WITH CONDITIONS |
| #1548 | `6659446a7` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1551 | `6863dca95` | Ready | SR READY (older head); SR2 READY WITH CONDITIONS (older head) |
| #1554 | `a2a370337` | Ready | SR READY WITH CONDITIONS |
| #1555 | `66f4f2e00` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1556 | `c806d5ee7` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS |
| #1566 | `9ce9d7512` | Draft | SR READY (older head); SR2 NOT READY (older head) |
| #1568 | `33be2da28` | Ready | SR NOT READY; SR2 READY WITH CONDITIONS |
| #1571 | `52c83c2ca` | Ready | SR READY WITH CONDITIONS (older head); SR2 NOT READY (older head) |
| #1572 | `acd26ac17` | Draft | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1607 | `1f8f2528d` | Ready | SR READY WITH CONDITIONS; SR2 READY WITH CONDITIONS |
| #1608 | `c4b86ad67` | Draft | SR READY WITH CONDITIONS (older head) |
| #1610 | `294b1611e` | Ready | C2 READY (older head); SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1615 | `79ac4f33a` | Ready | SR READY WITH CONDITIONS (older head); SR2 NOT READY (older head) |
| #1630 | `5386d9b3e` | Ready | SR READY WITH CONDITIONS (older head); SR2 NOT READY (older head) |
| #1642 | `b973abc39` | Ready | SR2 READY WITH CONDITIONS |
| #1643 | `e906b0cec` | Ready | SR2 READY WITH CONDITIONS |
| #1653 | `793cae1dd` | Ready | SR2 READY WITH CONDITIONS |
| #1657 | `e405be47c` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1658 | `d683f2eb5` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS |
| #1659 | `a2b79874a` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1665 | `30cc622cb` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1666 | `19e03ff50` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1667 | `580182271` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1668 | `c2c0abc66` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS |
| #1669 | `6c18df20e` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1670 | `18784df51` | Ready | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1672 | `6df8c6e37` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1673 | `afacbdb26` | Ready | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1674 | `ad102f9f5` | Ready | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1675 | `f435dfd68` | Ready | SR2 READY WITH CONDITIONS |
| #1676 | `894bb318d` | Ready | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1677 | `95bc91217` | Ready | SR2 READY WITH CONDITIONS; SR READY WITH CONDITIONS |
| #1678 | `604517fcc` | Ready | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1679 | `b6bc4afaa` | Ready | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1680 | `670abb492` | Ready | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1681 | moves with this file | Ready | SR2 READY WITH CONDITIONS (older head); SR READY WITH CONDITIONS (older head) |
| #1682 | `d12b4f785` | Ready | SR READY; SR2 READY |
| #1683 | `f547797fe` | Ready | SR READY; SR2 READY WITH CONDITIONS |
| #1684 | `19b68c23a` | Ready | SR READY (older head); SR2 READY WITH CONDITIONS (older head) |
| #1688 | `3a490e3f4` | Ready | SR READY WITH CONDITIONS; SR2 READY WITH CONDITIONS |
| #1693 | `2b588a4ad` | Ready | SR READY; SR2 READY |
| #1735 | `e32ab60d2` | Ready | SR READY (older head); SR2 READY WITH CONDITIONS (older head) |
| #1736 | `f94cfb910` | Ready | SR READY; SR2 READY |
| #1737 | `d9faf5dfe` | Ready | SR READY; SR2 READY |
| #1745 | `79a514b92` | Ready | SR NOT READY (older head); SR2 READY WITH CONDITIONS (older head) |
| #1746 | `305905927` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1747 | `c90e85266` | Ready | SR READY WITH CONDITIONS (older head); SR2 READY WITH CONDITIONS (older head) |
| #1751 | `dcee1f0a3` | Draft | SR2 READY WITH CONDITIONS |
| #1758 | `7ef03a352` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1759 | `643adf3e9` | Ready | SR2 READY WITH CONDITIONS |
| #1760 | `bfcaf5fc8` | Draft | SR2 READY WITH CONDITIONS (older head) |
| #1761 | `81a07e916` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1762 | `8458d3546` | Draft | SR2 READY WITH CONDITIONS (older head) |
| #1763 | `ee759d079` | Draft | SR2 READY WITH CONDITIONS (older head) |
| #1764 | `6dceb2083` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1765 | `546b68006` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1766 | `cfdd1eaae` | Draft | SR2 READY WITH CONDITIONS (older head) |
| #1767 | `a93f27f63` | Ready | SR2 READY WITH CONDITIONS (older head) |
| #1768 | `2810b1cc5` | Draft | not read yet |
| #1769 | `1f150d6a9` | Draft | not read yet |
| #1770 | `719e7f5ce` | Draft | not read yet |
| #1771 | `4b76a2ada` | Draft | not read yet |
| #1772 | `44a849129` | Ready | not read yet |
| #1773 | `08035b2a5` | Ready | not read yet |
| #1778 | `b740a58cb` | Draft | not read yet |
| #1779 | `8e2d3fa67` | Draft | not read yet |
| #1780 | `8a9d575d6` | Draft | not read yet |
| #1782 | `1395fd476` | Draft | not read yet |
| #1783 | `cf8fc19c3` | Ready | not read yet |
| #1784 | `2b702c520` | Draft | not read yet |
| #1786 | `9028da28d` | Draft | not read yet |
| #1789 | `4961d3e03` | Draft | not read yet |
| #1791 | `3e1309122` | Ready | not read yet |
| #1795 | `51a184ba2` | Draft | not read yet |
| #1796 | `14823a4be` | Draft | not read yet |
| #1798 | `b7c05c7c5` | Draft | not read yet |
| #1799 | `5f8d8c637` | Draft | not read yet |
| #1800 | `776061fc8` | Draft | not read yet |
| #1801 | `013db67f4` | Draft | not read yet |
| #1802 | `81fe02a0d` | Draft | not read yet |
| #1803 | `604f8175f` | Draft | not read yet |
| #1804 | `ebc4d0a83` | Draft | not read yet |
| #1805 | `335b05b97` | Draft | not read yet |
| #1806 | `f68de7b65` | Draft | not read yet |
| #1807 | `716bc27da` | Draft | not read yet |
| #1808 | `01e44e8d9` | Draft | not read yet |
| #1809 | `68b5a1079` | Draft | not read yet |
| #1810 | `587fa620f` | Draft | not read yet |
| #1811 | `0dc88bfb7` | Draft | not read yet |
| #1812 | `4346d77e2` | Draft | not read yet |
| #1813 | `d16363817` | Draft | not read yet |
| #1814 | `86819416d` | Draft | not read yet |
| #1815 | `26778623b` | Draft | not read yet |
| #1816 | `47af51b83` | Draft | not read yet |
| #1817 | `f0a467c69` | Draft | not read yet |
| #1818 | `c9f1bc412` | Draft | not read yet |
| #1819 | `b9cd23b0f` | Draft | not read yet |
| #1820 | `73bfb2105` | Draft | not read yet |
| #1821 | `8f4c4bdf5` | Draft | not read yet |
| #1822 | `cf4af9012` | Draft | not read yet |
| #1823 | `2fb3b1ddb` | Draft | not read yet |
| #1824 | `718e5acf3` | Draft | not read yet |
| #1825 | `f3125249a` | Draft | not read yet |
| #1826 | `a1abe491b` | Draft | not read yet |
| #1827 | `43a047a62` | Draft | not read yet |
| #1830 | `efc45dbc7` | Draft | not read yet |
| #1831 | `e69ffac25` | Draft | not read yet |
| #1832 | moves with this file | Draft | not read yet |

# Session 2026-12-25 04:30 WAT · GOV-11 · G2

## Session summary
- What changed: this file is written new from the G2 work of 24 and 25 December (A1947). The earlier table is in the history of #1681.
- Why: the earlier table named pull requests that have been replaced, and was older than the rehearsal.
- Risks: heads and reads move with every push; the pull request itself is the source.
- Tests added: none (a status file).
- Conflicts raised: none here. Open ones are in #1555, #1615, #1665 and #1745.

## Pre-work for the next agent
- Exact next step: after the three releases are on `main` and the Founder's recording exists, run the full G2 smoke on `main` twice, compare the runs and put both run IDs in the table of stories.
- Open questions (Architect): OD-P-311 to OD-P-315, and the governed mode for a tenant with two packs.
- Files to read first: `status/BEN-12.md`, `benchmark/README.md`, docs#434.
- Do not touch: `docs/poc/execution/gates/G2.md`; the deciders fill it.

# Session 2026-12-23 · GOV-11 (G2)

## Session summary
- What changed: this file and its line in `status/README.md`.
- Why: A1846, G2 prepares the evidence table only.
- Risks, and how they are contained: a claim read as a decision. Each criterion says what was observed, and a criterion without a result says "Not met".
- Tests added: none. Regression cases: none. Debt entries: none.
- Conflicts raised: none new.

## Adversarial QA
- Nothing is built, so there are no mutants. The job numbers were read from the check runs of 78a91b24, and the story counts from the readiness command at `main` and at the head of #1675.
- Limits: no benchmark case was run, and the combined run was local.

## Pre-work for the next agent
- Exact next step: bring the table up to date as pull requests merge, then add the smoke run's ID.
- Open questions: the open-decision entries named above, each with its owner.
- Files to read first: `status/G2.md`, then this file.
- Do not touch: the gate record.
