# tools/lint

Date: 2026-12-06 · Status: built and in CI; the architecture lint (Go and Python rules) with canaries

## What this is for

This is the architecture lint. It reads the source tree (it does not run it) and fails when code crosses a boundary the [Source of Truth](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md) section 51 forbids: one power importing another's internals, a wall-clock call outside the clock package, a float for money, a provider SDK in the core, a benchmark-aware branch in the core, and so on. Every pull request that touches code is checked by the `arch-lint` workflow. Each rule has a canary tree that proves it can fail (see [canaries/README.md](canaries/README.md)).

## Tasks and requirements

- PLT-03 – tools/lint: forbidden terms, import boundaries, clock, money, mocks, benchmark branches, manifests, cross-service references – tasks.csv says Done
- CON-05 – Money lint (no float, Decimal, NUMERIC, REAL or MONEY on money paths; no literal exponent multiplier) – tasks.csv says In review
- PERD REQs in the plan rows: REQ-NFR-005, REQ-TST-004, REQ-TST-006, REQ-DATA-002, REQ-SEC-002 (PLT-03); REQ-DATA-002 (CON-05); REQ-OPS-003 (cited in this README's decisions)
- SoT: section 51 (CI boundary rules), INV-14, AGENT-04. Money rules M1, M4, M5, M6 are from DEC-2026-10-16 money-and-value-lists (cited in `test_money_rules.py` and the rule table).
- Later rules carry ruling or PR references in the table: A9 (voice), DEC-2026-10-20 (verifier independence), noema#553 and noema#628 (crash hook). tasks.csv has no row I could tie to those rules; they are recorded in the rule table only.
- History: `status/PLT-03.md`, `status/CON-05.md`.

## What is done

Run: `make arch-lint` (or `python3 -I tools/lint/run.py`). Prove the rules can fail: `python3 -I tools/lint/run.py --canaries`.

- `run.py` is the harness. It runs the Go rules (`golint/`, see [golint/README.md](golint/README.md)) and the Python rules (`pyrules.py`, with `ast` and `tomllib`), and with `--canaries` checks every canary tree.
- `test_money_rules.py` covers the edges of the money rules.
- Go rules use `go/parser` and `go/ast` (standard library, no module download).
- 29 rule ids are listed below; 33 canary trees exist in `canaries/` (one per rule, three variants, one clean control).

| Rule id | Fails when |
|---|---|
| `import-boundary` | `trust`, `execution` or `outcome` reaches another of the three, directly or through other packages. Traversal stops at `internal/contracts`. |
| `import-model-client` | `trust`, `execution`, `outcome` or `record` reaches an explanation or model client (path segment `explanation`, `modelclient`, `providers`, `voice`, `understanding`, or `services/model`) |
| `memory-authority` | `trust`, `execution`, `outcome` or `understanding` reaches `record/memory`, directly or through other packages; or non-test code outside `record/memory` names the `memory_observation` table (MEM-01, REQ-MEM-001: memory is data, never authority) |
| `import-adapters` | a package other than `execution`, `evidence` or `adapters` imports `adapters` |
| `clock` | `time.Now`, `time.Since` or `time.Until` outside `platform/clock` |
| `py-clock` | `datetime.now`, `utcnow` or `today` outside the model service's `platform/clock` |
| `money-float-area` | `float32`, `float64` or a float literal in `trust`, `execution`, `outcome` or `record` |
| `money-float-field` | a float on a field or value named `amount*` or `*minor`, or on `Quantity.value`, anywhere in the core |
| `py-money-field` | `float` or `Decimal` on the same names in the model service |
| `money-literal-multiplier` | a literal power of ten (10, 100, 1000, 1e2, `math.Pow10`) multiplies, divides or takes the remainder of a value named `amount*` or `*minor` anywhere in the core; the exponent comes from `contracts/currencies.json` (M1) |
| `money-decimal-field` | a field or value named `amount*` or `*minor` has a `Decimal`, `decimal.Decimal`, `big.Float` or `big.Rat` type in the core (M4) |
| `py-money-multiplier` | a literal power of ten (10, 100, `1e2`, `10 ** n`, `pow(10, n)`) multiplies, divides or scales a name or attribute `amount*` or `*minor` in the model service (M1) |
| `money-sql-type` | in `services/core/migrations`, a column or cast named `amount*` or `*minor` is `NUMERIC`, `DECIMAL`, `REAL`, `DOUBLE PRECISION` or `FLOAT`, or any column is `MONEY` (M4). Comments and string literals are not read |
| `forbidden-term` | naira, NIBSS, NIP, BVN, NUBAN, kobo, CBN, ledger_balance, ICD, HIPAA or MSISDN in a core identifier or string literal |
| `manifest-provider-sdk` | a provider SDK in `services/core/go.mod` |
| `manifest-model-db` | a DB driver or Temporal client in the model manifest or lock |
| `mock-library` | a mock library imported in `benchmark/` or any `integration/` package (Go or Python) |
| `benchmark-branch` | a benchmark-aware identifier, string or build tag in the core (`benchmark`, `heldout`, `oracle`, `bench_mode`) |
| `cross-service` | the core references the model service |
| `py-cross-service` | the model service references the core |
| `dockerfile-cross-service` | a service Dockerfile reaches outside its own context |
| `threshold-literal` | a number other than 0 or 1 in non-test code of `trust`, `execution` or `outcome`; thresholds come from `platform/config` |
| `verifier-independence` | `outcome/verifier` reaches `trust/` or `evidence/`, directly or transitively; the verifier uses its own reads (DEC-2026-10-20) |
| `predicate-purity` | `internal/predicate` imports `trust`, `execution`, `outcome` or `record`, an I/O, clock, network, database or random package, or calls `fmt.Print*` |
| `candidates-api-shape` | a `*Response` or `*Candidate` type in `evidence/candidates_api` is not a struct, embeds a type, or has a field outside the allowed candidate fields (no free text) |
| `construct-decision-grant` | `DecisionRecord` is built outside `trust/decide`, or `DecisionGrant` outside `trust/grants` (generated `internal/contracts` and tests exempt) |
| `harness-only-providers` | the model service imports `providers` anywhere except `harness/` (and `providers/` itself); `voice/` may import `providers.speech` and nothing else in `providers` (A9) |
| `pipeline-purity` | `understanding/pipeline` has module-level mutable state, `global`, or imports a database, Temporal, HTTP or agent-framework client |
| `crash-hook` | a `Boundary` field (the crash-point matrix's hook in `execution/ledger`, `execution/controller` and `outcome/verifier`) is set to anything but `nil` by an assignment (also in parentheses), a pointer to the field (`&x.Boundary`), a composite-literal key, or a positional composite literal of a struct that declares it (also an elided element of a slice or map), in a file that is not `_test.go`; declaring, reading, calling, comparing and clearing it are fine (noema#553, noema#628) |

## Decisions

- **Comments are not scanned for forbidden terms.** Documentation may name what the core must not contain. The rule reads identifiers and string literals from the syntax tree, which never includes comments. Terms match whole words after splitting identifiers (`NIPCode` is `nip`, `code`; `unipolar` does not match).
- **Imports are checked by syntax, transitively.** The graph of in-module imports is built from the parsed sources, so the lint also works on a canary tree that is not a buildable module.
- **Money rules.** `money-float-area` is stricter than `money-float-field`: the four deciding areas allow no float at all.
- **Money rules are by name, not by type alone** (CON-05). A `Decimal` or `big.Rat` is legitimate for a rate or for the lexicon's spoken-amount conversion (M5), so the rules read the name of the value (`amount*`, `*minor`), as `money-float-field` does. A money value is never a decimal, a float or a literal-scaled number (M1, M4, M6).
- **`threshold-literal`** allows only 0 and 1 in the three decision areas, so a threshold, TTL, margin or budget cannot be written inline (REQ-OPS-003).

## What is not done

No TODO in `run.py` or `pyrules.py` names an unbuilt rule, and tasks.csv says PLT-03 is Done. CON-05 is "In review" per tasks.csv; the money rules are in the code and tested by `test_money_rules.py`, but no file in the repo records the review as complete.

## Blockers and constraints

- `tools/lint/` is a protected path (`.github/CODEOWNERS`): both founders review. A change here is Tier 1 (AGENTS.md section 11).
- No rule is weakened to pass a canary. The real lint skips `tools/lint/canaries` by path in the walker only.
- INV-14 and AGENT-04 (no industry or country terms in core) are what `forbidden-term` enforces.
- `threshold-literal` keeps thresholds in `platform/config` (REQ-OPS-003, AGENT-16).

## What it needs

Nothing outstanding. A new rule needs a canary tree and a row in the table above.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `golint/` | Go half of the lint | [golint/README.md](golint/README.md) |
| `canaries/` | One failing tree per rule | [canaries/README.md](canaries/README.md) |
| `services/core` | Linted (Go) | [services/core](../../services/core) |
| `services/model` | Linted (Python) | [services/model](../../services/model) |
| `benchmark/` | Mock-library rule applies | [benchmark](../../benchmark) |
| `arch-lint.yml` | CI workflow that runs it | [arch-lint.yml](../../.github/workflows/arch-lint.yml) |
| `Makefile` | `make arch-lint` | [Makefile](../../Makefile) |
| CODEOWNERS | Protection of this path | [CODEOWNERS](../../.github/CODEOWNERS) |

## How to run its tests

From `arch-lint.yml`:

```
(cd tools/lint/golint && go vet ./... && go test ./...)
python3 -I tools/lint/run.py
python3 -I tools/lint/run.py --canaries
python3 -I -m unittest discover -s tools/lint -p 'test_*.py'
```

I did not run them for this README.

## Sources and gaps

Read: the old README, `run.py`, `.github/workflows/arch-lint.yml`, `Makefile`, tasks.csv rows PLT-03 and CON-05, `.github/CODEOWNERS`. The assignment said "about 140 canary subfolders"; on disk there are 31 canary trees holding 60 files. Gap: the SoT section 51 rule list was not re-read here.
