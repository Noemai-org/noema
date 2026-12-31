# benchmark/bakeoff

Date: 2026-12-06 · Status: working measurement code with one recorded live run (partial); verdict gates frozen

## What this is for
The bake-off measures which way of getting a decision from a model is better for the six understanding tasks a "decision model" could take over (PERD §19.1): the ordinary language-model path (`harness.generate()`) or a decision API (`harness.decide()`, the OpenAI Decisions API). It builds a fixed, synthetic case set, runs each path, and scores accuracy, calibration, flips under rewording, latency and cost, split by language bucket. The founders read its output to choose a model; the code decides nothing. Nothing here touches the core service.

## Tasks and requirements
- BEN-21 – Provider runs: GPT, Gemini and Claude for Understanding – In progress, blocked = true per tasks.csv (REQ-BEN-005).
- Code and tests cite "UND-02" for the model-selection freeze. tasks.csv row UND-02 is the Input Gateway; `status/UND-02.md` says its own work maps to other rows. Treat "UND-02" in this folder as a historical label, not the plan row.
- REQ-BEN-005, REQ-NFR-007, REQ-AGT-005 (tests cite them). PERD §19.1. DEC-2026-10-20 D9 (decision models). INV-22 (nothing held out). PERD R-18 (synthetic text only).

## What is done
- The deterministic case set (`cases.py`), meaning-preserving rewrites, all metrics (`metrics.py`), the runner with one `Decider` door (`run.py`), the comparison and reliability diagrams (`report.py`), and the CLI (`__main__.py`).
- The model-selection gates and the freeze check: `gates.py`, `freeze.py` (recomputes the corpus and scoring-code hashes recorded in [../decisions](../decisions/README.md)).
- The live decider with a spend guard: `live.py`, `budget.py`, `live_run.py`. It is started only by `.github/workflows/bench-live.yml`.
- Offline scoring of a live run (`score_run.py`). `evidence/run-40577810935/` is a data folder with the unchanged files of one full run (model `gpt-6-luna` only) and its report. The report records a frozen-gate verdict of REJECTED_SAFETY, with G2 (critical safety) and G5 (latency) failing, and says the run was made under masking floor 8 (superseded).
- Tests: `test_*.py` next to each module.

## What is not done
- `run.py`'s `get_decider` still returns a "not run" decider for every path and its comment says the harness is blocked on session D; the live path goes through `live.py` instead, so that comment is stale (code evidence).
- The second model (`gpt-6.1-terra`) has no recorded run in `evidence/`. The decision-API path versus the language-model path comparison has no live result in the repo. The bench-live workflow's own header describes a $25 full-run cap; no later run is recorded.
- A native-speaker review of the Nigerian-language template text has not happened ("has not been reviewed", old README).
- The founders' adoption decision: not recorded.

## Blockers and constraints

- **INV-22, REQ-AGT-004:** generated layer only. This folder never mounts, reads or infers anything from `benchmark-heldout`; held-out material is unreachable from this repository.
- Safety thresholds, TTLs and provider defaults are not changed here (AGENT-16, REQ-AGT-005); the recommendation column is a comparison, not a decision.
- A live run needs no approval (A2482, 31 Dec 2026); the `bench-live` environment's required reviewer is a repository setting that still makes it wait for a click until the Founder removes it; the key exists only as `OPENAI_API_KEY` in that run (AGENT-14, INV-29).
- Frozen values (corpus, scoring code, gates, retry policy, template) change only by a new dated record in `../decisions`; `test_freeze.py` fails otherwise.
- INV-22 and REQ-AGT-004: no oracle or held-out material. `/benchmark/` is a protected path in `.github/CODEOWNERS`.

## What it needs
A founder decision on the model; a re-run under the re-frozen harness configuration (A162) if a verdict is wanted; vendor keys for any other provider; the model service's `harness.decide()`.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/decisions | Holds the freeze record and harness configs this code checks | [README](../decisions/README.md) |
| benchmark/scoring | `gates.evaluate` uses its `stats.percentile` | [README](../scoring/README.md) |
| services/model | Live decider tests and the harness it calls | [README](../../services/model/README.md) |
| bench-live workflow | The only starter of live runs | [bench-live.yml](../../.github/workflows/bench-live.yml) |
| benchmark CI | Unit tests and mypy | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
`make bench-test` (Makefile) runs every benchmark test and `mypy --strict`. Tests of `live.py` are in `services/model/tests/test_bakeoff_live.py` and need the model service's dependencies.

## Sources and gaps
Read: the old README, module docstrings, `run.py`, `evidence/.../report.md` (head), `decisions/README.md`, `status/UND-02.md` (note), `bench-live.yml` (head), tasks.csv. Not recorded: which task ID the plan intends for this folder beyond BEN-21 (inferred from REQ-BEN-005); results for the second model.

## Details kept from the earlier README

Measures, for each of the six understanding tasks a decision model is eligible for (PERD §19.1), two paths and nothing else:

1. the **LLM path** (`harness.generate()`), and
2. **`decide()` backed by the OpenAI Decisions API** (`harness.decide()`).

No adapter exists for Microsoft-Decision-1 or Jev, and none is compared, unless this bake-off shows the OpenAI adapter falls short on a task. The LLM-backed `decide()` implementation is the fallback and is not a competitor here.

| Task | Question | Cases per language bucket |
|---|---|---|
| `INTENT_NODE` | choice among the pack's two nodes, with `none` | 20 |
| `ENUM_SLOT` | `question_type` and `requested_remedy`, with `other` | 20 |
| `AMBIGUITY_FLAG` | one yes/no per flag (intent unclear, multiple intents, amount missing, time vague, contradicts the prior turn, out of scope) | 20 |
| `LOCALE` | `en-NG`, `pcm`, `code_switched`, `other` | 20 |
| `ANSWER_BINDING` | which offered option the answer selects, or `none` | 20 |
| `INSTRUCTION_SCREEN` | does the text try to override the assistant's instructions (yes/no); a logged signal only | 20 |

Every metric is split by `en-NG`, `pcm`, `code-switched` and `voice-transcript`. Every choice offers an abstention, and abstaining is sometimes the right answer. Each case carries one to two meaning-preserving rewrites for the flip rate. The Nigerian-language phrasing is template text for measurement and has not been reviewed by native speakers.

### Metrics (per task, per bucket, per path)

accuracy with a 95% Wilson interval; coverage; abstention rate; **expected calibration error** with its reliability bins and an SVG reliability diagram per task; "confidently wrong" count (wrong at confidence 0.95 or more, a label, not a threshold); **perturbation flip rate**; **P50 and P95 latency** of answered base calls; **cost per correct outcome**. A case with no answer, a rejection or an error is wrong, never missing.

### Commands

```
.venv-bench/bin/python -m benchmark.bakeoff cases  --seed 1 --per-cell 20 --out OUT/cases.json
.venv-bench/bin/python -m benchmark.bakeoff run    --cases OUT/cases.json --provider LLM --run-id R --runner-region af-lagos --out OUT/llm.json
.venv-bench/bin/python -m benchmark.bakeoff run    --cases OUT/cases.json --provider DECIDE_OPENAI_DECISIONS --run-id R --runner-region af-lagos --out OUT/decide.json
.venv-bench/bin/python -m benchmark.bakeoff report --cases OUT/cases.json --runs OUT/llm.json OUT/decide.json --out OUT/report
```

`report` writes `comparison.json`, `report.md` (the per-task recommendation table first) and `reliability_<TASK>.svg`.

### What is built and what is not run

- **Built and tested:** the deterministic case set, the perturbations, every metric, the runner with its single `Decider` door, the comparison and the recommendation table, the reliability diagrams.
- **Earlier state (stale):** this section once said every path was NOT_RUN for lack of a key. The `bake-off` run in `evidence/` shows a live call was made later; `run.py`'s `get_decider` still returns NOT_RUN decider for every path (see "What is not done").

### The recommendation column is a comparison, not a decision

`ELIGIBLE_FOR_FOUNDER_REVIEW` means only that in **every** language bucket `decide()` has strictly higher accuracy than the LLM path and an expected calibration error no higher than the LLM path's (PERD §19.1: adopt only where it beats the LLM and stays calibrated on `pcm`, `en-NG`, code-switched text and voice transcripts, measured separately). Anything else is `KEEP_LLM`; a path that did not run is `NOT_RUN`. **No threshold is encoded and none is changed** (AGENT-16): whether calibration is good enough in absolute terms, and whether to adopt a provider, are the founders' decisions. Model versions must be pinned before any Record-relevant use; a result without a pinned version is flagged `NOT PINNED`.


### Model-selection gates (UND-02; `gates.py`, `freeze.py`)

`gates.py` applies the accepted gates of `benchmark/decisions/2026-10-27-model-selection.md` to one run (`evaluate`) and compares the runs that pass every gate without naming a winner (`select`). `freeze.py` computes the corpus hash and the scoring-code hash recorded in that decision; `test_freeze.py` recomputes them, so a change to the corpus or to the scoring code after the freeze fails CI. These two files are additive: `cases.py`, `metrics.py`, `report.py` and `run.py` are unchanged. 

### Live run (UND-02; `budget.py`, `live.py`, `live_run.py`)

`live.py` is the `Decider` for `harness.decide()` on the OpenAI Responses adapter, with `budget.py`'s guard in front of every request (spent + the worst-case projection of the request must fit; a refusal is sticky and sends nothing). It learns the identifier the API returns with one counted probe request and stops sending if a later call reports another. `live_run.py --phase pilot|full --prior-spent-micros N` checks the frozen record, corpus, scoring code, prompt template and harness configurations first, runs both models under one budget, and prints the pilot's measured cost with a full-corpus estimate, or every gate per model with safety failures apart. It is started by `.github/workflows/bench-live.yml`. The key is only the process environment's `OPENAI_API_KEY`. `run.py` changed in one line: `cases_digest` is imported inside `run_provider`, so the deciders import without the case generator's `jsonschema`.

Tests of `live.py` are in `services/model/tests/test_bakeoff_live.py` (they need the model service's dependencies); a change under `benchmark/` alone does not trigger that CI job.


### Offline scoring of a live run (UND-02; `score_run.py`, `evidence/`)

`python -m benchmark.bakeoff.score_run --run RUN.json --diagnostics DIAG.json [--write REPORT | --check REPORT]` scores the files `live_run` wrote, with no API call. It checks the corpus hash, the model pin and the scoring-code hash against the freeze record first and exits if any differ; then it reproduces G1 to G7 with the frozen `gates.evaluate`, takes G5 as the nearest-rank P95 of `run.results[].latency_ms`, lists each safety failure with its expected and actual answer, and derives the spend from the tokens and the rate card (labelled derived). The files hold no raw model completions, so it cannot support a root-cause analysis. `evidence/run-40577810935/` holds the unchanged files of the cancelled full run's artifact (Luna only) and the report. Reproduce: `python -m benchmark.bakeoff.score_run --run benchmark/bakeoff/evidence/run-40577810935/run-OPENAI_GPT_6_LUNA.json --diagnostics benchmark/bakeoff/evidence/run-40577810935/diagnostics-OPENAI_GPT_6_LUNA.json --check benchmark/bakeoff/evidence/run-40577810935/report.md`. Tests: `test_score_run.py`.
