# services/core/platform/sigverify/sigtest

Date: 2026-12-22 · Status: built (SEC-20); test support

SYNTHETIC Ed25519 rings under real key IDs for tests (derived seeds, never stored). Test files and test-support packages only: the lint rule `signer-test-import` (canary `tools/lint/canaries/signer-test-import`) fails a non-test file that imports it. Not a loader of key files (that is `trust/grants/trustkey`). Run: `cd services/core && go test ./platform/sigverify/sigtest`.
