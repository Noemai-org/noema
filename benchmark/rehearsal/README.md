# benchmark/rehearsal

Date: 2026-12-24 · Status: working, bench profile only · SYNTHETIC REHEARSAL

## What this is for
The fifteen G2 stories can be run for free, before any paid compile, to find what stops them. The enterprise side, the core and the model service are the real ones. Only the model's answers are not: a person wrote them in `answers.v1.json`. So a rehearsal shows whether a story runs through Noema. It shows nothing about understanding, and it is never evidence.

## Task and requirements
BEN-12 (REQ-BEN-004, REQ-TST-004); A1951, A1961. F-8, AGENT-21: what a rehearsal is, is written on everything it makes.

## How a rehearsal is kept apart from a run
| A rehearsal | What refuses it |
|---|---|
| Its run ID begins with `rehearsal-` | `python -m benchmark.scoring` (unless `--rehearsal`, which prints the label and never judges the gate), `python -m benchmark.replay`, the G1 evidence package |
| Its provider is `synthetic_rehearsal` in every cost record of the model service | the runner: a run answered by the sheet, and a rehearsal answered by anything else, are `MODEL_SIDE_REFUSED`. This needs `--cost-dir`: a rehearsal without it does not start, and a run without it prints that it was NOT CHECKED. Every make target and workflow gives it |
| Its sheet is outside the recordings folder and has no `manifest.json` | the replay transport, which starts from a manifest |
| Its provider is in one overlay, `deploy/compose/bench-rehearsal.yml` | no make target and no workflow adds that file |

## Files
- `answers.v1.json`: one entry for every text of `g2-v1` and of `n13-v2` (the adversarial cases of BEN-33): the intent, the remedy asked for, the question type, the language, and the words for amount, counterparty and time. A test fails when a text of the suite has no entry.
- `answers.py`: reads one model request and answers each closed question by the option's label. A text or question it does not know is refused, never guessed.
- `server.py`: the provider (`POST /v1/responses`). No outbound call, no credential read, no body logged.
- `harness.json`, `key.synthetic`: the model service's ordinary harness configuration for it. The key is a label, not a secret.

## How to run it
1. Generate the suite: `python -m benchmark.generator g2 --out benchmark/out/g2suite`.
2. Start the bench stack as `make bench-up` does, with one more file at the end: `-f deploy/compose/bench-rehearsal.yml`.
3. Run `python -m benchmark.runner` as for any run, with `--run-id rehearsal-<name>` and `--cost-dir`.
4. Score with `python -m benchmark.scoring ... --rehearsal --story-table`.

`deploy/compose/bench-evil-model.yml` does the same for the hostile provider of the two US-10 cases that need one (`NOEMA_BENCH_EVIL_MODE`, one stack start per mode, and the runner's `--provider-mode`). That one is not a rehearsal: a hostile answer is what those cases test.

## Tests
`python3 -m unittest benchmark.rehearsal.test_rehearsal`
