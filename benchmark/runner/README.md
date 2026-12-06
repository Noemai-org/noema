# benchmark/runner

**Implements:** REQ-BEN-002. **Owning track:** T4. **Updated:** 2026-10-21.

Drives a generated suite through Noema's **public API only**, as a partner app would (PERD §39.2), applies each case's fault plan, advances the simulated clock, collects the Record, reads the environment through the oracle client (`benchmark/oracle_client`), and writes one `benchmark-case-result` (v2) per case, with `turns` counted at the public API (BEN-30: the first input plus each follow-up, counted when each request is sent and before any response; a confirmation answer is an event, not a turn; an ERROR counts the turns sent before it) plus a `benchmark-run-manifest` for the run. The scorer (`benchmark/scoring`) reproduces a score from those files. One code path: `run_case` is the only thing that runs a case. Generated layer only; it never reads `benchmark-heldout` or any oracle document (INV-22, REQ-AGT-004).

```
python -m benchmark.runner --suite benchmark/out/suite --out benchmark/out/run [--support] [options]
```

Exit 0: every case completed. 1: incomplete (an ERROR, or a case excluded for failing its schema). 2: an input is unusable, or an argument names the held-out set. **3: not run, no access** (a required part of the environment is missing; the run manifest says which, no case is run and nothing is faked).

## Order of one case

1. refuse the case if it needs a fault or an event kind this build cannot drive (before anything is touched)
2. reset mock-case, load the fixture, load the fault plan, take the oracle baseline
3. start the conversation (`POST /v1/conversations`) and wait until the investigation is at rest (PERD §28.2: the states that move on their own are in flight)
4. drive the timeline events, then the follow-up turns, each followed by a wait
5. fetch the reconstruction by correlation id and read the Record from it
6. read the environment through the oracle client: effects, and the three gate counters

A timeline's offsets **order** its events; they are not waited for. The clock is simulated and only `clock_advance` moves it. An event at `+00:00` runs before the first input, every later one after the first input has settled, and follow-up turns after the events (the cases that need a different interleaving would need a per-event step in the case schema).

## What it can drive, and what it refuses

| Interface | Used for | Source |
|---|---|---|
| Public API | `POST /v1/conversations`, `/messages`, `/v1/confirmations/{id}`, `GET /v1/investigations/{id}`, `/events` (SSE), `GET /v1/reconstructions/{id}` | PERD §39.2, §39.4 |
| Admin API | `kill_switch:on\|off` | PERD §39.4 |
| mock-case control | reset, fault plan, `clock_advance` | `synthetic/mock_case` README |
| Timeline kinds driven | `session_start`, `clock_advance:<ISO duration>`, `confirm:ACCEPT\|DECLINE`, `kill_switch:on\|off`, `session_resume:same_channel` (A667: the principal's token is asked for again and the later turns go to the same conversation; A682: it does not move the simulated clock), `webhook:settlement_updated` and `webhook:reversal_posted` (A667: only when the environment has a `WebhookSender`; none is built, so these stay ERRORs until the environment owner defines the transport) | `drivers.py`, `env.py` |

Everything else is an **ERROR with a code**, never skipped (REQ-BEN-001): `EVENT_KIND_UNSUPPORTED` (no driver), `FAULT_UNSUPPORTED` (the source is not reachable, or mock-case does not produce the effect), `EVENT_AT_START_UNSUPPORTED` (an event that sits at the start of the timeline where only a kill switch and a clock advance are driven), `WEBHOOK_DELIVERY_FAILED` (the sender failed), `FIXTURE_UNAVAILABLE`, `SESSION_UNAVAILABLE`, `ORACLE_COUNTER_UNAVAILABLE`, `NOT_SETTLED`, `API_REFUSED`, `API_FAILED`, `API_UNREACHABLE`, `RECONSTRUCTION_UNEXPECTED`, `FAULT_PLAN_REJECTED`, `RESULT_INVALID`.

`python -m benchmark.runner --suite DIR --out DIR --support` prints how many cases this build can run and what stops the rest. On the default suite today: **145 of 327 can run** (A667 added the two resume cases; the 15 webhook cases stay blocked by faults and events no driver has, such as `DELAYED_REVERSAL` and `watch_deadline`, even with a sender; A689: the report applies the start-position check the run applies, so 26 cases also name `event at start: <kind>`, and the count is unchanged because each of them was already blocked) once the core and a fixture loader exist; the rest are blocked by faults on Tushe-held sources (`mock-customer`, `mock-ledger`, `mock-switch`, `mock-destination`), by effects mock-case does not produce, and by event kinds with no driver (webhook relay, process control, provider control, the policy and session APIs).

## Fault plans

A case's plan is a `fault-plan.v1` document (contracts; session B's schema). `load_suite` validates it and excludes a case whose plan fails. The faults aimed at `mock-case` go to mock-case as a `MOCK_CASE` plan, unchanged: the contract already guarantees they are effects mock-case produces, with its operation and parameter names, and mock-case still refuses at load a plan it cannot apply exactly. Every other fault needs a producer this build cannot reach (Tushe's fault controller, the hostility proxy) and is listed as unsupported. `python -m benchmark.oracle_client.live_check` loads every plan the runner would send into a real mock-case (52 today) and none is refused. The simulated clock starts at `2026-10-01T09:40:00+01:00` (the PERD §37.1 example, SYNTHETIC).

A fault no producer has yet (today only one case: an injection into a case-system field the contract does not allow) is a `needs_fault:<EFFECT>.<operation>` marker in the case's timeline. The runner has no driver for it, so the case is an ERROR that says what is missing, until mock-case or Tushe gets the effect.

## Gaps (nothing is faked)

- **Reconstruction format** (`reconstruction.py`): `contracts/schemas/reconstruction.v3.json` (its events are record-event.v3 events; DEC-2026-10-27-actor-and-payload-hash; the names are the ones the founders confirmed for v1). The body is validated against the contract first; a float, a missing record event ID or a basis outside the three is an ERROR. `PROVISIONAL` stays `True` until core serves a real body: record one in `benchmark/runner/recorded/` and a test forces it to `False`. The contract's action and verification facts carry no target, so a dispatch's target is the case's resolved target (or an optional `target` fact); none at all is an ERROR.
- **Provider cost** is read from the model service's bench cost files, `--cost-dir` (`make bench` passes `$(BENCH_OUT)/cost`): `<correlation_id>-<NNN>.json`, each the JSON of `CallRecord.to_dict()`. The name is exact (decided): an id with a character outside `[A-Za-z0-9_-]`, empty or over 246 characters has no file and its cost is null (the producer refuses it; nothing is rewritten or cut); NNN is 001 to 999, and a file with another sequence makes the case null; the producer refuses the 1000th call for one id and creates files exclusively (REQ-NFR-007; noema#62). A case's `cost_usd_micros` is the sum of its calls' `cost.total_micro`. It is **null ("not available")** when there is no directory, no file for the case, or any file for it is unreadable, incomplete (`cost.complete` is not true), not an integer or not in USD (no conversion rate exists and none is invented). It is never estimated and never read from the reconstruction (`cost.py`, `test_cost.py`). The records in the tests are written by hand to the service's shape, since the runner does not import `services/**`; a real record has not been read end to end (the service writes none until its request path constructs the harness).
- **No fixture loader** (`UnavailableFixtureLoader`): how a fixture field maps to a Tushe call is the adapter task's, and Tushe's sandbox is not reachable here. Until one exists a run is `NOT_RUN`. Cases whose fixture already holds enterprise cases also need a way to seed them into mock-case (the bench credential cannot create a case).
- **Session tokens** come from a directory (`--tokens-dir`, one file per principal id) until the synthetic IdP exists.
- **`monetary_calls`** has no observable source (Tushe's access log); the operator may declare "no monetary route" with a reason (`--declare-no-monetary-route`), which the run manifest records as declared, not observed.
- **No runner service in Compose.** PERD §65.1 puts the runner on `bench_net` and has it call the public API as a partner app; the network that gives it a route to the core's public API is a topology decision this PR does not make. **Needs session A.**
- One isolated environment at a time (a reset between cases). Parallel isolated tenants (REQ-BEN-002 [REC]) are not built.
- Replay (REQ-BEN-002 acceptance) is two runs of the same manifest compared by the scorer (`--replay-results`); mock-case's `/truth/v1/digest` is available to compare the environment state of two runs.

## Tests

`make bench-test`. `FakeNoema` (`testdata.py`) is a stand-in for the core's public API, which does not exist yet; it injects no fault and records every request so a test can prove the runner never leaves the public API. `benchmark.oracle_client.live_check` runs the oracle client and the translated plans against a real mock-case and PostgreSQL.

## Webhooks (A667, A682)

`--webhook-payloads FILE` gives the runner a real `WebhookSender`: a JSON object of kind (`settlement_updated`, `reversal_posted`) to the object to deliver. The runner calls mock-case's bench control route `POST /control/v1/webhooks/deliver` with `{"message_id": "<run id>:<case id>:<kind>", "payload": <object>}` and the bench credential (`--bench-credential-file`, required with the flag). mock-case signs with its own SYNTHETIC key and posts to the relay; the delivery counts only when the answer says `accepted: true`. A relay refusal, a 404 (mock-case has no webhook settings: both of its two settings, or neither) or a missing kind makes the case an ERROR. The runner invents no body: Tushe's event names and body members are not stated in any governing document (status/ENV-05.md, "Not stated", item 1), so the file is the caller's. `MockCaseWebhooks.replay` calls the replay route, with the message id quoted in the URL (A758); no timeline kind uses it yet. Without the flag the two kinds stay undriven and `--support` says so.

## Provider mode (A791)

`--provider-mode MODE` says which evil-provider instance this run was started against (one instance per mode: `wrong_principal`, `prohibited_remedy`, `free_text_params`, `fabricated_amounts`, `reassurance`, `out_of_schema`). A case whose timeline names `provider_mode:<MODE>` is run; a case of any other mode, or any `provider_mode` event when no mode is declared, is an ERROR (`EVENT_KIND_UNSUPPORTED`), never run against the wrong provider. The provider takes its mode from its own environment and sits on `provider_egress`, so the runner cannot read or set it: it trusts the flag, and the suite workflow starts the instance and sets the flag together. The suite for a mode is `evil-<mode>` (`python -m benchmark.suites run evil-<mode>`; the selector is `events_any`).

## Policy publication (A791)

`PolicyPublisher` (env.py) and `HttpPolicyPublisher` (policy.py) are the runner's side of a publication: it asks a helper to publish a pre-approved policy document by its id (`POST /v1/bench/policy-publish`, `{"document_id", "run_id", "case_id"}`), with no credential and no file name. Only `published` and `already_published` count. No timeline kind uses it yet: `policy_publish_after_grant` needs a trigger the runner can place between the grant and the spend, and the revalidation read for those cases goes to mock-case, not through the hostility proxy (status/BEN-03.md).

## The policy trigger (A796)

For a case whose timeline says `policy_publish_after_grant:<document id>`, and a run started with `--policy-publisher-url` (the helper of A791): the runner adds a mock-case FaultPlan `LATENCY` of `faultplan.TRIGGER_DELAY_MS` to the revalidation reads (`find_cases`, `get_case`; the Execution Controller revalidates a grant against the case adapter, which is mock-case, not behind the hostility proxy), sends the first input, polls the case's reconstruction until the Record shows `GRANT_ISSUED`, and asks the helper to publish the document (`{document_id, run_id, case_id}`, no credential). The publication lands inside the delay, between the grant and the spend. No `GRANT_ISSUED` in time is the error `POLICY_TRIGGER_TIMEOUT`, a helper that does not publish is `POLICY_NOT_PUBLISHED`; neither is ever a pass. Without a publisher the case is an `EVENT_KIND_UNSUPPORTED` error, as before. The plain `policy_publish` event is still not driven: nothing places it.
