# tools/lint/canaries

Date: 2026-12-06 · Status: built; data-only trees that prove each lint rule can fail

## What this is for

Each subfolder is a miniature repository (a `services/core` or `services/model` tree with one or two tiny files) that breaks exactly one rule of the architecture lint. `python3 -I tools/lint/run.py --canaries` lints each tree and requires that only that rule fires. A tree named `clean__*` is a positive control: allowed patterns that no rule may flag. The folders hold data only (Go, Python, SQL and Dockerfile snippets) and have no code of their own, so they have no README each. The real lint never scans this folder; the walker skips it by path.

## Tasks and requirements

- PLT-03 – tools/lint (each rule has a canary file that fails CI) – tasks.csv says Done
- CON-05 – Money lint canaries – tasks.csv says In review
- Rule references are in the parent [rule table](../README.md).

## What is done

There are 31 trees holding 60 files. They fall into families. The folder name is the rule id; `__x` marks a variant.

| Family | Canary folders | Rule |
|---|---|---|
| Power imports | `import-boundary`, `import-model-client`, `import-adapters`, `verifier-independence`, `predicate-purity` | Trust, execution, outcome and record do not reach each other, a model client or adapters; the verifier and predicate packages stay independent |
| Clock | `clock`, `py-clock` | No wall-clock outside the clock package (Go and Python) |
| Money | `money-float-area`, `money-float-field`, `money-literal-multiplier`, `money-decimal-field`, `money-sql-type`, `py-money-field`, `py-money-multiplier`, `clean__money-allowed` | No float, decimal, literal multiplier or wrong SQL type on money values; `clean__money-allowed` is the control |
| Terms and test hygiene | `forbidden-term`, `benchmark-branch`, `mock-library`, `mock-library__python` | No industry or country term, no benchmark-aware branch, no mock library in benchmark or integration code |
| Manifests | `manifest-provider-sdk`, `manifest-model-db` | No provider SDK in the core manifest; no DB driver or Temporal client in the model manifest |
| Service separation | `cross-service`, `py-cross-service`, `dockerfile-cross-service` | Core and model service do not reference each other; a Dockerfile stays inside its context |
| Decision-area shape | `threshold-literal`, `candidates-api-shape`, `construct-decision-grant`, `crash-hook` | No inline thresholds; the candidates API has no free text; decision and grant objects are built only where allowed; the crash hook is never set outside tests |
| Model service structure | `harness-only-providers`, `harness-only-providers__voice-llm`, `pipeline-purity` | Providers only through the harness (voice may use speech only); the understanding pipeline is pure |

Only one family folder structure exists (a flat list), so there is no per-family README.

## What is not done

Nothing recorded as missing. Each rule in the parent table has a canary tree; I matched the rule ids to folder names by eye.

## Blockers and constraints

- `tools/lint/` is a protected path (`.github/CODEOWNERS`).
- Never add a `README.md` inside a canary tree: `run.py` treats only directories as canaries and lints their files as source.
- The fixtures are synthetic.
- No rule is weakened for a canary.

## What it needs

A new rule needs a new tree here.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| `tools/lint/run.py` | Harness that lints each tree | [run.py](../run.py) |
| `tools/lint` | Parent: rule table | [README](../README.md) |
| `golint/` | Go half of the lint | [golint/README.md](../golint/README.md) |
| `arch-lint.yml` | Runs `--canaries` | [arch-lint.yml](../../../.github/workflows/arch-lint.yml) |

## How to run its tests

`python3 -I tools/lint/run.py --canaries` (from `arch-lint.yml`). I did not run it.

## Sources and gaps

Read: the folder listing, `run.py`, the parent README, `arch-lint.yml`. Gap: I did not open each canary file; families are inferred from rule ids in the parent table.
