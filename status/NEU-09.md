# NEU-09 · the workflow-term guard ratchet, and the pack schema title of NEU-11's stronger guard

Owner: HO (A1979). REQ-TST-011. SoT: INV-14, AGENT-04. Rulings A1407 (as amended), A1189, A1859, A1988. Stacked on noema#1689 (NEU-11).

# How to regenerate the baseline at a release merge

The baseline (`tools/ci/neutrality_baseline.json`) holds today's counts per file, so it moves when another branch merges. After merging the branches of the release and `origin/main`:

```
git fetch origin main
python3 -I tools/ci/neutrality_guard.py --write-baseline --base-ref origin/main
python3 -I tools/ci/neutrality_guard.py --base-ref origin/main
git add tools/ci/neutrality_baseline.json
```

- The first command counts the merged tree, compares every count with `main`'s own baseline and writes nothing if one is higher; it names the file and the count. The second must exit 0; it is what CI runs.
- A merge conflict in the baseline needs no hand work: the write never reads the file in the tree. Run it with the conflict in place.
- `origin/main` must be merged in first. Otherwise a count that `main` has already lowered shows as raised.
- **The workflow words are seeded once:** as long as `main`'s baseline has no `_seeded` entry, their counts are written at the merged tree's numbers. From the merge that brings the guard to `main`, a higher count is refused, for these words as for the others.
- **So the guard goes into the last release that still adds workflow words to the core.** Tried on 24 Dec 2026 with release A's branch at `03665efbd`: seeded together, it passes; if the guard were on `main` before it, 10 counts in 9 files would be refused (`capability-evidence-record.v1.json`, `compose_escalation_end.go`, `compose_handoff_arrivals.go`, `epochport/forpack.go`, migration `0093`, `gates_t13_t15.go`, `trust/modes/`).

# Session 2026-12-24 15:45 WAT · NEU-09

## Audit: done_when against `main` `6b290025f`
| Item | On `main` | Built here |
|---|---|---|
| Identifier- and string-level patterns for case, escalat, complaint, queue, owner_queue | nothing: the term list holds industry nouns only | `tools/ci/neutrality_workflow.py` `Rule`; `test_a_planted_word_is_found_in_every_scanned_place` (21 plants) |
| They do not match Go's `switch ... case` | nothing | `Rule.go`; `test_the_keyword_is_never_a_finding` (switch, type switch, select, Python match, SQL CASE) |
| The baseline is seeded once and only ratchets down, as A1189 did | the ratchet, and seeding by root only | `seeded_kinds`, `growth(new_kinds=)`; class `SeededKind` |
| The model service is scanned too (A1988) | for the industry nouns | `py_roots`; the Python plants |
| A pack schema may use its own capability ID as its title (A1988) | refused (`fin.` is a term) | `declared_titles`, `own_title`, `_title_exempt`; class `PackSchemaTitle` |

Overlap (AGENTS section 3b): the four guard files are noema#1689's, so this stacks on it. Any branch that changes a count touches the baseline: see the command above.

## The four categories of A1407
1. **Prohibited in universal code:** the findings. 1601 today in 158 files: 1293 in `services/core`, 179 in the contracts, 129 in `services/model`. By word: case 933, escalat 373, queue 123, complaint 99, owner_queue 73.
2. **Generic execution words, and the names A1859 keeps:** `workflow_allowed`, exact names, each with a reason: the state names (and the package and generated constants that hold them), `fin.cap.*`, the internal Temporal names, and `TaskQueue` in its three spellings. `INVESTIGATION_*` holds no guarded word, so it needs no entry, and `INVESTIGATION_QUEUE` would be a finding. In a benchmark contract a case is a test case (`workflow_skip`).
3. **Historical contracts stay readable:** they are scanned like the existing rule scans them, and their counts are in the baseline. A new contract, or a new version file, starts at zero, so it drops the word (A1859: `case_ref` becomes `target_ref` when its version changes).
4. **Domain words in packs, connectors and tests:** not read. Tests are left out here although the industry nouns read them, because a Go test table is `cases` and every new one would fail the ratchet. Generated files are left out because their contract is scanned.

Comments, docstrings and a contract's `description` are not read: A1407 asks for identifiers and strings, and "in that case" is English.

## Red and green
- Red: `1a31cd0d9`, the tests alone. Seen failing in CI after the green was pushed (the queue was longer than 20 minutes, A770): [job 159502016487](https://github.com/Noemai-org/noema/actions/runs/51604757128/job/159502016487). The planted words, the keyword test and the title test fail on their assertions; the seeding tests fail on a name that does not exist yet.
- Green: the commit after it, with the baseline written by the command.

## Adversarial QA
- **Hand mutants: 47 of 47 caught.** One survived the first run (the check would have let a seeded kind be seeded again by a baseline raised by hand to match the tree); the test now covers it.
- **The readers were rewritten for speed**, which the brief asked for ("a few seconds"). CPU time on this machine: about 25 seconds before, 6 to 8 seconds now with the new rule, measured while other builds were running. That the new matcher (`_term_matches`) finds exactly what the old one found was checked three ways:
  - every tracked file of the repository, read by both: 8904 files, 32752 hits, the same words in the same order; and the same Go strings on the same lines in every Go file;
  - 200000 random texts made of the terms, their capitals, separators and the letters whose lower case is odd: the same;
  - the whole guard, old and new: no finding is new, and 12 are gone, each the one `fin` in the title of a file of `packs/schemas/fin/` (A1988). One finding has another line number, in a file with a form feed.
- **No exemption and no old count rose:** `exempt_terms`, `exempt_imports`, `seeded_roots` and the term lists are unchanged; in the baseline, outside the new `workflow_term` counts, nothing is higher than on noema#1689 and 12 counts are lower.
- **Boundary cases:** a name on the keyword's own line; a Python variable called `case`; a quote inside a rune, a comment mark inside a string and the reverse; escapes (`\x63ase`); an unparsable Python file (a finding, never a pass); a baseline with conflict markers; a base with no baseline (nothing is written); a ref that does not exist (an error).
- **Try to break it:**
  - A word built at run time (`"ca" + "se"` in Go), a synonym (`ticket`) or a homoglyph is not seen. Review is the control; the guard is a tripwire.
  - `TaskQueue` is allowed anywhere, so an enterprise queue under that exact name would pass.
  - Removing the `_seeded` mark, or emptying `seeded_kinds`, to seed again: refused when the base has the mark. A change of the guard itself is Tier 1.
  - A pack could declare a capability only to win a title: the id must be in that pack's own namespace and name that very file.

## A deadlock to know about
A new capability's schema and the pack that declares it cannot land in one pull request (`core-frozen-diff`, A1053, A1148). The schema first: its title is not declared yet, so this guard refuses it. The pack first: `test_every_permitted_capability_has_its_schema_file` fails. The brief allows only a **declared** id, so the rule is kept strict and the way out is a ruled entry in `core_frozen_exemptions.json`, as noema#1292 and noema#1466 had. No release of today's order adds a finance schema.

## Session summary
- What changed (PR links): noema#1752, stacked on noema#1689.
- Why: A1407, A1988.
- Risks, and how they are contained: a blocking guard that fails a branch which adds a workflow word; the message names the file and the word, and the command is above.
- Tests added: 22 (`WorkflowTerms`, `SeededKind`, `PackSchemaTitle`, `FasterReading`).
- Regression cases added: none (no bug).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: at the release merge, run the command at the top.
- Open questions (owner): the deadlock above, before the next new capability (the Architect).
- Files to read first: the header of `tools/ci/neutrality_workflow.py`.
- Do not touch: `neutrality_baseline.json` by hand.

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
