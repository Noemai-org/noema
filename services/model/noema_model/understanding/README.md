# services/model/noema_model/understanding

Date: 2026-12-06 · Status: container; gateway, gate, pipeline, resolution and compiler built

## What this is for

Understanding turns a customer's words into a proposal the core can check: an Intent Object (what the customer wants, in the pack's terms). It never decides, signs or acts. The five sub-packages are the steps in order: the input gateway cleans the request, the pipeline asks models closed questions, resolution ranks the customer's own candidate records by plain code, the schema gate checks the assembled proposal, and the compiler packages the whole thing behind one HTTP route. See the [SoT glossary](https://github.com/Noemai-org/docs/blob/main/docs/NOEMA_SOURCE_OF_TRUTH.md).

## Tasks and requirements

Task rows are from `docs/poc/execution/tasks.csv` in the `docs` repository; `current_status` can lag the code.

- UND-02 – Input Gateway – tasks.csv says Done, blocked: false
- UND-04 – Schema gate in the model service and again in core – tasks.csv says Done, blocked: false
- UND-05 – Intent Compiler on the pack – tasks.csv says In progress, blocked: true
- UND-06 – Lexicon v0 for amounts and times in en-NG and pcm, numeral tables for yo, ha and ig... – tasks.csv says Backlog, blocked: true
- UND-14 – The compile route (the intent route of noema#484) – tasks.csv says In progress, blocked: false
- UND-16 – The live compile acceptance run (A198) – tasks.csv says In review, blocked: true
- UND-17 – The core writes source.raw_ref from the INPUT_RECEIVED event (A219 – tasks.csv says Done, blocked: false
- UND-08 – Provider outage path (PUS-04) – tasks.csv says Backlog, blocked: true
- DATA-02 – Money and time representation tests – tasks.csv says Backlog, blocked: false

- PERD REQs: REQ-INT-001, REQ-INT-002, REQ-INT-003, REQ-INT-005, REQ-AMB-001 to REQ-AMB-003.
- SoT IDs cited by the code: INV-01, INV-02, INV-06, INV-12, INV-21, INV-29; SoT §13, §14; PERD §19 to §22.

## What is done

- [gateway](gateway/README.md) – canonical input (UND-02).
- [gate](gate/README.md) – the model service's schema gate (UND-04).
- [pipeline](pipeline/README.md) – the fixed set of model steps (UND-05).
- [resolution](resolution/README.md) – ranking and recipient matcher.
- [compiler](compiler/README.md) – route, assembler, lexicon, pack loader, wiring (UND-05, UND-14, UND-06).
- Tests: see each child.

## What is not done

The compiler is not served by a default deployment: the route answers 503 until `NOEMA_MODEL_COMPILE_CONFIG` names a configuration. The lexicons for `yo`, `ha` and `ig` have no file yet (tasks.csv UND-06: Backlog, blocked). `packs/fintech/intents/` is empty. See the children for more.

## Blockers and constraints

No model decides here; models propose and cross only the schema gate (INV-01, INV-02). Identity comes from the session, never the model (INV-12). May import only `platform` and `providers` (through the harness). No industry or country terms (INV-14).

## What it needs

Pack data (`packs/`), the harness configuration, the core's second gate and its candidate-read route.

## Works with

| Folder or component | Relationship | Link |
|---|---|---|
| gateway | step 1 | [services/model/noema_model/understanding/gateway/README.md](gateway/README.md) |
| gate | step 4 | [services/model/noema_model/understanding/gate/README.md](gate/README.md) |
| pipeline | step 2 | [services/model/noema_model/understanding/pipeline/README.md](pipeline/README.md) |
| resolution | step 3 | [services/model/noema_model/understanding/resolution/README.md](resolution/README.md) |
| compiler | the route | [services/model/noema_model/understanding/compiler/README.md](compiler/README.md) |
| Harness | the only road to a model | [services/model/noema_model/harness/README.md](../harness/README.md) |
| Packs | data the service reads (never imports as code) | [packs/README.md](../../../../packs/README.md) |
| Core service | the other deployable; it calls this service over mutual TLS | [services/core](../../../core) |
| CI `model` | runs pytest, mypy and the image build for this folder | [.github/workflows/model.yml](../../../../.github/workflows/model.yml) |

## How to run its tests

From `services/model/`: `python -m pytest tests/test_input_gateway.py tests/test_intent_gate.py tests/test_pipeline.py tests/test_ranking.py tests/test_matcher.py tests/test_compile_route.py`. The full suite is `python -m pytest`; CI runs it in `.github/workflows/model.yml`.

## Sources and gaps

Read: the old README, child READMEs, tasks.csv. The old README said the compiler was not built; it has a route, service, assembler, lexicon, pack loader and wiring.
