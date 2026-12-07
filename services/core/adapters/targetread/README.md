# adapters/targetread (ENV-26)

SYNTHETIC. The read path that replaces the stand-in for target data (REQ-ENV-009, REQ-ENV-012; A913, A927, A975). It reads a record service in the `read_state` shape of `action-connector.v1` and answers the ports of `adapters/fin.go`. Nothing composes it yet: EL composes it into `cmd/core`.

| Port | State |
|---|---|
| `Switch` | built: `SETTLED` is ACCEPTED, `FAILED` is REJECTED, `TIMED_OUT` and `PENDING` keep their names; the final flag is the source's |
| `Destination` | built: credit and settlement are two facts; the observed time is the source's `as_of` |
| `Ledger`, `Transactions`, identity | **not built** |

**Scope (INV-12).** The record services know one tenant and no principal. `NewRail` requires an `Owner`, asked before anything is sent; a transfer the principal does not own reads as NOT_FOUND. The `Owner` comes from the ledger side, which is not built, so the rail cannot be composed alone.

**One difference from the stand-in.** The stand-in answers `unavailable: true`. A record service that cannot answer fails the request, so this adapter returns a `ReadError` of UNAVAILABLE. Both are unknown, never empty; whether they give the same verdict is not yet tested.

Tests: `cd services/core && go test ./adapters/targetread/`.
