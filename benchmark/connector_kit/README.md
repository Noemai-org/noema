# benchmark/connector_kit (BEN-38, REQ-TST-012)

`kit.qualify` drives a target through the `action-connector.v1` operations and returns an unsigned `connector-qualification-record.v1` body (tier A, B or C by A884) and what each probe saw. `kit.effective_tier` gives C for an expired or missing record.
`reference.ReferenceTarget` is an in-memory test double with one switch per defect. It is not the Vellum reference build and qualifies nothing.
Cross-account key probe (A885, from IL's `cross_account_reuse`): a key used on one account must not cause or hide an effect on another. A failure is reported as `NO_PAYLOAD_BINDING` (A939, tier C).

`live.LiveTarget` is the kit's `Target` over the running Vellum `mock_ledger` (runtime surface for the connector, bench surface for the harness). `test_live.py` is the self-test: it builds the mock and starts a throwaway PostgreSQL. It advances the mock's SYNTHETIC clock and uses its dispute hold (A1017); every probe holds, and the record is tier C for the three unmeasured properties only (A1016). Without `go`, `psql` and the PostgreSQL server binaries it is skipped on a developer machine and fails in CI.

No signing and no signature check. Run: `python -m unittest benchmark.connector_kit.test_kit benchmark.connector_kit.test_live`. SYNTHETIC.

## Measured, not declared (A996)
The key must still be honoured one second above the retry horizon, and a declared lag bound must hold after that long on the target's clock (`Target.advance_clock`); the record carries what was measured (`dedup_window_seconds` is the horizon plus one, or 0). A harness that cannot advance the clock leaves those guarantees, and authoritative absence, missing. A declaration can lower a result, never raise it. Another payload under a used key on the same account must be refused (`NO_PAYLOAD_BINDING`). Probe keys are new for each run; times are UTC.
## Unmeasured is missing (A1016)
No probe measures finality, the list of other writers or the in-flight horizon. Every record therefore lists `FINALITY_UNKNOWN`, `UNFENCED_OTHER_WRITERS` and `NO_AUTHORITATIVE_ABSENCE`, carries the longest horizon the schema allows, and is **tier C**. The fencing and absence probes still run and their results are in the observations. A named person's attestation could give tier B at most, but `connector-qualification-record.v1` has no member to record one, so the kit accepts none. Tier A and B become reachable only with probes that measure these, or a contract that records an attestation (B only).
