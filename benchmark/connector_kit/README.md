# benchmark/connector_kit (BEN-38, REQ-TST-012)

`kit.qualify` drives a target through the `action-connector.v1` operations and returns an unsigned `connector-qualification-record.v1` body (tier A, B or C by A884) and what each probe saw. `kit.effective_tier` gives C for an expired or missing record.
`reference.ReferenceTarget` is an in-memory test double with one switch per defect. It is not the Vellum reference build and qualifies nothing.
Cross-account key probe (A885, from IL's `cross_account_reuse`): a key used on one account must not cause or hide an effect on another. The contract has no value for it, so a failure is reported as `NO_DEDUP_WINDOW` (tier C).

No signing, no signature check, no network adapter. Run: `python -m unittest benchmark.connector_kit.test_kit`. SYNTHETIC.
