# benchmark/compile_acceptance

Date: 2026-12-06 · Status: built; recording, replay-reading and probe tooling, with live runs started only by a hand-dispatched workflow

## What this is for
This runs the Intent Compiler's five golden examples (G-A to G-E) once each through the model service's compile route with the real provider adapter, and records every provider call so a recorded-replay provider can serve them later without a network. It also records five inputs of the first-gate (G1) set, and runs a labelled probe of the `requested_remedy` gate. It is not the bake-off and not a G1 result. Synthetic inputs only. The model-service team and the benchmark owner rely on its recordings.

## Tasks and requirements
- UND-16 – The live compile acceptance run (A198) – In review, blocked = true per tasks.csv (REQ-INT-001, REQ-INT-002).
- UND-15 – Recorded-replay Understanding provider under `providers/` – Backlog, blocked = true per tasks.csv (the replay loader here is its input).
- UND-17 – The core writes `source.raw_ref` (A219) – Done per tasks.csv (status/UND-17-compile-evidence-log.md cites this folder).
- UND-05 – Intent Compiler on the fintech pack – In progress, blocked = true per tasks.csv (the workflow cites it).
- UND-18 (the requested-remedy gate): code and README cite it; no UND-18 row in tasks.csv; `status/UND-18-remedy-gate.md` exists.
- Rulings A198, A261, A320, A359, A361, A372, A439, A460, A604, A612, A649, A772; REQ-BEN-002; INV-22, INV-29, REQ-SEC-003.

## What is done
- `golden.py` (the five examples and their checks), `recording.py` (the recorder), `runner.py`, `build.py` (live and dry transports), `replay.py` (loader, labels, lookup), `fixtures.py` (reduction to committed fixtures), `record_only.py` (the five G1 inputs), `probe.py`, `probe_set.py` and `remedy_labelled.py` with `remedy_labelled.v1.json` (28 labelled phrasings), `synthetic_boundary.py` (boundary recordings), `evidence.py`, `leakscan.allow`, `__main__.py`, and tests for each.
- `boundary-a604/` (see its own README) holds scripted boundary recordings of the gate.
- Reduced recordings of one live run (workflow run 44521380842, 19 Nov 2026) are committed at `services/model/tests/fixtures/replay/compile-gh44521380842/` per the details below.

## What is not done
- The compile cannot be replayed end to end from the committed fixtures: no slot-mention call has an answer (details below). End-to-end replay fixtures were to come from the next passing run; a later passing run is not recorded here.
- `build.py` repeats two small pieces of the model service's compiler wiring until that wiring is importable (debt in `status/UND-16.md`).
- The labelled probe's pass condition ("false assertions ... 0 of 14") is a gate for a later run; a result is not recorded in this folder.

## Blockers and constraints
- Live runs are started only by `.github/workflows/bench-live-compile.yml` under the `bench-live` environment. A2482 (31 Dec 2026): no approval is needed and any agent may start a run at any time; the Environment's required reviewer is a repository setting, and while it is set a run waits for a click. A run costs real money; the hard stop of 1 to 5 whole dollars is a logged figure, not an approval gate (the check in the workflow is code).
- Only the model service's provider adapter reads `OPENAI_API_KEY` (INV-29); never a key, host or header in a recording.
- Reads no oracle and no held-out case (INV-22). Exit 3 is "not run", never a pass.
- `/benchmark/` is protected in `.github/CODEOWNERS`.

## What it needs
An agent or a founder to dispatch live runs (A2482); the model service on the Python path (`PYTHONPATH=services/model:.`); the G1 canonical-inputs fixture written by the core's Go test.

## Works with
| Folder or component | Relationship | Link |
|---|---|---|
| boundary-a604 | Scripted boundary recordings of the remedy gate | [README](boundary-a604/README.md) |
| services/model | The compile service and provider adapter it calls | [README](../../services/model/README.md) |
| benchmark/bakeoff | Budget guard and frozen rate card it reuses | [README](../bakeoff/README.md) |
| benchmark/replay | The five G1 inputs and canonical-inputs fixture | [README](../replay/README.md) |
| Live workflow | Starts live runs | [bench-live-compile.yml](../../.github/workflows/bench-live-compile.yml) |
| Reduce workflow | Reduces recordings | [reduce-compile-recordings.yml](../../.github/workflows/reduce-compile-recordings.yml) |
| CI | Unit tests | [benchmark.yml](../../.github/workflows/benchmark.yml) |

## How to run its tests
`python -m unittest discover -s benchmark -t . -p 'test_*.py'` (the benchmark job; also `make bench-test`) and `cd services/model && pytest tests/test_compile_acceptance_build.py tests/test_compile_acceptance_pool.py` (the model job), per the old README.

## Sources and gaps
Read: the old README (kept below), folder listing, tasks.csv, workflow header. Not recorded: whether the live run for the in-review UND-16 has passed; the status of UND-18 in the plan.

## Details kept from the earlier README

The compile acceptance run (UND-16; noema#546; ruling A198). It runs the five golden examples G-A to G-E of the Intent Compiler (PERD, golden examples) once each through the model service's compile service, with the real provider adapter, and records every provider call for the replay provider (UND-15, A261). Synthetic inputs only; not the bake-off; not a G1 result. It reads no oracle and no held-out case (INV-22).

**Implements:** REQ-INT-001, REQ-INT-002, REQ-BEN-002 (the recordings). **Never:** a key in a file, a log line or an argument (INV-29: only the model service's provider adapter reads `OPENAI_API_KEY`); a host or a header in a recording; a provider call that would pass the stop.

| File | What it holds |
|---|---|
| `golden.py` | the five examples as synthetic canonical inputs, and `check`: what each proposal must hold (the node, `question_type`, the amount in minor units, the counterparty, the time phrase, the prohibited remedy of G-E, and what must be absent). A problem names a slot, never a number or a piece of the utterance |
| `recording.py` | `Recorder`: one `recordings/rec-NNNN.json` per call (provider, model pin, run id, date, SHA-256 of the exact request bytes, both bodies parsed, cost) and `manifest.json` | Only a 2xx reply body is written: the body of any other response is not recorded (SR's condition on noema#654, A320); its status, its failure label, its failure class and three validated fields of its error object are (A359, below).
| `runner.py` | `run_cases`: each example once, in order; the stop stays; `RunResult.exit_code`; `run.json` |
| `build.py` | the live side: `RecordingTransport` (the budget guard decides before a request is sent), `DryTransport` (prices the first request of each example, sends nothing), `build_backend` (the real harness for one frozen harness configuration, the real pack, lexicon and masking limits, a synthetic candidate source) |
| `replay.py` | UND-15, the loader, the labels and the lookup of the recordings (below); no provider class |
| `fixtures.py` | UND-15, the reduction of a run's recordings to committed fixtures and the strict reader of them (below) |
| `__main__.py` | the command, below |
| `remedy_labelled.v1.json`, `remedy_labelled.py` | A604: an offline set of 28 synthetic phrasings (en-NG and Pidgin), labelled by whether the customer explicitly asks for something to be done, for measuring the `requested_remedy` decision before any live run. Not the goldens, not the held-out set (INV-22). The strict reader is `load(path)` |
| `leakscan.allow` | the two line patterns of a real output the leak scan would otherwise take for a number (epoch times and cost counts) |

## Diagnostics of a failed call (A359)

For a reply that is not 2xx the recording also holds `error`: `{"type", "code", "param"}` read from the provider's error object `{"error": {...}}`, each only when it is a short plain identifier, else `null`. A bad `response_format` shows in `param` (for example `text.format.schema`). The `message`, any other member and the body are never read or written. A reply with no usable error object gives three `null`s; a call with no status, or a 2xx, has `error: null`. A value is kept only if it matches `[A-Za-z][A-Za-z0-9_.\[\]]{0,63}` (no space, quote, newline, hyphen or slash), holds at most four digits (the leak rule, REQ-SEC-003), has no run of letters and digits longer than 32 and has no key prefix (`sk_`, `AKIA`, `ghp_`, `xox`, `eyJ` and the like). The body is read only up to 1 MiB.

`failure_class` is written for every call, in the recording and in the manifest row (the manifest also counts them in `failure_classes`). It is one of: `OK` (2xx, a JSON object), `MALFORMED` (2xx that is not a JSON object, or the transport said so), `REJECTED` (any non-2xx below 500 other than 408 and 429, as `failure_for_status`), `RATE_LIMITED` (429), `TIMEOUT` (408, or the transport said so), `UNAVAILABLE` (5xx, or the transport said so: no status), `NO_STATUS` (no status and no failure label the transport named), `POOL_REFUSED` (A372: the model service's own worker pool was full and refused the call, so nothing was sent; the label is `failure` as well as `failure_class`, and it is told apart from `UNAVAILABLE`, a provider outage). The label the transport names (the model service's `ProviderFailure`) wins; otherwise the status decides. The status stays in `status`.

## Run

```
python -m benchmark.compile_acceptance [--dry-run] --pack-ref fin@1.0.0 --provider openai --hard-stop-usd N --prior-spent-micros M --out DIR --run-id ID
```

It is started only by `.github/workflows/bench-live-compile.yml` (noema#569), with `PYTHONPATH=services/model:.`. `--dry-run` needs no key and calls nothing: it prints the worst-case cost of the first request of each example and the ceiling. A run needs `OPENAI_API_KEY` in the environment.

| Exit | Meaning |
|---|---|
| 0 | every example met its check |
| 1 | a miss, an error (no usable reply, or the schema gate refused it) or the stop |
| 2 | a bad input, or something that names the held-out set |
| 3 | NOT RUN: no key, or no provider call was made. Never a pass. `--dry-run` calls no provider, so it always exits 3 (A285) |

The cost counted for a call is what the reply's own `usage` gives at the frozen rate card, or the worst-case projection when a reply reports none (`benchmark/bakeoff/budget.py`; a failed call is settled at its projection). The hard stop is whole dollars (1 to 5) counted with `--prior-spent-micros`.

## The record-only pass (A361, A372, A439, A460)

After the five goldens the run takes the five G1 inputs of `benchmark/replay/g1_inputs.json` (BO: BEN-CLEAN-0001, -0014, -0027 and BEN-TMO-0001, -0018) through the same compile service and records every call with the same recorder, each under its own case id (`recordings/manifest.json` keeps its shape; the pass is told apart by `case_id`). **Nothing is compared with an expectation and none is invented** (INV-22): the verdict and the exit code depend on the goldens only, and a failure of a record-only case is recorded as `ERROR` in `run.json` (`record_only`, `record_only_count`) and in the summary, never hidden. The cost guard applies to every call; a stop stays and the rest are `NOT_RUN`. The dry run prices their first requests too.

**What a request is made of (A439, A460).** The canonical input is **the core's**: the Go test in `services/core/orchestrator/portadapters/interpreter` builds the five with the real Interpreter port (a synthetic verified session, a fixed clock at the goldens' instant, an Interpreter that only keeps the request) and writes `benchmark/replay/g1_canonical_inputs.json`, pinned to BO's `inputs_sha256`. This pass loads that fixture and proves the pin; it builds no canonical input of its own (the Python rebuild was rejected). The port sends no locale hint, so **none is sent**: the locale of all five cases is en-NG (what the UI sends; `canonical_locale` in BO's file), `locale_mix` stays a tag. **The candidates are part of the request**: each case's world rows (the principal's beneficiaries and transactions, an allowlist of fields, no label of the target) become the rows of `candidates-response.v1`'s Candidate, newest first: the rule is ONE pure function, `candidate_rows(world)` in `record_only.py`: `candidate_id` is `cand_` and the id part of the transaction's reference (`fin.transaction:TX7992` gives `cand_TX7992`; an id part that is not 2 to 32 letters or digits, or holds a run of five digits, is refused); `occurred_at` is the goldens' fixed instant minus `age_minutes`; `counterparty_display` is the beneficiary's name as the file gives it (the goldens' convention: a synthetic full name; the contract's mask is about digits, so a run of five digits is refused); `account_last4` is the beneficiary's; `beneficiary_alias_match` is true iff the beneficiary has at least one saved alias; newest first, ties by candidate id ascending, at most 20.

`record_only.py` reads the two files (`--record-only-inputs`, default the path above; the fixture sits beside it as `g1_canonical_inputs.json`) and **refuses to start (exit 2, nothing built or written)** unless each is a regular file of at most 1 MiB, strict JSON, of exactly the closed shape of its writer (a key beyond it, an expectation or a grader reference included, is a refusal even with a matching digest), the inputs file's own `inputs_sha256` equals the digest recomputed by the exporter's rule, every `canonical_locale` is en-NG, and the fixture's pin equals that digest (code `PIN`), its cases are the file's cases in order, and each canonical input has exactly the ten members of canonical-input.v2 (no hint) and the case's text and principal (code `FIXTURE`). The refusal carries one fixed code and never a piece of a file. `--skip-record-only` runs the goldens only (tests; the workflow does not pass it). **Until BO's world rows are on `main` and the fixture is committed, the default run refuses**; a test of the benchmark job loads the real pair the day both exist.

**Regenerating the fixture:** `cd services/core && go test ./orchestrator/portadapters/interpreter/ -run TestWriteG1Fixture -args -g1-inputs ../../benchmark/replay/g1_inputs.json -g1-fixture ../../benchmark/replay/g1_canonical_inputs.json` (the paths are given on the command line: the core holds no benchmark-aware string, REQ-TST-006).

## The labelled probe (A772, interim; amends A605)

`--probe` (the workflow's `suite: probe`) runs BO's 28 labelled phrasings (`remedy_labelled.v1.json`: SYNTHETIC, a development set, neither the goldens nor the held-out set) once each, in place of the goldens, through the same compile service, recorder and budget guard, and scores the gate's decision for each from the compiler's own A602 line (`slot=requested_remedy_gate`: the answer the model selected, the probability of yes, the pack's threshold). The gate asserted a phrasing when the model answered yes and the probability of yes is at least the threshold. The report (`probe.json`, `probe.md`, the console) names **false assertions** (a phrasing that is not an explicit ask, asserted), **false negatives** (an explicit ask not asserted) and the same two for the **borderline** items, **apart**, as ids and counts: never a phrasing. Run 9 is allowed only if the first line reads `false assertions on the non-explicit phrasings: 0 of 14`, borderline ones counted. Exit 0 only for a clean probe, 1 for a false assertion, an error or the stop, 3 for no provider call. The proposal is not looked at, and the probe decides nothing and sets no threshold.

## Replay: the loader, the labels, the lookup (UND-15; A261)

`load_recordings(dir)` reads one `recordings/` directory and refuses it unless it is exactly what the recorder wrote: the manifest and the files in a closed shape, `calls` equal to the rows and the files, no missing, extra, duplicated or reordered recording, every shared field of a file equal to its manifest row, no link, no `..`, no file over 1 MiB, strict JSON. `file_sha256=` pins the exact bytes of each file when the fixtures are committed. `label_recording` gives each recording `usable_as_fixture` (HTTP 200, no failure label, a completed reply holding one JSON message that meets the request's own schema and answers exactly the questions asked) or `evidence_only`, with a closed reason, the step (`harness_decide`, `pipeline_slot_mentions`), the question ids and the case id; it reads fields, never the meaning of a reply or an utterance. `ReplayStore.lookup(request_sha256)` returns a copy of the recorded reply of a fixture and raises `ReplayRefused` (`UNKNOWN_REQUEST`, `EVIDENCE_ONLY`, `BAD_KEY`) for anything else: it never guesses and sends nothing. Evidence of a run on these recordings carries the label "Understanding: recorded replay of live output" (`REPLAY_LABEL`). The loader also keeps the recorder's `failure_class` and `error` (type, code, param; never a message) of each recording and the manifest's `failure_classes` (A359, noema#779): all or none, a class is a name (`[A-Z][A-Z_]{1,39}`) so a new class such as POOL_REFUSED loads, the counts must equal the rows', and an error belongs only to a call that was not 2xx.

### Committed fixtures (SR's conditions on noema#778, relayed)
The recordings of the live compile run of 19 Nov 2026 (workflow run 44521380842, dispatched on head `ee9156936ca1561d67040cd1764c9865471da014`) are committed, reduced, at `services/model/tests/fixtures/replay/compile-gh44521380842/` (a manifest and `rec-0001.json` to `rec-0025.json`; the loader refuses any other entry, so this text lives here, not there). Made by `python -m benchmark.compile_acceptance.fixtures reduce <recordings/> <dir> --head-sha <sha>`; `... fixtures check <dir>` reads a directory back. Reduced means: a **request** is kept exactly as recorded and stays keyed by `request_sha256`; a **reply** keeps the one message, the status, the model and the three token counts, and loses the provider's echo of the request, its tools and its opaque reasoning (`encrypted_content`), so the reduced reply parses to the same object (the message text is the same bytes; `fixture.reply_message_sha256` is its hash, and `fixture.labels` the labels computed on the original); a **failed call** has no reply and stays as it was, with its `fixture` member: a negative fixture, evidence and never served (A320). Each file carries `fixture`: the A261 label, `synthetic: true`, the run id, the head SHA, the SHA-256 of the original file and of the canonical request. `load_fixtures(dir)` refuses a directory whose request, message, labels or provenance is not what the reduction wrote. The tests read only these committed files (no environment variable, no download) and run the leak scan on them with `leakscan.allow` (its lines name the epoch timestamps and the token and cost counts; an account number planted in a copy is still found).
What the 25 hold: 17 answers, all of the decide step; 8 negative fixtures (4 `pipeline_slot_mentions` calls refused with HTTP 400, 4 injection-screen calls refused locally with no status). No slot-mention call has an answer, so **the compile cannot be replayed end to end from these**; the G1 replay fixtures come from the next passing run, reduced the same way. The request bytes the harness sent are not in a recording (it holds the parsed request, keys sorted): a replay answers a request only when the replaying harness produces the same bytes, which fails closed if it does not.

## What it does not show

A live reply has not been parsed by this code: the first live run is that evidence, and it was the Founder's to dispatch (noema#338, A198); under A2482 any agent may dispatch it. The candidate source is synthetic and in memory (the core is not involved). `build.py` repeats two small pieces of `noema_model.understanding.compiler.wiring` (the pack view and the minter), which is noema#635 and not on `main`; they become an import when it is (debt in `status/UND-16.md`).

## Tests

`python -m unittest discover -s benchmark -t . -p 'test_*.py'` (the benchmark job) and `cd services/model && pytest tests/test_compile_acceptance_build.py tests/test_compile_acceptance_pool.py` (the model job). `test_pool.py` holds the pool to the pipeline's six concurrent calls (five, and the slot gate of UND-18) plus one spare (`POOL_SIZE` in `build.py`; UND-16).


## `summary.md` (UND-16, run #6)

The runner writes `out/compile-acceptance/summary.md` beside `run.json`. Line one is `FAILING: <ids>` (every golden that was not MET; `FAILING: none` when all were), then a table of each golden and each record-only input with its status and the fixed text of its problem. It holds no utterance, proposal or number of five digits or more. The workflow's Summary step shows it in the job summary and its Result step quotes the `FAILING:` line in its error, only after a clean leak scan. A compile refused as invalid input names its closed class in the text, for example `InputInvalid:NO_TIME_WINDOW`.
