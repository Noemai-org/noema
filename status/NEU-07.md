# NEU-07 · universal tests no longer need fin ids or the NGN unit where the code under test is domain-blind

Date: 2026-12-17 · Owner: C2 (rulings A1385, A1398) · Status: the opaque ids and units are neutral where a test proves it; the tests that need the real fintech pack's ids or unit stay as fin-pack conformance tests (A1416)

This file records what was done and what was not. It defines no requirement, contract or decision. The inventory it builds on is `status/NEU-01.md` (noema#1518).

## Method

199 test files were classified NEU-07 and not held (NEU-01 section 8; none is in noema#1516's diff as of its head `192a9202`, 642 files; none is a model pipeline file). In each, the term `fin.` (a pack id prefix) and the unit `NGN` were replaced by `sim.` and `XTA` (the synthetic prefix and unit the neutral tests already use). Then the core suite (`go test ./...` of the core module, with the local pgsodium shim, not committed) and the model suite (`pytest tests`, 3,797 passed, 18 errors on main, the same after) were run. A file whose package failed was restored whole, because a failure shows the test reads the real fintech pack's ids or unit and so is a fin test, not a universal one. Nothing was edited to make a test pass.

## Done

- 86 files changed (80 Go test files, 6 model test files). 47 of the 199 files are now clear of every term; 39 more lost their `fin` and `NGN` findings and keep other terms (payment, ledger, customer and so on: NEU-04 and NEU-05 class words, left for their tasks).
- The baseline: 4,249 findings in 559 files → 3,604 findings in 512 files.
- Both suites run as before: the core suite passes except the three `platform/db` pgsodium-shim tests that fail on main too and `cmd/core`'s `TestTheWholeCoreComposesWithEverySettingAndSeamAndReadyzReportsNoGap`, which failed in the one loaded `./...` run on this branch (and in a loaded run on noema#1520's branch) and passes alone and in a package run, on this branch and on main. I did not run `./...` on main, so I cannot say it fails there; no file of `cmd/core` is changed here.

## Not done, and why

| What | Files | Why |
|---|---|---|
| Tests that read the real fintech pack's ids (`fin.cap.*`, `fin.pol.*`, `fin.src.*`, `fin.transaction:`) or its unit | 113 test files; 865 `fin` and 76 `NGN` findings (directories below) | fin-pack conformance test (A1416); stays in the baseline, no exemption.|
| Files in noema#1516's diff | 31 files | Held until GW1 merges. |
| Two files that assert prompt text of the held model pipeline (A1386) | `services/model/tests/test_remedy_gate.py`, `services/model/tests/test_compile_run6.py` | Held until the fin and acct recordings are committed. |
| The shared model helpers `tests/support_pipeline.py` and `support_swap.py` | 2 files | Their fin ids feed 10 model tests that load the real pack; restored. |
| Files whose only findings are other terms | 34 files | NEU-04, NEU-05 or a later pass; not fin or NGN. |

## Ruling on Q20 (A1416, relayed by the Architect, not yet committed; binding once the Steward's pull request merges)

The 113 test files that exercise the real fintech pack stay where they are, as **fin-pack conformance tests**; an internal Go test cannot move out of its package anyway. A1385's zero applies to non-test core, model, active contracts and active migrations, not to tests. They stay in the baseline ratchet with the reason **"fin-pack conformance test"**. No exemption list is created. The test-file rule of `status/NEU-01.md` section 2 is confirmed. NEU-07 continues only with neutral fixtures where a test does not need fin; moving a test is not in scope.

## Mutation check: do the renamed tests still guard (A1416, the Architect's order)

A renamed test could pass for the wrong reason, so 12 renamed tests that guard a safety rule were checked. For each, the code under test was broken on this branch (the renamed fixtures in place), the package's tests were run, and the file was restored (`git diff` on the code is empty afterwards). Every mutant was caught by a test in a file renamed in this PR; none passed. Two first mutants did not compile (an unused import and an unused variable), so they were rewritten as `|| true` and `&& false` and re-run; their first output is not counted.

| # | Rule | Code broken | Tests that failed (first) |
|---|---|---|---|
| M1 | Evidence older than its limit is stale (INV-17, PERD 18) | `evidence/freshness`: the limit doubled | 7: `TestBoundaryAtLimitMinusAtAndPlusOne` |
| M2 | The strictest freshness limit wins | `evidence/freshness`: the profile limit may only loosen | 8: `TestEffectiveIsTheStrictestOfSourceProfileAndOverride` |
| M3 | A contradiction stands at its window's deadline (REQ-RES-005) | `trust/reconcile`: `now < deadline` becomes `now <= deadline` | 4: `TestRES05AtAndAfterTheDeadlineTheStateIsContradictory` |
| M4 | A grant whose signature fails is refused (INV-03) | `trust/grants`: `Verify` always accepts | 7: `TestAnyChangeToAGrantBreaksItsSignature`, `TestTamperFuzzingIsRejected` |
| M5 | A session of another tenant is refused before any read (INV-12) | `evidence/readseal`: the tenant check removed | 1: `TestAnythingElseThanTheAdaptersTenantIsRefusedBeforeAnyRead` |
| M6 | A success claim with no acknowledgement is refused (INV-04) | `outcome/request`: the acknowledgement check removed | 1: `TestASuccessClaimWithNoExternalAcknowledgementIsRefused` |
| M7 | The margin must be met to auto-resolve | `platform/candidaterank`: the margin test never fires | 5: `TestTheMarginIsExactToTheLastScaledUnit` |
| M8 | A tie at the top never auto-resolves | `platform/candidaterank`: the tie test never fires | 2: `TestTheResolutionMatchesTheVectorsAtEveryThreshold` |
| M9 | An empty forbidden-claim list fails closed | `explanation`: the empty-list refusal removed | 2: `TestAMissingOrUnusableForbiddenFileFailsClosed` |
| M10 | The write is never retried by the workflow engine (AGENT-08) | `workflows`: the write's attempts 1 become 2 | 3: `TestExecuteGrantIsNeverRetriedByTemporal` |
| M11 | A malformed policy document hash is refused | `trust/policystore`: the hash pattern check removed | 1: `TestARequestWithAMissingOrMalformedHashIsRefusedAndWritesNothing` |
| M12 | Digit runs are masked to the last four on the record read (INV-13) | `record/reconstruct`: `mask` returns its input | 160: `TestDigitsJoinedBySeparatorsAreMaskedToTheLastFour` |

No test needed its original fixture restored. The model-side renames (6 files) are ranking and gate tests with a synthetic candidate; they were not mutated here.

## Pre-work for the next agent

- Exact next step: none for NEU-07 until a neutral-fixture candidate appears; the 113 stay as fin-pack conformance tests.
- Files to read first: `status/NEU-01.md` section 8 and the NEU-07 rows; this file's directory list.
- Do not touch: the files in noema#1516's diff and the model pipeline files of A1386.

## The 113 files that stay, by directory (count, directory)

```
  11 services/core/cmd/core
  2 services/core/cmd/policypublish
  3 services/core/evidence/injection
  1 services/core/execution/e2e
  1 services/core/execution/planner
  1 services/core/execution/registry
  3 services/core/explanation
  1 services/core/explanation/factsource
  1 services/core/orchestrator/portadapters/interpreter
  21 services/core/orchestrator/portadapters/trust
  5 services/core/orchestrator/portadapters/trust/intakesources
  1 services/core/outcome/predicate
  4 services/core/outcome/store
  2 services/core/outcome/verifier
  1 services/core/platform/db
  1 services/core/platform/resourceref
  4 services/core/record/replay
  3 services/core/trust/decide
  13 services/core/trust/intake
  5 services/core/trust/intakeadapters
  1 services/core/trust/policy
  1 services/core/trust/policystore
  1 services/core/trust/reconcile/mapping
  9 services/core/trust/recorder
  4 services/core/understanding
  2 services/core/understanding/interpreter
  11 services/model/tests
```

## Proof that only literals changed (SR's request on noema#1524, 17 Dec 2026)

Run from a checkout of this branch with `origin/main` fetched. `FILES` is the list of the 86 changed test files (`git diff --name-only origin/main...HEAD`, test files only). Result at the head: no file differs beyond the two literals (478 `fin.` and 167 `NGN` replaced, 532 lines changed); every file has the same line count, the same ordered test names, the same skip count and the same assertion-call count.

```python
import re, subprocess
FILES = [l.strip() for l in open("files.txt")]
def show(ref, f): return subprocess.run(["git", "show", f"{ref}:{f}"], capture_output=True, text=True).stdout
B = r"(?<![A-Za-z0-9_])"
def norm(s):
    s = re.sub(B + r"(fin|sim)\.", "@", s)
    return re.sub(B + r"(NGN|XTA)(?![A-Za-z0-9_])", "#", s)
TESTS = re.compile(r"^\s*(func Test\w+|def test_\w+|async def test_\w+|class Test\w+)", re.M)
ASSERT = re.compile(r"\b(assert\w*|t\.(Error|Errorf|Fatal|Fatalf|Fail|FailNow)|self\.assert\w+|require\.\w+|pytest\.raises)\b")
SKIPS = ("t.Skip", "pytest.mark.skip", "unittest.skip", "@pytest.mark.xfail")
for f in FILES:
    o, n = show("origin/main", f), show("HEAD", f)
    assert norm(o) == norm(n), f
    assert len(o.split("\n")) == len(n.split("\n")), f
    assert TESTS.findall(o) == TESTS.findall(n), f
    assert len(ASSERT.findall(o)) == len(ASSERT.findall(n)), f
    assert all(o.count(k) == n.count(k) for k in SKIPS), f
print("ok", len(FILES))
```
