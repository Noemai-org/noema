// Package modesource is the production Sources of the mode store (TRU-22, P1; REQ-TRU-017, REQ-SEC-004, REQ-EXE-010; INV-12, INV-34; SoT v1.18 §39, D-25): the three things a mode change rests on that the
// operator supplies none of.
//
//   - Caps: the pack's, the connector qualification tier's and Trust policy's. The rules are modegate.PackCaps's (one place states them); the qualification is read through the control plane's own login and one
//     function of the database (migration 0083).
//   - Governed: the committed capability evidence record of the capability (the data in an Evidence), with the pack version, the connector and the qualified tier it runs under now. The records are plain data,
//     committed in the repository and read once at start, strictly; the runtime never writes one. The default is no record at all, so GOVERNED on a real tenant is refused until one is committed or a Founder
//     waiver is recorded in it.
//   - SyntheticTenant: whether the tenant was provisioned as synthetic (the table tenant_class, migration 0083, which only the migrating role writes). A tenant with no row is real.
//
// An error from any source is a fault: the store writes nothing (fail closed).
package modesource
