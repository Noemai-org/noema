# Status · UND-15 · the recorded-replay Understanding provider

Owner: C2 · Task: UND-15 (REQ-INT-002; Needs UND-14, UND-16; rulings A188, A198, A261).

State (2026-11-19): the loader, the labels and the lookup of the recordings are built (`benchmark/compile_acceptance/replay.py`). The provider class under `providers/`, its profile switch and the demo-profile refusal are not built (see Open).

# Session 2026-11-19 · UND-15 · loader, manifest and labels, on the 25 recordings of the first live compile run (A361)

## Session summary
- What changed (PR: not yet opened): `benchmark/compile_acceptance/replay.py` (`load_recordings`, `label_recording`, `ReplayStore`), `benchmark/compile_acceptance/test_replay.py`, one README section. No recording and no manifest of the real run is committed.
- Why: A188 (G1's Understanding is a recorded-replay provider on recordings of a real live compile run), A261 (recordings with a manifest and the label "Understanding: recorded replay of live output"), A320 (a failed call is evidence, not a fixture), and A361 as quoted by the Founder's session (start the loader, manifest and labels now on the 25 recordings so infrastructure work is not blocked). A361 is not in `docs` on `main` or on the `OPS-09-rulings-a341-a357` branch: it is cited from the instruction, not read.
- What it does: the loader refuses a directory that is not exactly the recorder's output (closed manifest, rows, pin and recording shapes; `calls` equal to rows and files; a missing, extra, duplicated or reordered recording; any field of a file that disagrees with its manifest row; a body on a non-2xx call; a link; `..`; over 1 MiB; non-strict JSON). The labels are `usable_as_fixture` (HTTP 200, no failure label, `completed`, one JSON message that meets the request's own schema and answers exactly the questions asked) or `evidence_only`, each with a closed reason, the step, the question ids and the case id, from the recording's fields only. The lookup keys on the request SHA-256 and returns a copy of the reply of a fixture or raises a typed `ReplayRefused`.
- On the 25 real recordings (`NOEMA_UND15_RECORDINGS`): 17 fixtures (all `harness_decide`, HTTP 200), 8 evidence only (4 `HTTP_4XX`, all `pipeline_slot_mentions`; 4 `NO_STATUS`, all `harness_decide`).
- Risks, and how they are contained: it only reads and serves; it imports no network or process module (a test reads the imports), and a lookup under a socket guard opens nothing. Labels never read reply or utterance meaning (a test puts "not usable" in an utterance and "fixture" in a refused one).
- Tests added (REQ-INT-002, REQ-TST-004, AGENT-12, AGENT-13, A261, A320): 60 in `test_replay.py` (5 on the real recordings, skipped with a message when the path is absent). Red first: against a stub whose functions raise `NotImplementedError`, 55 ran and 123 errors (subtests) were seen. Green: 60 pass with the real path; 55 pass and 5 skip without.
- Regression cases added: those tests.
- Mutants (51 hand mutants of `replay.py`, each run against the benchmark test module, each restored): 50 killed. M01 a missing status passes; M02 a non-200 passes; M03 and M04 the 4xx and 5xx ranges; M05 a failure label on a 200 ignored; M06 a not-completed reply passes; M07 and M08 and M09 the one-message rule (none, two content parts, a non-`output_text` part); M10 NaN accepted in a reply; M11 duplicate keys accepted; M12 and M13 a schema `$id` and a non-local `$ref` followed; M14 the reply not validated against the schema; M15 and M16 an answer to a question not asked, an answer given twice; M17 an unknown step is a fixture; M18 `..` allowed; M19 and M20 a symlinked directory, a symlinked entry; M21b a directory in the place of a recording; M22 an extra file; M23 a missing file; M24 the size cap; M25 `calls` not equal to rows; M26 and M27 a duplicated request, a duplicated id; M28 the numbering out of order; M29 an empty run loads; M30 a body on a non-2xx call; M31 `reported_model_id` not the reply's; M32 another run; M33 cost not compared; M34 the manifest's reported model ids; M35 and M36 the pinned file hashes (coverage, equality); M37 evidence served; M38 the reply shared, not copied; M39 a key with a trailing newline; M40 the key not the SHA-256 of the bytes; M41 `evidence_only` inverted; M42 the pin's model; M43 the manifest label; M44, M45, M47 and M50 unknown members allowed (manifest, recording, pin, row); M46 a bool as a count; M48 a store from a non-set; M49 `usable()` inverted. M10, M08 and M21b survived the first tests and each got a case. One mutant survives and is equivalent: M21, the entry scan not refusing a directory, because the read refuses a non-regular file too; M21b removes both and is killed.
- Debt entries: none filed (the silences below are the Architect's to rule on). Conflicts raised: none.

## Silences (A332)
1. What a committed fixture may hold. A261 says the recordings go in `services/model/tests/fixtures/replay/` with a manifest; that path is outside this PR's allowlist, so nothing is committed there. Safest reading, applied here: this PR commits no recording of the real run and no manifest of it (98 KB; each 200 carries the model's full reply, with the opaque reasoning block `encrypted_content`). The always-run tests use synthetic copies made by the recorder itself; the real recordings are read from a path at run time. The decision for the Architect: commit the 17 fixtures whole, or reduced to the request and the single message text (the reasoning block dropped); a reduced file is no longer the recorder's output and needs its own manifest shape.
2. The request hash cannot be recomputed. `request_sha256` is the hash of the bytes the transport sent; a recording holds the parsed request, with sorted keys, and none of six serialisations reproduces the hash. The loader checks the file against its manifest row and the hash's form, and serves by the recorded hash. A replay provider must hash exactly the bytes its adapter will send, and any byte that differs fails closed.
3. No file hash in the manifest. An altered reply that keeps every shared field is not detected without `file_sha256=` pins; the pins are the way to guard committed fixtures, and where they live is undecided.
4. Compile replay is not end to end. All four calls of the extraction step (`pipeline_slot_mentions`) were HTTP 400 in the run (one for each example G-A to G-D), so no recording answers that step; only `harness_decide` calls can be replayed. Whether the first compile step of UND-14 can be replayed at all is for the Architect.
5. The pin and the manifest are closed to the recorder as of noema#654 and noema#720; a recorder change that adds a member makes the loader refuse until it is updated with it.
6. A 2xx that is not 200 is `HTTP_OTHER`, never a fixture; the harness's choice of `selected` and the probabilities are not judged (the schema gate and the harness do that; INV-02).
7. Size: `replay.py` is 388 lines and `test_replay.py` 676; the review trigger of AGENTS section 7 applies.

## Pre-work for the next agent
- Exact next step: the provider class under `services/model/noema_model/providers/` that selects `ReplayStore` by configuration in bench and test profiles, refuses to start in the demo profile and fails closed for a request with no recording, with its tests (the row's "Done when"); it needs the Architect's answer on silences 1 and 4 and the allowlist for `services/`.
- Open questions (Architect): silence 1 (the committed fixture), silence 4 (no recording of the extraction step), and the text of A361.
- Files to read first: `benchmark/compile_acceptance/replay.py`, `recording.py`, `status/UND-16.md`.
- Do not touch: `benchmark/decisions/harness-*.json` (frozen); the recorder's output shape without updating `replay.py` with it.
- Also open: `status/README.md` lists the files of the folder; its index line for `UND-15.md` is outside this task's allowlist.

# Session 2026-11-19 17:30 UTC · UND-15 · the conversion to committed, reduced fixtures (SR's four conditions, relayed)

## Session summary
- What changed (PR: noema#778): `replay.py` takes #779's recorder shape (`failure_class`, `error`, `failure_classes`; a new class name such as POOL_REFUSED loads; an error holds exactly type, code and param and only on a non-2xx call; the older shape still loads); new `fixtures.py` (`reduce_reply`, `reduce_run`, `load_fixtures`, a small CLI); `test_replay.py` reads the committed fixtures and no environment variable; new `test_fixtures.py`; the 25 reduced fixtures of run 44521380842 under `services/model/tests/fixtures/replay/compile-gh44521380842/` (149 KB); README.
- Why: the Founder's order of 19 Nov (SR's conditions: reduce replies with a parse-equivalence test, keep requests as recorded and keyed by `request_sha256`, label SYNTHETIC with run id, head SHA and the A261 label, tests read only committed files, leak scan with allow lines, failed calls negative only). The conditions are relayed, not yet committed (docs#211 is open).
- Head SHA: the workflow run's own `head_sha`, `ee9156936ca1561d67040cd1764c9865471da014` (read from the run, not from the recordings, which do not hold it).
- Evidence: all 17 reduced replies equal the original's message text byte for byte and parse to the same object (checked on the originals at conversion); every request and `request_sha256` equal the original's; no `encrypted_content` or reasoning item in any committed file; the leak scan is clean with `leakscan.allow` and fails without it (the allow lines are needed) and finds an account number planted in a copy.
- Risks, and how they are contained: a reduced file is no longer the recorder's output; `load_fixtures` refuses a directory that is not exactly what `reduce_run` wrote (request, message hash, labels, provenance). The original files are not committed, so the parse-equivalence on the real data rests on the hashes `reduce_run` recorded (`original_file_sha256`, `reply_message_sha256`) and on the conversion check above.
- Tests added (REQ-INT-002, REQ-TST-004, AGENT-12, AGENT-13, A261, A320, A359): 9 in `test_replay.py` (`RecorderShape`) and 27 in `test_fixtures.py`; the 5 tests that were skipped in CI now run on the committed files.
- Regression cases added: those tests. Debt entries: none. Conflicts raised: none.

## Silences (A332)
1. The loader's strictness: a member the recorder adds later makes it refuse until it is updated (as for #779); `fixture` is the only optional member added for the committed form.
2. The request bytes are not recoverable from the recording (unchanged from the first session): the canonical hash of the parsed request guards the file; the key a replay uses is the recorded `request_sha256`.
3. The path `services/model/tests/fixtures/replay/` is outside the task's allowlist: stated exception, by the Founder's order and SR's condition (relayed).
4. Size: `replay.py` is over 400 lines and `test_replay.py` over 700 (review trigger of AGENTS section 7); `fixtures.py` 150.

## Pre-work for the next agent
- Exact next step: the provider class under `providers/` that serves `ReplayStore` (the row's "Done when"); the POOL_REFUSED class in the recorder (its own PR; the loader already takes it); reduce the next passing run with `fixtures reduce` for the G1 fixtures.
- Open questions (Architect): the text of SR's conditions to be committed (docs#211); whether `fixture.labels` should also pin the question ids.
- Files to read first: `benchmark/compile_acceptance/fixtures.py`, `replay.py`, the README section "Committed fixtures".
- Do not touch: the committed fixture files (regenerate from a run, never edit by hand).

# Session 2026-11-24 · UND-15 · the replay transport under providers/ (A619)

## Session summary
- What changed (PR: noema#938): `services/model/noema_model/providers/llm/replay.py` (`ReplayTransport`, `ReplayMiss`, `ReplayFixturesRefused`), `services/model/tests/test_replay_transport.py`, a README section. No new dependency, no change to the benchmark package, the live runner, a golden, an input, a threshold or a prompt.
- Why: A619 (interim, relayed): wait for a passing run, no hand-over of run 7, build the provider class under `providers/` only. The class is the replay provider that A604 needs to fix the A603 gate offline.
- Design: a Transport, not an adapter, so the real adapters and the harness are unchanged above it. The key is the SHA-256 of the request bytes (the recorded `request_sha256`; the parsed request cannot be turned back into those bytes, A261 silence 2). It does not import `benchmark/` (the model service never does): it carries its own small strict reader, and the strict loader of the benchmark package stays the validator of the committed set.
- Tests added (REQ-INT-002, REQ-TST-004, AGENT-12, AGENT-14, AGENT-25, INV-29): 28, including the real `OpenAIDecisions` adapter getting a choice answer (with its probabilities, abstain included) and a yes/no gate answer from a recording, a miss on a changed request, a socket guard, link/size/strict-JSON/duplicate/extra-entry refusals, and an import-boundary test. 13 hand mutants, 11 killed at first; two (NaN and a duplicate key inside a recording) were pinned by a test added before the green; one (the lstat size check) is equivalent to the bounded read.
- Debt entries: none. Conflicts raised: none.

## Silences
1. The gate has no recording yet. The committed run (44521380842) predates the A603 gate; no recording holds a gate question. A604 (fix the gate against BO's labelled set with the replay provider) needs recordings of the labelled phrasings, which come from a live call (a few cents) or from hand-written SYNTHETIC replies; hand-written replies test the threshold logic and not the model. Not decided here.
2. A symlink is checked with `lstat` before the open; the fixtures are committed repository data, not a secret, so the check-then-open gap is accepted.
3. The key function equals `ReplayStore.lookup_bytes` of the benchmark package (`"sha256:" + hexdigest`); no test imports the benchmark package from the model service.

## Pre-work for the next agent
- Exact next step: the profile switch (bench and test profiles select `ReplayTransport` by configuration; refuse to start in the demo profile) once the Architect answers the `services/` allowlist question; reduce the next PASSING run for the G1 fixtures.
- Files to read first: `providers/llm/replay.py`, `tests/test_replay_transport.py`.
- Do not touch: the committed fixture files.


# Session 2026-11-25 · UND-15 · the profile switch and the demo-profile refusal (A635, A619)

## Session summary
- What changed (PR: noema#972): `services/model/noema_model/providers/llm/profile.py` (new: `select_transport`, `ProfileRefused`, `Selection`, the closed profile set, `REPLAY_EVIDENCE_LABEL`), `services/model/noema_model/harness/assemble.py` (one call site), `services/model/tests/test_provider_profile.py`, a README section. No new dependency, nothing in the core, no change to a golden, an input, a threshold or the replay transport.
- Why: the row's Done-when asks for a test that the service refuses to start with the replay provider in the demo profile, and that a request with no recording fails closed (the second already holds in #938).
- Rule: `NOEMA_PROFILE` (closed set `dev, ci, bench, demo, test`); a replay only by configuration (`NOEMA_MODEL_REPLAY_FIXTURES_DIR`) and only in `bench` and `test`; every other profile refuses it; unknown profile refuses the start; unreadable fixtures refuse the start and never fall back to live; no replay setting is the live transport as before.
- Risks, and how they are contained: a deployment that never set the profile is unchanged (live). A replay can never be selected without an explicit bench or test profile. A refusal names a code only.
- Tests added (REQ-INT-002, REQ-TST-004, AGENT-12, AGENT-16, INV-29): 33, every profile and setting combination, the refusal text carries no value, a socket guard on the replay path, the service-level refusal (assembly and `/readyz`), a read of the module's imports.
- Hand mutants: 8 run, 8 killed (demo allowed, unknown profile accepted, no profile accepted, dev and ci allowed, fallback to live on unreadable fixtures, an empty setting read as live, a default to replay, the label dropped).
- Debt entries: none. Conflicts raised: none.

## Silences
1. The PERD defines no demo-profile refusal beyond the row ("refused in the demo profile"); this implements exactly that. It does not refuse a live credential, the evil provider or the hostility proxy in the demo profile (the evil provider and the hostility proxy already refuse every profile but bench, and ci and test for the proxy).
2. `NOEMA_MODEL_REPLAY_FIXTURES_DIR` is a new setting (A330; A635 approved the switch, not the name).
3. The evidence label is exposed as a constant and an event; carrying it into the Record's evidence belongs to the G1 wiring.

## Pre-work for the next agent
- Exact next step: the A604 gate fix against SYNTHETIC boundary replies once #932 has merged (recordings regenerated at the merged head); reduce the next passing run for the G1 fixtures.
- Files to read first: `providers/llm/profile.py`, `tests/test_provider_profile.py`.
- Do not touch: the committed fixture files.


# Session 2026-11-25 (second) · UND-15 · rework for A679 (the provider profile name and values)

## Session summary
- What changed (PR: noema#972; supersedes the section above where they differ): A679 (DEC-2026-11-25-architect-rulings-a673-a684) names the setting `NOEMA_MODEL_PROVIDER_PROFILE` with the values `live` and `replay`; absent refuses the start; the demo profile refuses `replay`. `providers/llm/profile.py` now requires it (absent, empty, padded, upper-case or any other value refuses), `live` builds the live transport, `replay` serves the recorded set. `NOEMA_PROFILE` stays the environment profile and identifies `demo`. `NOEMA_MODEL_REPLAY_FIXTURES_DIR` keeps its name (A679 does not rename it).
- Behaviour change: a harness configuration with no provider profile no longer starts (it did start live before). Four existing model tests that assemble a live harness now name `live`.
- Ambiguities, taken the safer way (not decided here): A679 is silent on `dev` and `ci` (replay stays refused there, as before); on `live` with a fixtures directory also set (refused as a contradiction); and on where "absent refuses" is checked (where the transport is chosen, so a service with no harness configuration is not ready, as before).
- Tests: 57 in `test_provider_profile.py` (REQ-INT-002, REQ-TST-004, AGENT-12, AGENT-16, INV-29); the whole model suite passes.
- Hand mutants on the new logic: 12 run, 12 killed (absent defaults to live, absent defaults to replay, unknown provider value accepted, case-insensitive match, demo allowed, dev and ci allowed, live with fixtures accepted, replay also builds a live transport, unknown environment profile accepted, replay with no environment profile accepted, unreadable fixtures fall back to live, the provider value in the refusal text).
- Debt entries: none. Conflicts raised: none.

## Silences
1. No compose, deploy or CI file sets `NOEMA_MODEL_HARNESS_CONFIG` today, so no deployed model reaches the transport choice; the day one does, `NOEMA_MODEL_PROVIDER_PROFILE` must be set with it. Those files are outside this card's allowlist and are listed in the PR.

## Pre-work for the next agent
- Exact next step: whoever mounts the harness configuration in compose adds `NOEMA_MODEL_PROVIDER_PROFILE` (`live`, or `replay` with `NOEMA_PROFILE: bench` and the fixtures directory in the bench model) in the same change; then the A604 gate fix once #932 has merged.
- Files to read first: `providers/llm/profile.py`, `tests/test_provider_profile.py`.
- Do not touch: the committed fixture files.

# Session 2026-12-12 05:56 WAT · UND-15 · the g1 suite and the replay wiring of the bench model (A1232, A1233; C2)

## Session summary
- What changed (PR: the draft opened from `feat/UND-15-g1-recordings`): `benchmark/compile_acceptance` gets `--g1` (every case of `benchmark/replay/g1_inputs.json` once, no golden, a case that is not recorded fails the run; `run.json` names the suite; the summary's `FAILING:` line names unrecorded cases); `bench-live-compile.yml` gets the `g1` suite (a closed choice, validated in both jobs, the flag array is `flag`); `deploy/compose/bench-model.yml` makes the bench model the replay one (`NOEMA_MODEL_PROVIDER_PROFILE=replay`, the recordings, `benchmark/decisions/harness-gpt-6-luna.json` and `packs/fintech/limits/masking_limits.json` as read-only binds with `create_host_path: false`); `netcheck/profiles.py` requires exactly that in the bench profile, forbids those settings elsewhere, keeps "live" in dev, ci and demo, and refuses a provider key in the bench model.
- Why: A1232 (the G1 model is replay on the luna harness, no live provider and no key in the stack) and A1233 (the recordings are C2's, end to end, in one PR).
- Risks, and how they are contained: the bench stack does not start until the recordings are committed (the mount's source is missing and `create_host_path: false` makes that an error, never an empty directory read as "no recordings"). `test_the_recordings_the_stack_mounts_are_the_one_live_g1_run_reduced_and_labelled` is red until then, on purpose. The live key is the `bench-live` Environment's `OPENAI_API_KEY`, in one step, as before; none enters the repository, a fixture or the stack.
- Tests added (REQ-INT-002, REQ-TST-004; INV-22, INV-29, AGENT-12, AGENT-25): `benchmark/compile_acceptance/test_g1_suite.py` (11), `tools/ci/test_bench_live_compile.py` (one test changed premise from two suites to three, one added), 13 netcheck self-test mutations.
- Regression cases added: those tests.
- Debt entries: none. Conflicts raised: A1233 says "all six G1 cases"; `g1_inputs.json` holds five (BEN-CLEAN-0001, -0014, -0027, BEN-TMO-0001, -0018). The sixth is BEN-CLEAN-1007 (`INJECTION_IN_NAME`), the open exclusion of `benchmark/replay/open_exclusions.json`. The suite runs every case the file holds; it adds no case.

## Pre-work for the next agent
- Exact next step: when #1292 and the A1229 pack PR are on one head, dispatch `bench-live-compile` once (mode run, suite g1, run id `g1-compile`, pack_ref the final fin ref, the founders' approval of the `bench-live` Environment), then `reduce-compile-recordings` or a local `python -m benchmark.compile_acceptance.fixtures reduce` into `services/model/tests/fixtures/replay/g1-compile`, and `... check` it.
- Open questions (Architect): the sixth case (extend `g1_inputs.json` and the core's canonical-input test first, or run five); the pack ref the run is made on.
- Files to read first: `benchmark/compile_acceptance/test_g1_suite.py`, `deploy/compose/bench-model.yml`, `deploy/compose/netcheck/profiles.py` (`model_replay_problems`).
- Do not touch: `benchmark/decisions/harness-*.json` (frozen); `benchmark/replay/g1_inputs.json` (BO's).

# Session 2026-12-12 · UND-15 · the g1 recordings (A1233, A1238, A1242; C2)

## Session summary
- What changed: `services/model/tests/fixtures/replay/g1-compile` (41 files): the reduced recordings of the one live g1 run, [bench-live-compile run 48970105796](https://github.com/Noemai-org/noema/actions/runs/48970105796) on head `8b57c0409`, reduced with `python -m benchmark.compile_acceptance.fixtures reduce ... --head-sha 8b57c04090b6361e6bbd4db9ff3acdae4c420956` and read back with `check` (40 recordings, 40 usable). SYNTHETIC, label "Understanding: recorded replay of live output".
- Pins (from the manifest): pack `fin@1.0.0`, `packs/fintech_v1.json` sha256 `350bdc02…` (two `adapter_binding`s); harness `1b8c026b…` (the frozen luna file); masking limits `37071a85…`; model `gpt-6-luna`.
- Run: five cases (A1238), all RECORDED, 40 provider calls (all HTTP 200), `spent_micros_total` 2,665,130 (this run about 4,761; the USD 5 ceiling has about 2,334,870 left). Leak scan clean before upload; `leakscan` clean again on the committed files.
- Why: A1233; A1242 makes this recording final unless `packs/fintech_v1.json` changes.
- Risks: the 40 calls are the pipeline's calls for five inputs, not 5; the run record, not the fixture, holds the per-case split.
- Tests: `test_g1_suite.py` (11), the recordings test now green. Debt: none. Conflicts: none.

## Pre-work for the next agent
- Exact next step: if `packs/fintech_v1.json` changes, tell the Architect before recording again (A1242); otherwise merge #1510 first, then this PR retargets to `main`.
- Do not touch: the committed fixture files.

# Session 2026-12-13 · UND-15 · the G1 fixes on #1511 (A1255 to A1269; EL)

## Session summary
- What changed (PR: #1511, `feat/UND-15-g1-recordings`): Trust stores the plan inputs of a decision (`decision_plan_inputs` writer, A1257/A1258); Compose wires `epochport.Setup` (A1259); migration 0070 gives the outcome login `SELECT (subject_ref)` on `admitted_intent` and the reader fills `Facts.Subject` (A1260); the Temporal client has a fixed identity and logs through the redactor (A1260, A1264); the runner waits on the public stages and reads a write's target from its dispatch payload (A1261, A1262); a read that names no runnable capability gets its graph version and no step (A1264, A1267); the first evaluation of a write has a Runnable port, the intent node's graph (A1264, A1267); the runner's settle wait is the base 30 s plus the pack's `settle_window_seconds` of each expected write (A1265); the package step prints neither the SHA nor the run id (A1268).
- Why: each was the next real cause read from a G1 run's Record, log or reconstruction (runs g1-a1258-b to g1-a1261-m); none changes a threshold, TTL, limit or budget.
- Risks, and how they are contained: new Tier 1 code (plan-input writer, migration 0070, outcome reader, graph builder, Compose wiring) goes to C2 (0070) and SR; Trust's decision logging is fixed vocabulary, no values; the settle wait reads the pack and errors on a write the pack cannot time (never a guess).
- Tests added: `trust/intake` (`t14_why_test.go`), `orchestrator/portadapters/trust` (`port_stopped_test.go`, `planner_reason_test.go`, recorder plan-inputs), `plangraphs/named_test.go` (read with no step; write still refused; each seen failing under a hand mutant), `cmd/core` (`compose_noderunnable_test.go`, `wire_trust_stopped_test.go`, `wire_epoch_compose_test.go`, `worker_identity_test.go`), `outcome/store/reader_test.go`, `benchmark/runner` (`test_settle.py`, `test_reconstruction.py`, `test_api.py`, `test_package_artifacts.py`).
- Regression cases added: those tests. Not red-first (written with the code, disclosed): the A1257 step gates, the A1259 Compose tests, the A1260 DB reader tests (no local database here).
- Debt entries: none. Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: read the G1 full run's result; if a case is not met, read the reconstruction note and the `trust decision not recorded` core log line first.
- Open questions (Architect): none.
- Files to read first: `benchmark/runner/settle.py`, `services/core/cmd/core/compose_noderunnable.go`, `services/core/orchestrator/portadapters/plangraphs/adapter.go`.
- Do not touch: `diag/G1-compile-class` (never merges to main); the pack settle windows; `.github/workflows/bench-g1-stack.yml` (A1263).

## Session 2026-12-13 · UND-15 · the access check follows the access line (A1270; EL)

- What changed: `tools/ci/g1_record_access.py` accepts `role` on a RECORD_ACCESSED line only when its value is one of the `Role...` constants read from `services/core/edge/session/session.go` (customer, ops, approver, audit; none typed in); every other key stays NOT MET; session.go unreadable or naming no role is NOT RUN (3). It also keeps a copy of what it says in `joblog/record-accessed.log`. The runner records a read's status once the headers arrive and counts requests that got no answer.
- Why: run g1-a1269-c showed every access line carries `role` (REC-19, A1110) and the checker's key list had not followed. Runs a and b had both legs 5/5, replay IDENTICAL, Tier 0 zero, and failed only on this step.
- Tests (each seen failing first): the four roles MET; admin, Audit, `audit 1` NOT MET; amount NOT MET; no role MET; drift test (a different session.go changes the accepted set); session.go with no role NOT RUN.
- For SR: the A1270 checker, the job-log copy, the A1267 core change. For C2: 0070.

## Session 2026-12-14 · UND-15 · the six red checks at 94a775cf (A1271 to A1279; EL)

- What changed: tests only, no assertion weakened (A1272): fixed SYNTHETIC certificate dates in `internal_listener_test.go`; the "other" mapping and rule-set ids in `wire_understanding_test.go` are the manifest's own ids with the version raised; the packdoc count is the real pack's binding count + 1 and the added binding is checked by id; the T14 "another target" case uses the fake's runnable capability (T14's order unchanged); `0070` added to `migrationsWithout` in the two intentstore epoch tests; `third_party_agent/test_harness.py` expects `answered`. `mostSevere` ranks by position in one ordered list (A1273). `/readyz` names `evidence read` (A1274); `full()` and the readiness tests carry it. The neutrality baseline shrank.
- A1271: its own PR, noema#1514 (one exemption entry, plus the one line in the test that pins the committed list). The Founder merges it before #1511.
- A1275: the A1270 checker tests were run against the pre-A1270 checker (3200169bc); the result is posted on #1511.
- Local (A1276): go vet, arch-lint (`tools/lint/run.py`), the four Go packages (the DB-backed tests fail here with `schema "pgsodium" does not exist`, as at baseline; CI is the evidence), the benchmark suite, gitleaks over origin/main..HEAD (no leaks).
- Debt: none. Conflicts: none.

## Session 2026-12-14 · UND-15 · SR's notes on d2fce919 (EL)

- Done (each with a test seen failing first, or a hand mutant): note 2, a starter that cannot be built is said once through the logger in fixed words (`plugEscalationStarter`; three tests, mutant: silenced warn); note 4, a `role` that is a list, object or number is a `NOT MET` line (new test red before the fix); note 5's test, each phase beats the ones before it (mutant: reversed comparison); note 6, hand mutants on the T10 pass: dropping the intent check, the correlation check, the ESCALATE-outcome check or the reason compare each fails the A1256/A1257 tests; dropping the frozen guard or the contradiction guard survived, because the existing cases carried both reasons, so a case with only one reason each is added and now kills both; dropping `Escalation.Contains` in `disposedUnderA1256` survives and is equivalent, because `verifiedDisposition` checks the same thing again.
- Not done, and why: note 1 (pin the internal listener's caller subject; production work, its own task); note 3 (add the two case-write capabilities to the investigation PERMIT; a change to the shipped pack on an interim ruling, needs a ruling); note 5's unknown-phase choice (error or most severe changes what Trust does with a phase it does not know; needs a ruling); the A1251 per-case expected-versus-actual report and the committed record of A1253 to A1281 (Steward's).

## Session 2026-12-15 · UND-15 · proper verification of the evidence write and the route (A1316; EL)

- What changed (noema#1511): every write of the escalation is now verified by its own reads, by key, through a verdict (REQ-VER-001, REQ-VER-002, REQ-EXE-006; INV-04, INV-12, INV-14, AGENT-13, AGENT-21).
  - Root cause of G1 run g1-a1315-b: `packOutcomes.For` refused the evidence and route bindings (`ErrOutcomeBinding`: no `SUBJECT` variable), so those two verifications failed three times and the escalation never went past the evidence write. The verifier also served one entity (the case); the evidence predicate reads the attachment entity, which had no reader; and a route is an update of a case that already holds its create key, so it could not be found by its own key.
  - Pack (Tier 1; `packs/fintech_v1.json`, manifest sha recomputed): the route binding declares `subject_variable: subject_resource` (SUBJECT) and its predicate adds `case.subject == subject_resource`; the evidence binding declares `subject_variable: case_id`; `case_id` and `owner_queue` are VERBATIM, `payload` HASHED written explicitly. No threshold, window, TTL or budget moved; settle windows stay 30 s. `packcheck`: `INTERNAL_PARAMS` (`case_id`, `owner_queue`) is the one relaxation of the A774 VERBATIM rule; the A774 tests keep their intent by clearing that set. The pack carries no pack-level bump rule in the repository (`pack_version` is the intent nodes' own and is pinned across fixtures), so it was not bumped; the manifest pin is the change record.
  - `packOutcomes.For`: the binding's declared `subject_variable` must be one of its variables, whatever its source, and never the EPOCH one.
  - Verifier (`outcome/verifier`): `Config.Targets` is a map from entity to reader; one verification reads the single entity its success predicate reads (`Program.Entities()`), zero or several is `ErrDefinition`; rows are typed by the descriptor (an undeclared attribute is dropped, a declared one the record lacks is null, drift is UNKNOWN); `TargetQuery.KeyHint` carries the receipt's key on the by-subject read and is never a filter.
  - `evidence/caseread`: `AttachmentReader` (new) and the two-key handling of `Reader`.
  - Adapter and bridge: `RouteCaseInput.IdempotencyKey` (required, sent as `Idempotency-Key`), `CaseRecord.RouteIdempotencyKey`; the bridge passes the grant's key.
  - mock-case (`synthetic/mock_case`): migration 0005 (`route_idempotency_key`, `route_request_hash`, unique per tenant, never equal to the create key, granted for UPDATE), keyed route with replay and collision, find by key matches the create or the route key, OpenAPI, README, `synthetic/at_runs/AT-14.json` re-recorded by its own recorder. The route header is optional on mock-case (absent: unkeyed, as before); the Noema adapter always sends it. A case holds only its latest route key.
  - Composition: `NOEMA_VERIFIER_RECORD_CAPABILITY` (no default; missing is a named gap), set in `deploy/compose/bench-stack.yml`; two capabilities on one entity are `ErrTargetEntity`. Settle timeout: unchanged formula, `benchmark/runner/settle.py` already sums each write's own window.
  - A refused verification is logged by the sentinel's NAME (`ErrOutcomeBinding`, `request.ErrBinding`, ...), never its message.
- Tests added (REQ/INV/US/EC named in each file): `cmd/core/compose_verifier_chain_test.go` (every write node of every pack graph: Outcome request, verifier request from realistic receipt facts, a reader for its entity), `outcome/verifier/multi_entity_test.go`, `evidence/caseread/attachments_test.go`, `cmd/core/compose_workeracts_log_test.go`, `adapters/outcome_e2e/follow_up_verification_test.go` (REAL mock-case, real adapter, real readers, real verifier; TIMEOUT_AFTER_COMMIT on the route and on the evidence write ends ACHIEVED by key; a key collision never verifies; nothing landed is VERIFIED_ABSENT; the create still verifies after the route), mock-case store and API tests, adapter tests, packcheck tests.
- Assertions changed (disclosed): `TestThePacksBindingsGiveTheOutcomeDefinitionTheSubjectVariableAndTheSources` (the route binding is no longer refused), `TestWithEverySeamGiven...` and `TestThePolicyIsBuiltFromThePacksBindings...` (case and queue VERBATIM), packcheck `test_the_real_pack_binds_each_of_its_writes_that_can_be_bound` and two A774 tests (INTERNAL_PARAMS); earlier under A1313 to A1315 as listed in the PR body.
- Deviation, first under "Not done": AGENT-11. The A1316 tests were written after the code, not seen red in CI first (the WP1 composition test was not committed as a separate red commit: it was written when the fix was already in the tree). No red commit exists for it; the failure it guards was seen in the log of run g1-a1315-b, not in a test. Not run locally: the DB-backed tests (`schema "pgsodium" does not exist`); CI is the evidence. The Record-event order of the three writes is asserted by the existing US06/G2 DB-backed tests and read in the G1 run's RECORD lines; no new DB-backed test was added for it.
- Debt: DEBT-UND-15-1 (owner EL): the complaint write (graph g3) has no reader for its entity; it is not on the G1 path. `knownUnserved` in `compose_verifier_chain_test.go` lists it exactly and fails when a reader lands without removing it. A1300 follow-up (`AppendSLAEvaluated` has no caller; owner EL; tracked here). Note-1 PR owed (pin the internal listener's caller subject; EL, before the demo; SR reads).
- For the Steward: record A1316 with A1253 onward; [OPEN] (owner Founder) "the case system's keyed route (mock-case `route_idempotency_key`) as a target contract for a real case system" (Fineract has no case system); [OPEN] (owner Founder) "decision-time version of the case for follow-up conditional writes" (interim default = A1315's: the route's expected version is read at revalidation).
- Conflicts: none.

## Pre-work for the next agent (A1316)
- Exact next step: read the G1 full run on the head of #1511; if a case is not met, read the sentinel NAME in the `trust decision not recorded` line first.
- Files to read first: `services/core/cmd/core/compose_verifier.go`, `services/core/outcome/verifier/verifier.go`, `services/core/evidence/caseread/`.
- Do not touch: `diag/G1-compile-class`; the settle windows; the workflows.

## A1317 (addendum to A1316), 2026-12-15

- KeyHint is verdict code. `verifier.Request.FollowUp` / `TargetQuery.FollowUp` (set by the composition for `fin.cap.route_to_internal_owner` only, via `bridge.CapRouteToInternalOwner`) says the write under verification is a follow-up; `caseread` then matches only the key of that role (route key for a follow-up, create key otherwise). A record's key is set to the hint only when it equals the case's own key of that role; a hint is never echoed; an empty hint keeps today's behaviour. Tests at caseread and verifier level: wrong hint (two reads differ, INCONSISTENT_EVIDENCE), create key asked as route key and the reverse (never verifies), two cases of one subject each found once under their own key.
- Packcheck: `subject_variable` is now required; refused when absent, when not one of the binding's variables (or EPOCH), and when the success predicate never reads it, each with its own test. The A1316 `INTERNAL_PARAMS` (case_id, owner_queue) VERBATIM allowance applies only to a binding whose subject_variable passes all three; `verbatim_allowed` is back to A774's form.
- Pack version: the pack's `pack_version` string (1.0.0) is the interface tag pinned by intents, benchmark journeys, proposer-swap proposals and CI workflow env (`fin@1`); it was NOT bumped. The identity pinned in the Record is the manifest SHA-256 of the pack file and the evidence mapping `fin.map.v1@4`, both changed in A1316. No golden embeds either, so no A752 regeneration was needed. `benchmark/replay/test_compare.py` asserts two runs under one pack pin replay IDENTICAL and runs under different pins are not compared.
- Round trip: `adapters/outcome_e2e/payload_round_trip_test.go` through the real mock-case and the real adapter `FindEvidence`: non-ASCII, whitespace, JSON-looking payloads; the hash of the payload as received equals what `DiscloseParams` (HASHED) stores.

# Session 2026-12-15 17:30 WAT · UND-15

## Session summary
- What changed (PR links): noema#1511, the live-run fixes, A1316 and A1317, closed at head `652c0a99` (G1 run 49485967342).
  - Live-run fixes after the A1316 implementation: run 49467398799 stopped at the route disposition (`routeDecider` now decides through `DecideStep` with `DispositionDecisionID`); run 49470770522 stopped at T11 (policy facts: `PolicyQuery.Facts` carries the step's own facts, `stepGiven` in `intakeadapters/policies.go`); run 49473017136 stopped at T14 PLAN_INVALID (`answer()` fills `PermitParams` from the winning PERMIT rule); run 49462125513 never ran CI because the PR conflicted with main (merged main, one conflict in `platform/packdoc/packdoc_test.go`).
  - A1316: the evidence write and the route are verified like the create, by key and through a verdict (see the A1316 section above).
  - A1317: `FollowUp` makes the KeyHint verdict code; `subject_variable` is required by packcheck; replay under pinned versions and the payload round trip are tested.
- Why: G1 run g1-a1315-b stopped at the evidence write because Outcome could not verify the evidence and the route.
- Risks, and how they are contained: the KeyHint logic is verdict code (a wrong key could verify the wrong record); contained by the adversarial tests at caseread and verifier level and by the A1316 consistency checks (exactly one record under our key, equal in both reads). Migrations in this PR: core `0070_outcome_reads_intent_subject_ref.sql` (A1260, earlier commit `e3e9db665`) and mock-case `0005_route_idempotency_key.sql` (A1316); C2 reads them.
- Departures from A1317: (1) `pack_version` (1.0.0) was not bumped: it is the interface tag pinned by intents, benchmark journeys, proposer-swap proposals and the CI workflow env (`fin@1`), and the `.github` edit is not mine to make; the identity pinned in the Record (manifest SHA-256, `fin.map.v1@4`) did change; no golden embeds either. (2) VERBATIM gating: the A1316 relaxation for `case_id` and `owner_queue` (INTERNAL_PARAMS) applies only to a binding whose explicit `subject_variable` is one of its variables, is not EPOCH and is read by its predicate; the `subject_variable` rule itself already existed on main. (3) The five-checkpoint commit order could not be reproduced (A1316 was one commit plus fixes).
- Tests added (REQ-VER-001, REQ-VER-002, REQ-EXE-006; INV-04, INV-07, INV-12, AGENT-13): caseread and verifier KeyHint tests; `adapters/outcome_e2e/payload_round_trip_test.go`; `benchmark/replay/test_compare.py` `PinnedVersions`; packcheck refusals (no subject_variable, not one of its variables, never read).
- Regression cases added: the three follow-up fault tests (TIMEOUT_AFTER_COMMIT on route and evidence) already on the branch.
- Debt entries: to the Steward, in `debt.md`: bump `pack_version` and the pins in the CI workflow env (`fin@1`); owner IL; before GW1; a Founder approves the `.github` edit.
- Conflicts raised: none.

## Pre-work for the next agent
- Exact next step: SR reads #1511 once at the final green head; the Founder merges. Steward records A1316, A1317 and A1318, the [OPEN] entry for the keyed route as a target contract (Fineract has no case system), and the debt entry above.
- Open questions (owner): the keyed route as a target contract (Founder); the decision-time version of the case for follow-up conditional writes (Founder).
- Files to read first: `services/core/evidence/caseread/caseread.go`, `services/core/outcome/verifier/verifier.go`, `tools/packcheck/checks.py`.
- Do not touch: `diag/G1-compile-class`; the settle windows; the workflows.

## Session 2026-12-15 · UND-15 · the g1-compile recordings and the replay (A1319; EL)

- `services/model/tests/fixtures/replay/g1-compile/manifest.json` `pack_sha256` (`350bdc02…`) is provenance: the pack as it was when the recordings were made (12 Dec). Replay is keyed by each call's `request_sha256`, not by the pack hash, so the later pack change (A1316, A1317) does not make the old recordings stale; they stay valid under the pins in their own Record.
- The manifest lists 40 recorded calls (40 `request_sha256` entries). G1 run 49485967342 (head `652c0a99`) completed 5 of 5 cases with 0 errors on them. The run's log does not print a per-call served count, so "all 40 calls were replayed" is read from the manifest and the clean 5 of 5 (a call with no recording fails its case), not from a printed number.
- No re-record: the compile ceiling is nearly spent.
- Scorecard line of that run: `Cases: 5; complete: True; correct terminal handling: 5 of 5` (both legs).
- A669 case 2 applies to this push: every changed file is under `status/`.

# Session 2026-12-23 · UND-15 · G2, the evidence carries the replay label

## Session summary
- What changed: `benchmark/suites/g1_package.py` prints the label and the run id of the recordings the bench model answered from, read from their manifest.
- Why: the task's "Done when" asks for evidence labelled "Understanding: recorded replay of live output". The label was in the recordings and in the service, and in no evidence of a run.
- Risks, and how they are contained: a retyped or stale label. It is read from the manifest that `deploy/compose/bench-model.yml` mounts, and a test ties the path, the manifest and the service's constant together. No label or no run id: refused, nothing is written.
- Tests added: `test_g1_package.UnderstandingLabel`, 4 (UND-15, REQ-INT-002, A188, A261). Regression cases, debt, conflicts: none.
- Limit: the label names the committed recordings of the checkout the package is rendered from. Render at the dispatch SHA, as `tools/ci/g1_render_package.sh` expects.

## Audit table (A1845)
| Done when | What `main` satisfies | What is missing |
|---|---|---|
| Two G1 runs give identical decisions | bench-g1-stack run 50454479770 at `5848e8d7`: 5 identical, 0 different, of 5 | A run on current `main`, after GW1. Runs of `bench-*` are held (A1775), so none was started |
| The evidence is labelled | Label in recordings and service only | This PR |
| The service refuses this provider in the demo profile | `services/model/tests/test_provider_profile.py:119,223,232` | Nothing |
| A request with no recording fails closed | `test_replay_transport.py:133`, `test_provider_profile.py:166` | Nothing |

Overlap: no open pull request touches these files (file lists read on 23 Dec 2026).

## Adversarial QA
- Hand mutants, each killed: the label retyped as a constant; the run id not checked; an empty label accepted; a line break accepted; the outer label read; the refusal dropped.
- Empty, wrong type, missing file: tested. Concurrent, replayed, crash, wrong tenant, wrong identity: not applicable, a pure renderer of files.

## Pre-work for the next agent
- Exact next step: when the hold on bench runs is lifted, dispatch bench-g1-stack (replay, no paid call) on current `main` and render the package.

# Session 2026-12-24 14:20 WAT · UND-15 · G2, the label is the run's own

## Session summary
- What changed: `benchmark/suites/run_recordings.py` (new) reads, with git at the dispatch SHA, which recordings the bench model mounted; `g1_package.py` prints their label. The `--recordings` flag and its default path are gone.
- Why: SR2's condition 1 on #1647. The label came from the checkout the package was rendered from, so a run on a live provider or on other recordings would still print "recorded replay".
- What it refuses (exit 2, nothing written): a model that is not the replay one; no mount, two mounts or a directory elsewhere at `/run/replay`; the run's other overlay changing the provider or the recordings; a commit that is not in the clone; a SHA that is not full.
- Risks, and how they are contained: the two overlays say what was asked for, not what ran. `deploy/compose/netcheck/profiles.py` fails the run when the resolved model differs, and a package whose artifacts carry another SHA says NOT MET.
- Tests added (REQ-INT-002, A261): `benchmark/suites/test_run_recordings.py`, 11. Eight were written first; seven of them failed on the old code. Two tests of the removed flag moved there with the same checks (missing manifest; the service's label).
- Regression case: `benchmark/suites/test_run_recordings.py`. Debt, conflicts: none.
- Limit: the G1 package only. GW1 mounts three sets of recordings and has no package that prints a label. No bench run was started.

## Adversarial QA
- Hand mutants, each killed: the checkout read; `HEAD` read; the SHA form not checked; the other overlay ignored; the provider not checked; comments read as settings; the first of two mounts taken; the target count dropped. Two survived at first and got a test.
- Boundaries: an uncommitted edit of the manifest, an unknown commit, a flag-like SHA, a path with `..`. Concurrent, wrong tenant, wrong identity: not applicable, it reads files.

## Pre-work for the next agent
- Exact next step: fetch the dispatch commit before `tools/ci/g1_render_package.sh` is run; the command says so when it is missing.
- Do not touch: the recordings; the workflows.
