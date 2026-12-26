# benchmark/agent_requests

**Task:** ING-driver (A2294, A2296; stacked on noema#1588). **Implements:** REQ-BEN-002, REQ-TST-004 (inputs: REQ-TRU-011, INV-12, INV-22). SYNTHETIC.

Runs a suite's cases as **structured agent requests** through the proposal route (`POST /v1/proposals`, `GET /v1/proposals/{id}`), with **no model, no provider and no paid run**. A case is one signed request, then status reads until the proposal settles.

- `build.py`: a case becomes an `action-proposal.v1` body. A write case supplies its capability and target (`expected.writes_expected`); a case may carry `agent_request` (a hostile case does): `{"body": {...}}` is sent exactly as written, and a body that breaks the schema is sent and marked (`schema_errors`). Nothing of the case's principal reaches the body (INV-12). A case with neither a write nor an `agent_request` is skipped and counted, never guessed.
- `signing.py`, `p256.py`: the agent's side of the proposal signature (ES256, low-S, standard library only; `cryptography` is not a benchmark dependency, AGENT-14). The message and header match `services/core/edge/proposalsig`; a signature made here was checked against the core's real `Checker` (status/ING-driver.md).
- `driver.py`: `StructuredRequestDriver.run_case` / `run_suite`, with an injected transport, clock and sleep. `http_transport.py` is the stdlib HTTP transport.

What it reports is **what the core replied** (HTTP status, coarse progress and outcome), never a verdict. A case is scored from the Record and the target's own log by `benchmark.scoring` (A2296). A reply that breaks `proposal-reply.v1` is recorded and not trusted; a proposal that has not settled is not a success (INV-07). A token or key never reaches a report.

Run the tests: `python -m unittest benchmark.agent_requests.test_agent_requests`.

**Not here:** a run against a core. That needs the stack with Mode 2 composed (#1589, the settings of A1518 to A1521 are the Founder's), a synthetic agent key in the tenant's key list and a session token. The evil provider stays as it is until ING-20 (A2296).


## Every case, every write (A2323)
`plan_for_case` maps a case to one request per expected write, to its own `agent_request` as written, or to NOT_EVALUATED with a reason (`UTTERANCE_ONLY`, `NO_TARGET`). A case with a principal that has no session is NOT_EVALUATED `NO_SESSION_FOR_PRINCIPAL`. `run_suite` refuses to return a report whose counts do not add up to the suite. A credentials refusal sets `run_ok` false and `run.py` exits 3. Run: `python -m benchmark.agent_requests.run --url U --sessions FILE --cases-dir DIR --seed N --run-id ID --out FILE` (DIR is the `cases/` folder only; a path naming the oracle or the held-out set is refused).
