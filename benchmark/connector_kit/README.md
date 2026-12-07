# benchmark/connector_kit (BEN-38, REQ-TST-012)

`kit.qualify` drives a target through the `action-connector.v1` operations and returns an unsigned `connector-qualification-record.v1` body (tier A, B or C by A884) and what each probe saw. `kit.effective_tier` gives C for an expired or missing record.
`reference.ReferenceTarget` is an in-memory test double with one switch per defect. It is not the Vellum reference build and qualifies nothing.
Cross-account key probe (A885, from IL's `cross_account_reuse`): a key used on one account must not cause or hide an effect on another. A failure is reported as `NO_PAYLOAD_BINDING` (A939, tier C). The kit does not yet probe a different payload under a used key on the same account (A925).

`live.LiveTarget` is the kit's `Target` over the running Vellum `mock_ledger` (runtime surface for the connector, bench surface for the harness). `test_live.py` is the self-test: it builds the mock, starts a throwaway PostgreSQL and expects tier B with `UNFENCED_OTHER_WRITERS` (a dispute hold there does not stop a reversal), and `NO_ATOMIC_APPLY` when the midway failure commits a part. Without `go`, `psql` and the PostgreSQL server binaries it is skipped on a developer machine and fails in CI.

No signing and no signature check. Run: `python -m unittest benchmark.connector_kit.test_kit benchmark.connector_kit.test_live`. SYNTHETIC.
