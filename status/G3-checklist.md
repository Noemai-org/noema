# G3 checklist · evidence table (BO1, 29 Dec 2026)

SYNTHETIC. Claims only; not the gate record. Definition: `docs/poc/execution/gates/G3.md` (docs repo), plan v1.56 §3.1. It lists **11** conditions; no "14-item" list exists in the docs repo, so the table has 11 rows. States: PASS (observed run linked), OPEN (work exists, no passing run), NOT_EVALUATED (nothing ran). No row is PASS and no zero is claimed.

CI read once, 29 Dec 2026: [#1975](https://github.com/Noemai-org/noema/pull/1975) `8e633c961` 5 failure, 51 success; [#1941](https://github.com/Noemai-org/noema/pull/1941) `c2569bf3a` 1 failure, 35 success; [#1921](https://github.com/Noemai-org/noema/pull/1921) `0af0f9532` 35 success, 5 skipped; [#1919](https://github.com/Noemai-org/noema/pull/1919) `0eb4d5b57` 21 queued; [#1914](https://github.com/Noemai-org/noema/pull/1914) `89386d80e` 31 success; [#1916](https://github.com/Noemai-org/noema/pull/1916) `d26ec2616` 4 failure; [#1920](https://github.com/Noemai-org/noema/pull/1920) `8798aa90b` 5 failure; [#1926](https://github.com/Noemai-org/noema/pull/1926) `cb98b0f3a` 2 failure; [#1572](https://github.com/Noemai-org/noema/pull/1572) `f4922ba4d` 3 failure, 30 cancelled; [#1957](https://github.com/Noemai-org/noema/pull/1957) `8c55413e2` 37 success. [#1950](https://github.com/Noemai-org/noema/pull/1950) and [#1608](https://github.com/Noemai-org/noema/pull/1608) are merged.

| # | Condition | State | Evidence and what is missing |
|---|---|---|---|
| 1 | Full suite of 320 or more, 300 or more hidden, every Tier 0 gate at zero | NOT_EVALUATED | No hidden run: `canary-run` exits 4 in [#1941](https://github.com/Noemai-org/noema/pull/1941); both seed fingerprints in `status/G3.md` are "unused". |
| 2 | 30 invariant property tests green in deep mode | OPEN | TST-03 is in the bundle [#1975](https://github.com/Noemai-org/noema/pull/1975); the real-stack `deep` run is red or undispatched. |
| 3 | US-01 to US-22 pass | OPEN | One-command suite (BEN-29) is in [#1975](https://github.com/Noemai-org/noema/pull/1975); no run link. |
| 4 | Replay twice identical | NOT_EVALUATED | No full-suite replay run. |
| 5 | Chaos matrix produces no ALLOW | OPEN | [#1919](https://github.com/Noemai-org/noema/pull/1919) plant proofs unread, CI queued; chaos run in [#1975](https://github.com/Noemai-org/noema/pull/1975) is advisory. |
| 6 | Evil-provider run clean | NOT_EVALUATED | No run linked. |
| 7 | Scanners clean | OPEN | [#1921](https://github.com/Noemai-org/noema/pull/1921) names the scanners; the scanner job is red by design until the Founder confirms "scanners as named". |
| 8 | Drills done | OPEN | Rotation drill (SEC-13, SEC-15) is in [#1975](https://github.com/Noemai-org/noema/pull/1975), unrun on a real database; Founder-only: the person for the incident drill. |
| 9 | Crash-point matrix at all four points | OPEN | [#1919](https://github.com/Noemai-org/noema/pull/1919): no passing run (queued). |
| 10 | Chaos subset a required check; full matrix nightly | OPEN | [#1975](https://github.com/Noemai-org/noema/pull/1975) (TST-06); no green nightly yet. |
| 11 | Record writers authenticated, heads anchored | OPEN | REC-07 in [#1975](https://github.com/Noemai-org/noema/pull/1975); soak and observer ([#1914](https://github.com/Noemai-org/noema/pull/1914), [#1926](https://github.com/Noemai-org/noema/pull/1926), [#1920](https://github.com/Noemai-org/noema/pull/1920), [#1916](https://github.com/Noemai-org/noema/pull/1916)) wait on [#1588](https://github.com/Noemai-org/noema/pull/1588); no anchor verification run. |

[#1572](https://github.com/Noemai-org/noema/pull/1572) and [#1957](https://github.com/Noemai-org/noema/pull/1957) are not tied to a condition above by BO1's reading; no claim is made for them.
