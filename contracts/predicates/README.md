# contracts/predicates

Date: 2026-12-06 · Status: language definition plus a shared test corpus (data in `tests/`); two implementations exist, one in Python and one in Go

## What this is for
Packs and the Outcome Verifier need to state conditions, such as "a case exists for this transaction and its status is open". This folder defines the small expression language for those conditions (SoT 43.7) and holds the shared corpus of examples that every implementation must agree on. A pack's predicates are parsed and type-checked when the pack loads. The folder `tests/` holds only data (`corpus.json`, `eval.json`, `generated.json`) and has no README of its own; see "What is done". Terms are in the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements
- OUT-01 – Outcome Verifier ... predicate language v1 (the subset the slice needs) – Done (tasks.csv)
- OUT-02 – Predicate language v1 complete – Done (tasks.csv)
- PCK-02 – packcheck validate, including predicate type-checking – Done (tasks.csv)
- CON-01 – Draft JSON Schemas for every PERD 39 and SoT 43 object – Done (tasks.csv); the old README says "T1" and "T6.1" of DEC-2026-10-20, which are not tasks.csv IDs.
- REQ-VER-002 (tasks.csv); SoT 43.7; INV-21 (determinism, per the generated corpus tests).

## What is done
- The grammar, types, typing rules and error codes (below, kept from the earlier README).
- `tests/corpus.json` (keys `description`, `scope`, `cases`), `tests/eval.json` and `tests/generated.json`. `tests/generated.json` is produced by `services/core/internal/corpus` (`TestGeneratedCorpusIsCurrent`, with an update flag), so do not edit it by hand.
- The Python reference `tools/packcheck/predicate.py` runs the corpus in `tools/packcheck/test_predicate.py`; a local run of that file during this session ran 3 tests, OK.
- The Go evaluator `services/core/internal/predicate` (`parse.go`, `check.go`, `eval.go`) is exercised by the `services/core/internal/corpus` tests.

A small, deterministic expression language over evidence fields: boolean logic, comparisons, `exists`, `count`, field access on evidence entities and time arithmetic. No loops, no calls except the three below, no model. Pack predicates (outcome success predicates, policy conditions, capability and graph pre- and postconditions) are parsed and type-checked at pack load; a predicate that names an unknown entity, field or variable fails the pack.

```
expr    = or
or      = and { "or" and }
and     = not { "and" not }
not     = "not" not | compare
compare = sum [ ("==" | "!=" | "<" | "<=" | ">" | ">=") sum | ["not"] "in" "[" literal { "," literal } "]" ]
sum     = atom { ("+" | "-") atom }
atom    = literal | path | "(" expr ")" | "now" "(" ")"
        | ("exists" | "count") "(" entity "where" expr ")"
path    = name { "." name }
literal = 'text' | integer | integer("s"|"m"|"h"|"d") | "true" | "false" | "null"
```

**Types.** Boolean, String, Integer, Timestamp, Duration, Reference (an opaque ID), Null, and Enum (a closed list of upper-case values). `exists` is Boolean and `count` is Integer; `exists(case where ...)` binds `case` to the evidence entity of that name, and inside it `case.field` is a field of the entity. Outside, a name is a declared variable (a dotted name such as `subject_resource.status` is one variable).

**Typing rules.** `and`, `or`, `not` need Boolean. `==` and `!=` need compatible types (Reference compares with Reference or text; Enum compares with the same Enum or a text literal that is one of its values; `null` compares with anything). `<`, `<=`, `>`, `>=` need Integer, Timestamp or Duration. `Integer +/- Integer` and `Duration +/- Duration` give the same type; `Timestamp +/- Duration` gives Timestamp; `Timestamp - Timestamp` gives Duration. A `where` condition is Boolean. A predicate used by a pack must be Boolean.

**Error codes.** `SYNTAX`, `UNKNOWN_NAME`, `UNKNOWN_ENTITY`, `UNKNOWN_FIELD`, `UNKNOWN_ENUM_VALUE`, `TYPE_MISMATCH`, `NOT_BOOLEAN`.

**One corpus, two implementations.** `tests/corpus.json` lists expressions with the type each must have or the error code each must fail with, over a scope written in the pack's own `evidence_descriptors` and `predicate_variables` shapes. The Python reference (`tools/packcheck/predicate.py`) and the Go evaluator (`services/core/internal/predicate`, T6.1) both run the whole corpus, so they cannot disagree on what is accepted.

Open decisions (AGENT-02): the field vocabulary (`evidence_descriptors`) is not in the SoT or PERD; the null and duration literals are the smallest additions that the SoT examples and PERD section 23.5 need.

## What is not done
- The field vocabulary (`evidence_descriptors`) is not in the SoT or PERD; the null and duration literals are the smallest additions the examples need (AGENT-02 open decisions, from the earlier README).
- `tests/README.md` still says the folder is "Empty", which is stale: it holds three data files. I did not edit it because it sits inside a data-only folder.

## Blockers and constraints
- Contract changes follow AGENT-15 (version bump, migration note, regenerated models). `/contracts/` is a protected path: Founders review ([`.github/CODEOWNERS`](../../.github/CODEOWNERS)).
- Both implementations must pass the whole corpus; no model and no wall clock in predicates (INV-01, INV-21).

## What it needs
- Nothing outstanding recorded, other than the field-vocabulary decision.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| Python reference | Parser and type checker | [`../../tools/packcheck`](../../tools/packcheck/README.md) |
| Go evaluator | Parser, checker, evaluator | [`../../services/core/internal/predicate`](../../services/core/internal/predicate) |
| Corpus tests | Go tests over the corpus | [`../../services/core/internal/corpus`](../../services/core/internal/corpus) |
| Packs | Source of predicates | [`../../packs`](../../packs/README.md) |
| Contracts | Parent notes | [`../README.md`](../README.md) |
| CI | `contracts` workflow | [`../../.github/workflows/contracts.yml`](../../.github/workflows/contracts.yml) |

## How to run its tests
`make contracts-validate` runs `tools/packcheck` tests (including the corpus). Go: `cd services/core && go test ./internal/predicate ./internal/corpus` (the Makefile `test` target runs `go test ./...` there). Python alone: `python3 -I -m unittest discover -s tools/packcheck -p 'test_predicate.py'` (run this session: 3 tests, OK).

## Sources and gaps
- Read: the old README (grammar kept), `tests/README.md`, the corpus keys, `tools/packcheck/test_predicate.py`, the Go package listing, `Makefile`, tasks.csv.
- Not run: the Go tests.
