# trust/packset

Resolves the set of verified packs a tenant is bound to (TRU-19, N16, slice 1; 5 Dec 2026).

**Implements.** REQ-TRU-016 (with REQ-TRU-013). SoT: INV-14, INV-16, INV-30. Bindings come from `tenant_pack_set` (migration 0054).

| Function | What it does |
|---|---|
| `Resolve([]Binding, []Verified) (Set, error)` | Returns the set or no set. `ErrEmpty`: no binding, no default. `ErrMalformed`: a ref (`<vertical>@<version>`), a manifest hash (`sha256:` and 64 lower-case hex) or a risk signal outside its form. `ErrAmbiguous`: one vertical bound twice (the same ref twice, or two versions). `ErrUnverified`: a binding with no verified pack of that ref and hash, or a ref verified twice. A verified pack that is not bound is not in the set. |
| `Set.Refs()`, `Set.Loaded()` | The refs, and the ref and manifest hash of each pack, sorted: the pairs a `PACK_LOADED` event names. |
| `Set.Member(ref, name)` | A copy of a pack's member, read only through the exact pack_ref. The same name in two packs gives each its own bytes; no ref gives another pack's; there is no search across packs. |
| `Set.RiskSignals()` | The union of the packs' risk signal names, sorted, each once: the packs of a tenant share them. |

**Example.** Bindings `va@1` and `vb@2`, both verified: `Refs()` is `[va@1 vb@2]`; `Member("vb@2", "mapping")` is absent even when `va@1` has a `mapping`.

The package reads no clock, file, environment, database or network, and names no industry (its test reads its own source). The verticals in the tests are the synthetic `va` and `vb`.

**Not built (open).** The composition that reads the bindings, loads each pack with `platform/packload` and builds `Verified` (EL); appending `PACK_LOADED` for each pack of `Loaded()`; the cross-pack evidence case (a contact change recorded by one pack read by another's profile), which needs a second pack that is not in the repository.

**Loaded by (slice 2, 10 Dec 2026).** `cmd/core/compose_packset_load.go` is the per-ref loader (`dirPackLoader`, `packSetLoader`): it loads `<NOEMA_PACK_SET_ROOT>/<pack_ref>` through `platform/packload`, which now returns the SHA-256 of the manifest it read (`Pack.ManifestSHA256`), and builds `Verified`; `Resolve` checks that hash against the binding. A ref that is not a plain `<vertical>@<version>` is refused before a path is formed. `NOEMA_PACK_SET_ROOT` is the one new setting and has no default. Risk signals are not yet named by any pack member, so `Verified.RiskSignals` is empty. The `PACK_LOADED` appender (`packSetRecorder`) is still open.

**Built and recorded (A1141, 10 Dec 2026).** `cmd/core/compose_packset_wire.go` builds the set of each tenant that has bindings: `tenantPackBindings` reads them as the tenant's own Trust login, `dirPackLoader` loads each pack, `composePackSet` resolves the set, and `packLoadedRecorder` appends `PACK_LOADED` (written by and actor `core-trust`, object `pack_<name>_v<version>`, payload `pack_ref` and `manifest_sha256`) in the tenant's own transaction before the set is returned. `wireTrustInputs` runs it only when `NOEMA_PACK_SET_ROOT` is given, and then needs the Trust signing settings and `NOEMA_TRUST_DB_TIMEOUT_MS`; a tenant with no binding has no set. The consumers (trust, evidence, write path) still take the one pack: routing a capability to the pack that owns it is the next slice. The payload members are an Interim default (OD-P entry), not a contract.

**Tests.** `go test ./trust/packset` from `services/core/`. The database side: `go test -run 'TestTwoPacksBind|TestNoRuntimeLoginWrites|TestBindingsAre' ./platform/db`.
