# orchestrator/portadapters/modesource

Date: 2026-12-22 · Status: built (TRU-22, P1); not yet merged

The production `modestore.Sources` (REQ-TRU-017, REQ-SEC-004, REQ-EXE-010; INV-12, INV-34; SoT v1.18 §39, D-25): what a mode change rests on and the operator supplies none of.

- `Caps`: the pack's, the connector tier's and policy's, by the rules of `modegate.PackCaps` (`CapsWith`), the qualification read through the control plane's own login (`capability_mode_tier_t`, migration 0203).
- Whose pack: a tenant may be bound to several (A2116). The sources read which, with each manifest's hash, through the control plane's own login (`capability_mode_pack_set_t`, migration 0210), and answer from the one loaded pack of that set that declares the capability. None or two: `Governed.Declaring` says so and `Caps` gives the pack's cap as OFF; a bound pack that is not loaded is `SetUnread`. `modes.CheckDeclaring` refuses GOVERNED on each.
- `Governed`: the committed capability evidence record of the capability (an `Evidence`, loaded once by `LoadEvidence` from a directory of `<capability id>.json`, read strictly; a record that is wrong stops the load), with the pack version, the connector and the tier it runs under now. **The default is no record at all**, so `GOVERNED` on a real tenant is refused until one is committed or a Founder waiver is recorded in it. The runtime never writes a record.
- `SyntheticTenant`: the class of the tenant, from `tenant_class` (migration 0203), which only the migrating role writes (`deploy/compose/postgres/provision-tenants.sh`, `NOEMA_TENANT_CLASSES`). No row: real.
- `FromTrustPack`, `LoadPackFacts`, `LoadPacks` (the one pack, then those of the tenants' sets): the pack's registry and governed-write bindings, read once through the manifest; loading a pack writes nothing.

An error from any source is a fault: the store writes nothing.

Not done: the evidence records are not hash-pinned (the repository's commit is their integrity; a deployment mounts the directory read-only); there is no waiver route (A1792 (d), A1895), so a real tenant's only way to GOVERNED is the committed capability evidence record. `capability_mode_pack_count_t` (migration 0204) has no caller any more.

Tests: `cd services/core && go test ./orchestrator/portadapters/modesource` (real PostgreSQL; `psql` for the script test).
