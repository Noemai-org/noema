# services/core/platform/classname

Date: 2026-12-19 · Status: built, tested (slice A of DEBT-72); not yet read by the explanation code

## What this is for

The one neutral table of the four classification names renamed in enums.v3 (A1067), read both ways over the closed twelve (PERD §22.3). `Current(name)` returns the enums.v3 name for an old or a new spelling; `Old(name)` returns the enums.v1 name, the spelling a `context-snapshot.v1` document lists. Anything outside the twelve gives `"", false`, so the set stays closed.

Example (SYNTHETIC names are the contract's own): `Current` of the old name of the second pending state and of its new name both give `FINALITY_PENDING`; `Old("FINALITY_PENDING")` gives the old name.

## Tasks and requirements

- DEBT-72 slice A; rulings A1067, A1099, A1487, A1544. PERD REQ-CTX-004, REQ-STM-002. SoT INV-14, INV-21, AGENT-15.

## What is done

`classname.go`, `classname_test.go`. `trust/reconcile/legacy_names.go` reads it (`ParseClassification`, `StoredName`), with the same answers as before.

## What is not done

The explanation code (`explanation/factsource/rowreader`, `explanation/explanation.go`) does not import it yet (slice B, red first). Nothing writes `context-snapshot.v2` yet.

## Blockers and constraints

Imports the generated contract types and the standard library only; no pack identifier, no vertical term in code that is not a generated name. Remove an entry only when no merged contract, pack or stored value carries the old name.

## Tests

`go test ./platform/classname ./trust/reconcile` from `services/core`.
