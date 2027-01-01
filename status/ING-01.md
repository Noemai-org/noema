
## Session 2027-01-01 · ownCapability has a readiness name (BO2)
- Founder ruling 1 of 31 Dec 2026: no exempt list. `ownCapability` (the node's own write as Trust reads it, A2250) is now named by `/readyz` as "own capability" (`compose.go` `missing`), and `wire_readiness_test.go` no longer lists it as "not a component". `full()` sets it; the all-unbuilt expectation names it last.
- Red commit first: with `compose.go` unchanged, `TestReadinessIsGreenOnlyWhenNothingIsMissing` fails ("ownCapability removed: ready true"); seen locally, CI read is pending.
- Not run locally: the DB-backed tests of `cmd/core` (no pgsodium); CI is their evidence.
