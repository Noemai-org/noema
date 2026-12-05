# benchmark/connector_kit (BEN-38, REQ-TST-012)

`kit.qualify` drives a target through the `action-connector.v1` operations and returns an unsigned `qualification-record.v2` body (tier A, B or C), the refusals no enum names, and what each probe saw.
`reference.ReferenceTarget` is an in-memory test double with one switch per defect. It is not the Vellum reference build and qualifies nothing.

INFERRED: the split between tiers B and C (`kit.B_TOLERATES`). No signing, no network adapter. Run: `python -m unittest benchmark.connector_kit.test_kit`. SYNTHETIC.
