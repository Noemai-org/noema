# Status · EXP-01 follow-up · reconstruction.v6, the masked form of a disclosed reference (G2)

## Audit (AGENTS 3a, 3b)
| Item | What `main` has | What was missing |
|---|---|---|
| The reader serves a masked reference | `record/reconstruct/project.go:289`, `list[i] = mask(r)` (A331); `disclosed_refs_test.go` `TestADisclosedReferenceIsServedWithItsLastFourDigitsOnly` | n/a |
| The contract admits it | `reconstruction.v3.json` and `v4.json` type the item as `common.v1.json#/$defs/ResourceRef` (`[A-Za-z0-9_.-]`, no `*`) | a version that admits the masked form |
| A test validates a served masked body | none | the golden of the served body and the contract test |

**Seen before changing anything (28 Dec 2026).** The served body of the US-01 story with a disclosed reference `test.transaction:TX88213` holds `test.transaction:TX*8213`. Validated with `tools/contracts/validate.py`: `reconstruction.v3` and `reconstruction.v4` each give one error, `pattern`, at `sections/.../facts/disclosed_refs/0`: `'test.transaction:TX*8213' does not match '^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$'`. SR2's finding 1 on noema#1929 is right.

Overlap: no open pull request touches `reconstruction.v4.json`, `reconstruction.v6.json` or `legacy-versions.json` at the time of cutting (cut from `origin/main` `42402ea84`).

## Session 2026-12-28 07:30 WAT · EXP-01
### Session summary
- What changed: new `contracts/schemas/reconstruction.v6.json` (v4 with the items of `disclosed_refs` as the new `MaskedResourceRef`, the reader's own `maskedRefRe`); regenerated Go and Pydantic models and registries; `contracts/INVENTORY.md` row and `contracts/README.md` section with the migration note; `legacy-versions.json` and `LEGACY.md` (v4 legacy, allowed references moved to v5); golden `testdata/disclosed_refs_masked_served.json` pinned by a Go test to the reader's output; `tools/contracts/test_exp01_reconstruction_v6.py`; `status/G2.md` section "merged, evidence not counted".
- Why: SR2's blocking finding 1 on noema#1929 (merged with it open); the Architect's ruling 9 of 28 Dec (a contract fix in its own PR, no revert).
- Risks: v3 and v4 are not edited (AGENT-15). Nothing is repointed: the benchmark check (`benchmark/runner/reconstruction.py`) and the core's tests still name v4, so a served body with a masked reference is still refused there until a consumer is repointed to v5; that is a follow-up, named in the README note. v4 is now legacy: no new code may depend on it (A1383).
- Tests added: REQ-AUD-003, REQ-SEC-003, AGENT-15: `test_exp01_reconstruction_v6.py` (8 tests); `TestTheServedMaskedBodyIsTheGoldenTheContractIsCheckedAgainst`.
- Regression cases added: the golden of the served body.
- Debt entries: none. Conflicts raised: none.

### Red first
Red commit `d8bea3caf`: the Go test passes (it pins the reader's current output); the contract test fails with `KeyError: 'reconstruction.v6.json'` in 6 of 8 tests (v5 does not exist) and the two that pass show v3 and v4 refuse the served body at `disclosed_refs/0`. Seen locally; its own CI run was not waited for (the Architect's order of 28 Dec: do not wait for CI), so "red not observed in CI" applies (A770).

### Adversarial QA
- Hand mutants, each caught: the mark admitted in the kind (pattern test and the refusal test fail); the item pointed back to ResourceRef (4 tests fail); an empty id admitted (2 fail); `maxItems` 500 (the equality-with-v4 test fails); in Go, the reader no longer masks (`TestADisclosedReferenceIsServedWithItsLastFourDigitsOnly` and the golden test fail).
- Boundary cases in the test: a bare `TX*8213`, an upper-case namespace, an empty id, a space, `?`, the mark in the namespace and in the kind, 65 marks, a trailing newline; 0, 1 and 50 references pass and 51 fails.
- Try to break: a reader that leaks a whole reference is still caught by the Go test (`88213` must not appear); the schema alone does not mask, it only admits the masked form, and a raw 5-digit id still validates (it did under v4 too), so masking stays the reader's and the payload guard's job (A331, A2318).
- Missed first, found by CI at `614645be1`: `tools/contracts/validate.py` failed `fixtures` ("reconstruction.v6: no valid fixture / no invalid fixture"); I had read only its last lines locally. Fixed by two valid and five invalid fixtures with their expectations; the CI gate is `make contracts-validate`, whose three steps I now run whole before a push.
- Gates: neutrality 0, network 0, codegen `--check` OK, `gofmt -l` empty with the Go 1.24.13 tools, `tools/contracts` suite 1066 tests OK, `tools/contracts/validate.py` PASS, `go test ./record/reconstruct ./internal/contracts` ok on PostgreSQL 17.

## Pre-work for the next agent
- Exact next step: repoint the readers of a served body to v5 (the benchmark check; the core's decode tests), each in its own PR with its own tests; none is done here.
- Open questions: whether SR2's finding 2 (the real-stack planted-fault run, A2323) and finding 3 (A2318 on docs `main`) are met; not touched here.
- Files to read first: `contracts/README.md` (reconstruction.v6), `tools/contracts/test_exp01_reconstruction_v6.py`.
- Do not touch: `reconstruction.v1.json` to `v4.json` (merged, AGENT-15).

# Session 2026-12-29 · EXP-01 · renumbered to reconstruction.v6 (A2382)

- **What changed.** main now carries `reconstruction.v5` (BEN-39 P11, [#1952](https://github.com/Noemai-org/noema/pull/1952), merged), so this change is `reconstruction.v6`: main's v5 plus one definition, `MaskedResourceRef`, and the `disclosed_refs` item reading it. v5 is untouched and is entered in `not_legacy`. Fixtures are renumbered to `reconstruction.v6` (2 valid, 6 invalid, built on main's v5 `full_write_case`); the test is `tools/contracts/test_exp01_reconstruction_v6.py`; the inventory has the row and the migration note; codegen and shape refusals are regenerated.
- **Runner.** `benchmark/runner/reconstruction.py` reads `reconstruction.v6` for a body whose `schema_version` is major 6, `reconstruction.v4` for any other body with payloads, `reconstruction.v3` otherwise. The core still serves an envelope version of `1.0` (`record/reconstruct/build.go`), so a v6-only runner would refuse every body the core serves today.
- **Not done (core, own PR).** The reader does not serve major 6 yet and its golden holds a POLICY_EVALUATED timeline entry that v5 and v6 refuse (ruling 4 of 28 Dec 2026); the test leaves that entry out and says so.
- **Attack pass.** Hand changes that the tests catch: v6's item back to the unmasked `ResourceRef` (the masked-served body is refused); the mark admitted in the kind (invalid fixture); 51 references (invalid fixture); a body of major 5 (invalid fixture). Not run as mutants: the pattern against the Go reader's `maskedRefRe` is compared by `test_the_pattern_is_the_one_the_reader_checks_a_stored_reference_with`.

# Session 2027-01-01 10:00 WAT · EXP-01 · the core reader serves reconstruction.v6 (Founder ruling 5 of 1 Jan 2027, A2382)

## Session summary
- What changed: `record/reconstruct/build.go` serves `schema_version` `6.0` (was `1.0`) and leaves the POLICY_EVALUATED entry out of the `timeline`, the one event type v5 and v6 refuse there (its payload holds core reason codes, INV-02). The event stays in the chain and in the `events` member. The six committed goldens of the reader were moved to that form: `governed_body.v4.json` was rewritten by `go test -update`, and the other four (`disclosed_refs_masked_served.json`, `us01.golden.json`, `us06.golden.json`, `policy_versions.golden.json`), whose tests need the database, by the same change (`schema_version` to `6.0`, POLICY_EVALUATED timeline entries removed), applied by a script that I first checked reproduces the `-update` output of `governed_body.v4.json` byte for byte. The database tests that compare them are read in CI.
- Readers: `benchmark/measure/panel.py` and `evidence_gates.py` read a body of major 6 as reconstruction.v6 and a body of major 1 (recorded before) as reconstruction.v4 as before; any other major is refused.
- Tests, red first: `services/core/record/reconstruct/version6_test.go` (3 tests, failed on `1.0` and on the entry before the change), `benchmark/measure/test_served_v6.py` (5 tests; 2 failed before the change). `tools/contracts/test_exp01_reconstruction_v6.py` no longer patches the golden (the version and the entry are asserted as the reader wrote them, new test added).
- Existing test changed deliberately (not weakened): `tools/contracts/test_reconstruction_golden.py` said the timeline holds one entry for every event; it now says one for every event except POLICY_EVALUATED, and still compares the exact ordered list. That is ruling 5 and v5/v6's own refusal.
- Hand mutants run, each fails a test: the left-out type changed to `INPUT_RECEIVED`; the version changed to `5.0`; the entry left in (the first red).
- Not run here: the reader's database tests (no database in this container, ruling 28); CI reads them.

## Pre-work for the next agent
- The UI's own parser is `parseReconstructionV3`, which has no version pattern; it takes the major 6 body as before. A v6 parser for the UI is not built here.

## Follow-up 2027-01-01 (database tests read here)
- A local PostgreSQL 16 (the container's own) now runs on 127.0.0.1:55501, so the reader's database tests ran. They found four tests that still said the timeline holds a line for every event (`checkCitations`): they now expect every event except POLICY_EVALUATED, in chain order, and compare each line's event. `go test ./record/reconstruct` passes in full (20 s), so the five moved goldens are proved against the reader's own output, not by the script alone.
