# Session 2026-12-27 · NEU-09 · the restated-member exemption (IO)

## Session summary
- What changed: `tools/ci/neutrality_guard.py` gets one new mechanism, `exempt_restated_members` in its config (ruling of 27 Dec 2026, Interim, relayed by the Architect, correction to the first ruling: the guard has no whole-file exemption by design, A1189 and A1204). An entry {path, member, contract, term, count, reason} removes at most `count` `workflow_term` findings of one `term` from one NON-test `.go` or `.py` file of `services/core` or `services/model`, only while `contracts/schemas/<contract>` holds `member` as a property name, the term is a word of the member's name, and the file names the member as a quoted string. A word other than the term, a count above the entry, or any other file is still a finding. An entry fails the run when the contract or the member is missing, the file does not name the member, the file holds fewer hits than `count` (stale: lower it), the reason is empty or the count is not a positive integer. No entry is added here: the config key is optional and the committed config holds none; #1797 adds its one entry (`payload_allow_414.go`, `case_ref_masked`, term `case`, count 1) in its own batch.
- Why: A2309 forbids renaming a merged contract's member, and #1797's `payload_allow_414.go` restates `case_ref_masked` of the merged `customer-answer.v1`, which the guard counted above a baseline of 0.
- Risks, and how they are contained: it could become a back door. It is bound to one file, one word and one count; the entry goes stale and fails when the count drops; it checks the contract really holds the member; it refuses test files, migrations and any contract outside `contracts/schemas/`. Tier 1 path (`tools/ci/`): SR reads it.
- Tests added: `RestatedMembers` in `tools/ci/test_neutrality_guard.py` (REQ-TST-011; INV-14; AGENT-15), 7 tests, red commit `05d2c9a47` (14 failures on main's guard: the same tests run against `origin/main:tools/ci/neutrality_guard.py`; red not observed in CI: queue, A1737).
- Regression cases added: none (not a defect).
- Debt entries: none. Conflicts raised: none.

## Adversarial QA
- Hand mutants, each killed: (1) the exemption is never applied in `scan` (3 failures); (2) the budget is not decremented, so every hit of the word is exempt (1 failure); (3) the stale check is removed (1 failure).
- Boundary cases covered: a second hit of the same word stays a finding; another word in the same file stays a finding; another file with the same member is not exempt; a file that does not name the member keeps its finding; a member the contract does not hold; a missing contract; a term that is not a word of the member; a test file; a migration; a contract outside `contracts/schemas`; empty reason; zero and boolean counts; count above the file's hits.
- A try to break it: a larger count than the file holds fails as stale; a reason of spaces fails; naming a real member of another contract for a word that is not in it fails; the exemption cannot reach a test file or migration (they have their own, narrower exemptions).
- `git diff --stat`: `tools/ci/neutrality_guard.py`, `tools/ci/test_neutrality_guard.py`, this file. gitleaks and the guard on the whole tree are run before the PR.

## Pre-work for the next agent
- Exact next step: after this merges, #1797 adds its one entry and merges main (with the record-event minor renumber).
- Open questions (owner): none. Do not touch: the config of other agents' branches.
