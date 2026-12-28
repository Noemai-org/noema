# services/core/orchestrator/portadapters/handoffbind

Date: 2026-12-24 · Tasks: EXE-18, TRU-25 · REQ-TRU-010, INV-12

Fills `recorder.HandoffSettings`: which version of the tenant's handoff setting an ESCALATE is bound to. The read runs in the decision's own transaction, on Trust's tenant login. It decides nothing.

Tests: `go test ./orchestrator/portadapters/handoffbind` (needs PostgreSQL, see `internal/testpg`).
