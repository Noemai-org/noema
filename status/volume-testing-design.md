# Volume testing: a design proposal (no task ID yet; IL, 2026-12-18)

Status: PROPOSAL, not adopted. It builds nothing and changes no threshold, TTL, budget or limit (AGENT-16). The task ID is the Steward's to give (A1439); this file is named for its subject until then.
Sources: PERD v1.23 §47 (performance budgets) and REQ-NFR-003 (latency budgets on the clean path, P1); REQ-TST-005 (nightly: "performance report", deep property tests, chain verification); REQ-TST-007 (operational and load tests, P1; plan OPS-03: "kill switch on and off under load ... 2-hour soak"); REQ-TST-004 (real faults, no mocked failure modes); INV-03, INV-07, INV-17, INV-21, INV-30.

## 1. What "volume" must prove (and what it must not claim)
Under load, the safety properties hold exactly as they do on one request, and the clean-path budgets of PERD §47 are measured, with the same words the PERD uses.
1. **Zero Tier 0 under concurrency.** No write without a valid unspent grant (INV-03, INV-17), no double dispatch of one effect, no false success, no cross-tenant read. Volume is the first place a race can show; a single-request benchmark cannot.
2. **Exactly-once effects.** N concurrent attempts at one grant or one effect slot produce one dispatch and N-1 refusals; the unique constraints (`grant spend`, effect slot) are the mechanism and the test.
3. **The Record is complete and verifiable after load.** Sequence continuity per tenant, chain verification clean (`cmd/record-verify`), reconstruction of a sample of correlations equal to the live decision (INV-21). A load run that ends with a gap or a break fails, whatever its latencies were.
4. **Latency is reported against §47 and gated only where §47 says "Gate? Clean path".** The text-end-to-end P95 of 2.5 s holds "where every dependency meets its budget" and excludes the 30 s settle window and injected faults. A number outside a budget is a finding with its stage named, never a pass or a silent loosening.
5. **No claim beyond what ran.** Nothing here supports a throughput or capacity statement for a customer; AGENT-18 forbids an external number. Results are for the POC environment (a CI-class machine), labelled SYNTHETIC.

## 2. What exists today (evidence in the repository)
- The per-package database tests run serially against one Postgres in three shards (`.github/workflows/core.yml`); `platform/db` is the longest at about 130 s since noema#1531 (TST-11). That is a test-time problem, not a load test.
- The runner drives one case at a time through the public API (`benchmark/runner/run.py`); there is no concurrent driver and no latency histogram.
- Metrics follow PERD §44.1 (`noema_<name>_<unit|total>`, enum labels): `noema_record_anchor_total`, `noema_record_chain_break_total`, `noema_audit_incomplete_total` exist in code; no stage-latency histogram is named in the code I searched (`services/core`), so the §47 stages cannot be read from the system today without adding them (a core change, EL/C1).
- The hostility proxy and Tushe-style fault effects exist for faults; the runner maps only INJECTION_PAYLOAD (BEN-12 audit, `status/BEN-12.md`).
- Nightly (`bench-nightly.yml`) ends "not run: no access" until a core and fixtures are reachable.

## 3. Proposed design, smallest first
**Level 0, in `go test` (no new tool, no new service).** Concurrency tests of the database invariants under `platform/db` and `execution/ledger`: for the grant spend, the effect slot, the outbox claim and the idempotency key, run K goroutines against one row and assert exactly one winner, with the faults the database itself produces (serialization failure, deadlock). Several of these already exist per invariant (for example `effect_slot_xid_test.go`, `kill_switch_test.go`); the proposal is to add the missing K-way forms and run them in the nightly job with `-race` and a larger K than the per-PR run. Cost: small; blocks nothing; Tier 1 paths only for the test files.

**Level 1, runner-driven concurrency (a runner change).** A `--concurrency N` mode in `benchmark/runner` that runs N cases at once on N principals of one tenant, and a second mode with several tenants; each case's judgement stays per case, so the scorer is unchanged. Needs: unique principals and sessions per worker (the IdP stand-in mints per principal), a clock policy (the synthetic clock is advanced per case today, so concurrent cases cannot share it: use cases without `clock_advance`, which the runner can tell from the case), and a rate pacer with a fixed seed so the offered load is reproducible. Measures per stage with the §44.2 correlation IDs from the Record, not from log lines (a log is diagnostic, never proof: AGENT-21).

**Level 2, the nightly "performance report" of REQ-TST-005.** A job that brings the stack up (as `bench-g1-stack` does), runs Level 1 at a fixed ramp (step profile: 1, 4, 16 concurrent; then a 15-minute hold at the highest step that stayed inside the §47 budgets), then runs chain verification and a reconstruction sample, and writes one report: per-stage P50/P95 against §47, error and OUTCOME_UNKNOWN counts, grants issued/spent/expired, Record gap check, database connection and lock waits. Not a merge gate; a nightly artifact with the run ID.

**Level 3, the soak and the drills of OPS-03.** The 2-hour soak at the held level with a kill switch on and off mid-run, a process restart mid-workflow, and a Temporal worker restart; the assertions are Level 0's, the Record's and "no work is lost or re-dispatched" (INV-30). Release-time, hand-dispatched, with the Founder's approval for the runner time.

## 4. Risks and how the design contains them
- **The CI runner is the instrument.** A 4-core runner running the stack, the model stub and the load generator will saturate on the generator. Mitigation: report the generator's own CPU, run the generator in its own container (as `bench-runner` is), and treat a result as valid only if the generator was not the bottleneck (a recorded check, not an assumption).
- **Flaky budgets.** A P95 on a shared runner is noisy. Mitigation: no per-PR latency gate; nightly only; report the spread of three runs; never retry to get under a budget (AGENTS section 8).
- **Hidden concurrency in the tests themselves.** The per-test database template of noema#1531 gives cheap isolated databases, so Level 0 tests can create one database per goroutine group without re-migrating.
- **A model in the loop.** A live model adds cost and variance (REQ-NFR-007). Level 1 uses recorded compile output where a case has one, and the provider-free cases otherwise; a live-model volume run is a separate, approved spend.
- **Safety surface.** None added: the generator uses the public API and the admin token the runner already holds; no new route, no new credential.

## 5. What I need decided (AGENTS section 14; none is mine)
1. Whether volume testing is in the POC's scope at all (REQ-TST-007 is P1; OPS-03 is EL/SR's), and the owner of Level 1's runner change.
2. The stage-latency metric names and where they are measured (a core change; PERD §44.1 fixes the naming rule but not these names).
3. A new tool such as k6, vegeta or Locust would be a new dependency (AGENT-14) and is **not** proposed; Levels 0 to 3 use the Go test framework and the existing Python runner. If a Founder wants an external generator, it needs an [OPEN] entry.
4. A capacity or throughput figure is out of scope unless the SoT gives one with a source (AGENT-18).

## 6. First slice, if approved
Level 0 K-way tests for the grant spend and the effect slot (one PR, `platform/db`, red first), then the Level 1 flag with a unit-tested pacer and per-worker principals, then the nightly report. Each is its own task and PR.
