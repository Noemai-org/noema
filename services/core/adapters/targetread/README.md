# adapters/targetread (ENV-26)

SYNTHETIC. The read path that replaces the stand-in for target data (REQ-ENV-009, REQ-ENV-012; A913, A927, A975). It reads a record service in the `read_state` shape of `action-connector.v1` and answers the ports of `adapters/fin.go`. Nothing composes it yet: EL composes it into `cmd/core`.

| Port | State |
|---|---|
| `Switch`, `Destination` (`NewRail`) | built over the record services: `SETTLED` is ACCEPTED, `FAILED` is REJECTED, `TIMED_OUT` and `PENDING` keep their names; credit and settlement are two facts; the observed time is the source's `as_of` |
| `Transactions`, `Ledger`, ownership (`NewAccounts`) | built over the identity service (`/v1/principals/{id}`) and Apache Fineract's savings account with its transactions |
| composition | **nothing composes it yet** (EL) |

**References.** The core passes `<kind>:<id>`. The prefix is configuration (INV-14); the record services and Fineract's `externalId` hold the id.

**Scope (INV-12).** The accounts of the session's principal are the identity service's answer, and no other account is read. An account that does not say it is the one asked for is MALFORMED. `Accounts.Owns` is the rail's `Owner`. Which Fineract savings id holds which account reference is configuration, written by the seed.

**The posting note (A989).** Fineract keeps a day and names no counterparty, so the seed writes both in `note`, in one form, field order included:

```json
{"v":"tx-note.v1","synthetic":true,"at":"2026-10-01T07:10:00+01:00","counterparty":"ben_0001","reversed_at":"2026-10-01T07:11:00+01:00"}
```

`reversed_at` is present only for a reversal. An opening balance is `{"v":"tx-note.v1","synthetic":true,"opening":true}`. Anything else is unknown: the candidate page is not complete, and the ledger read is unavailable. **A reversal made after the seed has no time in the note, so its ledger reads as unavailable**; verifying a correction through this path is not solved.

**Same facts as the stand-in.** `parity_test.go` reads `testdata/parity.json` (written by `benchmark/fixtures`, from one fixture) and holds the two read paths to the same candidates and ledger entries. It is not a verdict test, and it does not cover the rail.

**Differences from the stand-in.**
- A source that cannot answer fails the request here (UNAVAILABLE); the stand-in answers `unavailable: true`. Whether both give the same verdict is not tested.
- A transaction the ledger never posted (`NOT_POSTED`) cannot be a Fineract posting, so it is not a candidate and its reads are NOT_FOUND. A Fineract hold does not stand in for it: it refuses a note and shows as a real hold (noema#1393). Such cases run on the mock targets only (A1018); `python -m benchmark.fixtures.vellum <suite dir>` writes the manifest that marks them "not on Fineract".

Tests: `cd services/core && go test ./adapters/targetread/`.
