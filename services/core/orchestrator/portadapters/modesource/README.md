# orchestrator/portadapters/modesource

Date: 2026-12-22 · Status: built (TRU-22, P1); not yet merged

The production `modestore.Sources` (REQ-TRU-017, REQ-SEC-004, REQ-EXE-010; INV-12, INV-34; SoT v1.18 §39, D-25): what a mode change rests on and the operator supplies none of.

- `Caps`: the pack's, the connector tier's and policy's, by the rules of `modegate.PackCaps` (`CapsWith`), the qualification read through the control plane's own login (`capability_mode_tier_t`, migration 0083).
- `Governed`: the committed capability evidence record of the capability (an `Evidence`, loaded once by `LoadEvidence` from a directory of `<capability id>.json`, read strictly; a record that is wrong stops the load), with the pack version, the connector and the tier it runs under now. **The default is no record at all**, so `GOVERNED` on a real tenant is refused until one is committed or a Founder waiver is recorded in it. The runtime never writes a record.
- `SyntheticTenant`: the class of the tenant, from `tenant_class` (migration 0083), which only the migrating role writes (`deploy/compose/postgres/provision-tenants.sh`, `NOEMA_TENANT_CLASSES`). No row: real.
- `FromTrustPack`, `LoadPackFacts`: the pack's registry and governed-write bindings, read once through the manifest; loading a pack writes nothing.

An error from any source is a fault: the store writes nothing.

Not done: the evidence records are not hash-pinned (the repository's commit is their integrity; a deployment mounts the directory read-only); a Founder waiver is accepted for no real tenant (A1792 (d): it would be checked by form only, and this process cannot read the decision record in the `docs` repository), so a real tenant's only way to GOVERNED is the committed evidence record. `Governed` also carries `PacksBound` (migration 0084, `capability_mode_pack_count_t`), and a tenant bound to several packs is refused GOVERNED (A1792 (e)).

Tests: `cd services/core && go test ./orchestrator/portadapters/modesource` (real PostgreSQL; `psql` for the script test).
