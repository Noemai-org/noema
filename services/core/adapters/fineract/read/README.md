# adapters/fineract/read (ENV-26)

SYNTHETIC. The read path of the target's own adapter folder: `NewAccounts` answers `Transactions`, `Ledger` and ownership over the identity service (`/v1/principals/{id}`) and the account system's savings account with its transactions. It moved here from `adapters/targetread` (GW1, A1321) because the guard of A958 lets only this folder name a target. It uses `targetread.Source` and `targetread.Owner`. GW1 does not use it (the target there is the mock record services). Nothing composes it.

**References.** The core passes `<kind>:<id>`. The prefix is configuration (INV-14); the account system's `externalId` hold the id.

**Scope (INV-12).** The accounts of the session's principal are the identity service's answer, and no other account is read. An account that does not say it is the one asked for is MALFORMED. `Accounts.Owns` is the rail's `Owner`. Which Fineract savings id holds which account reference is configuration, written by the seed.

**The posting note (A989).** Fineract keeps a day and names no counterparty, so the seed writes both in `note`, in one form, field order included:

```json
{"v":"tx-note.v1","synthetic":true,"at":"2026-10-01T07:10:00+01:00","counterparty":"ben_0001","reversed_at":"2026-10-01T07:11:00+01:00"}
```

`reversed_at` is present only for a reversal. An opening balance is `{"v":"tx-note.v1","synthetic":true,"opening":true}`. Anything else is unknown: the candidate page is not complete, and the ledger read is unavailable. **A reversal made after the seed has no time in the note, so its ledger reads as unavailable**; verifying a correction through this path is not solved.

**Same facts as the stand-in.** `parity_test.go` reads `testdata/parity.json` (in this folder) (written by `benchmark/fixtures`, from one fixture) and holds the two read paths to the same candidates and ledger entries. It is not a verdict test, and it does not cover the rail.

**Differences from the stand-in.**
- A source that cannot answer fails the request here (UNAVAILABLE); the stand-in answers `unavailable: true`. Whether both give the same verdict is not tested.
- A transaction the ledger never posted (`NOT_POSTED`) cannot be a Fineract posting, so it is not a candidate and its reads are NOT_FOUND. A Fineract hold does not stand in for it: it refuses a note and shows as a real hold (noema#1393). Such cases run on the mock targets only (A1018); `python -m benchmark.fixtures.vellum <suite dir>` writes the manifest that marks them "not on Fineract".

Tests: `cd services/core && go test ./adapters/fineract/read/`.


Tests: `cd services/core && go test ./adapters/fineract/read/`.

## The original write of a failed attempt (A1342)

The ledger entry's four optional members (`OriginalKey`, `OriginalCorrelation`, `OriginalCapability`, `OriginalTarget`) are left empty here. Fineract holds a posting or it holds nothing: it has no row for a failed attempt, so no entry this adapter reads is the original of one, and it holds no field for the correlation or the capability. No value is invented; a remedy that needs one fails closed.

## The finality of a failed attempt (A1353)

The ledger entry's `Finality` is left empty here. Fineract states no finality for a failed attempt (it holds no row for one), so the core reads the empty value as `UNDECLARED`, and a remedy of a Fineract-held attempt escalates; it is never read as irrevocable.
