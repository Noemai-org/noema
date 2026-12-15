# adapters/targetread (ENV-26)

SYNTHETIC. The read path that replaces the stand-in for target data (REQ-ENV-009, REQ-ENV-012; A913, A927, A975). It reads a record service in the `read_state` shape of `action-connector.v1` and answers the ports of `adapters/fin.go`. Nothing composes it yet: EL composes it into `cmd/core`.

| Port | State |
|---|---|
| `Switch`, `Destination` (`NewRail`) | built over the record services: `SETTLED` is ACCEPTED, `FAILED` is REJECTED, `TIMED_OUT` and `PENDING` keep their names; credit and settlement are two facts; the observed time is the source's `as_of` |
| `Transactions`, `Ledger`, ownership (`NewAccounts`) | moved to the target's own adapter folder (A958 lets only that folder name a target); not used by GW1 |
| composition | **nothing composes it yet** (EL) |

**References.** The core passes `<kind>:<id>`. The prefix is configuration (INV-14); the record services hold the id.

Tests: `cd services/core && go test ./adapters/targetread/`.
