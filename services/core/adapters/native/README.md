# adapters/native

SYNTHETIC (A1117). The client for a target that serves `action-connector.v1` itself. What differs between two uses is a binding file.

- `../gwsyn/` binds the benchmark pack's three commands and its `entry`, `hold` and `record` evidence over `mock_ledger` and `mock_customer`.
- `../acctprofile/` is the read-only `profile` source of the `acct` pack over `mock_customer`.

Qualification: `benchmark/connector_kit/test_native_live.py` prints one record per command with the CI run that made it. Nothing in `cmd/core` composes these yet.
