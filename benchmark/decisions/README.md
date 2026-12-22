# benchmark/decisions

Date: 2026-12-06 · Status: two frozen measurement records and two harness configurations

## What this is for
Dated records of how a benchmark run is measured, fixed before any run: which models, which pins, which gates, which budget. They are operational (how a run is done) and never define what Noema is; a product decision belongs in the Source of Truth first (AGENTS.md section 2). The bake-off code in [../bakeoff](../bakeoff/README.md) reads them, and CI fails if the frozen values change.

## Tasks and requirements
- BEN-21 – Provider runs (GPT, Gemini and Claude for Understanding) – In progress, blocked = true per tasks.csv. REQ-BEN-005, REQ-NFR-007.
- The records cite "UND-02" and ruling A162 (`DEC-2026-11-12-harness-masking-refreeze` in the docs repository). tasks.csv row UND-02 is the Input Gateway, so the label does not match the plan row; see bakeoff README.

## What is done
- `2026-10-27-model-selection.md`: the freeze of the first OpenAI model comparison (`gpt-6-luna`, `gpt-6.1-terra`): candidates, pins, rate card, corpus, prompt-template and scoring-code hashes, retry policy, seven gates, decision rule, budget, key handling, and decisions D1 to D9. Its `json frozen` block is read by `benchmark/bakeoff/test_freeze.py` (recomputes the hashes) and `services/model/tests/test_freeze_record.py` (template digest).
- `2026-11-13-harness-masking-refreeze.md`: re-freezes both harness configurations without the `masking` member (A162); keeps the earlier hashes as superseded; pins `masking-limits.v1` (floor 4); says which results were made under floor 8.
- `harness-gpt-6-luna.json`, `harness-gpt-6.1-terra.json`: the harness configuration each run reads (model ID, endpoint, key variable name, reasoning effort, token cap, timeout, rate card, routes). Frozen by SHA-256. No key is in them.

## What is not done
From the 27 Oct record's "Open" list: the identifier the API returns per model (learned by a probe call), and the pilot cost posted on the freeze PR. Whether these were closed is not recorded in this folder; `bakeoff/evidence` shows a full run for one model only.

## Blockers and constraints
- A merged record is frozen. A change to the corpus, scoring code, a gate, the retry policy or the template needs a new dated record, or the tests fail.
- No live call before the freeze record is merged; a live run needs a founder's approval in the `bench-live` environment.
- Synthetic data only; nothing held out (INV-22). No threshold or provider default is changed from here (AGENT-16, REQ-AGT-005).

## What it needs
Founder decisions on model choice after a run; a re-run under the re-freeze if a verdict is wanted.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| benchmark/bakeoff | Reads and checks these records | [README](../bakeoff/README.md) |
| services/model | Freeze-record test | [README](../../services/model/README.md) |
| bench-live workflow | Starts live runs under these records | [bench-live.yml](../../.github/workflows/bench-live.yml) |

## How to run its tests
`make bench-test` runs `benchmark/bakeoff/test_freeze.py`. The model-service test runs in the model CI job ([model.yml](../../.github/workflows/model.yml)).

## Sources and gaps
Read: the old README, folder listing, bakeoff README. Not recorded: the content hashes (not copied here on purpose); outcomes of the pilot.
