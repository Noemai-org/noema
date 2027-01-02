# platform/integrationdoc

Date: 2026-12-29 · Status: built (PCK-07, finding D7; A1073, A2384)

Reads an integration contract of major 3 (`contracts/schemas/integration-contract.v3.json`) and answers, for a capability id, its consequence class (`TRANSFERS_VALUE`, `ORIGINATES_VALUE_TRANSFER`, `NO_VALUE_TRANSFER`) and whether it has a callable path at all. A capability with no class, and one of class `ORIGINATES_VALUE_TRANSFER`, have none (BD-08, INV-05, REQ-CAP-002). The class table is the contract's; the core holds none.

`Load` also refuses what the schema cannot say: a capability listed twice, a `WRITE` credential naming a capability with no class, and one naming a capability that originates a value transfer.

Run its tests: `cd services/core && go test ./platform/integrationdoc/`. Not wired into the composition yet: no consumer in `cmd/core` reads an integration contract today. The wiring is the next change that does.
