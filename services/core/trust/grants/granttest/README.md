# services/core/trust/grants/granttest

Date: 2026-12-22 · Status: built (SEC-20); test support

Trust's SYNTHETIC key ring for tests (`trust.ed25519.2` signs, `trust.ed25519.1` is also active) with the verifier built over its public keys: what `grants.NewKeys` was in every test that issues or checks a grant. Test files and test-support packages only (lint rule `signer-test-import`). Run: via the tests that use it, for example `cd services/core && go test ./trust/recorder ./trust/grants`.
