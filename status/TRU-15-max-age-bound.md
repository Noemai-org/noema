# TRU-15 · max-age-bound (28 Dec 2026)

Follow-up to the review on noema#1610 (carried by #1830, merged). `LoadEvidencePolicy` refuses an age above the schema's maximum (86400) and reads the maximum itself; a test reads the schema file so the mirrored constant cannot drift.

Files: `services/core/trust/confirm/policyfile.go`, `policyfile_max_age_test.go`, the status file
Tests: `go test ./trust/confirm` OK on PG17-free run; red `ok` shown above for the age 86401
Review items not answered by this PR stay with their owners on noema#1610.
