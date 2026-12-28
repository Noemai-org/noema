// Package modes is the mode data model of a capability and the rules that guard it (TRU-21, P1; REQ-TRU-017; SoT v1.18 §39 "Operating modes", PLAT-FR-18, BD-17, INV-12, INV-17; AGENT-16).
//
// A capability's mode is two fields, `read_enabled` and `write_mode` in {OFF, SHADOW, ASSISTED, GOVERNED}, held as versioned data per (tenant, capability, segment) with an optional time window.
// The five operator states OFF, READ, SHADOW, ASSISTED and GOVERNED are views of those two fields (Mode). A capability with no setting is inactive: nothing here defaults a mode, a cap or a
// window, and loading a pack never creates a setting.
//
// The package is pure. It reads no clock (the caller passes now), no database and no pack word, and it holds no number: every cap is an input, every evidence value is Founder data read from a
// committed record, and the one threshold an operator's login must meet, its freshness, is decided where the token is verified (docs/design/operator-role.md), which hands Decide only the assurance.
//
//   - Effective: the mode in force is the minimum of the request and the pack, connector qualification tier and Trust policy caps. An absent cap is OFF.
//   - Decide: the one authenticated operator action. It refuses a change without the operator's own permission, a stale or forged version (a raise), a raise without STEP_UP assurance or while the
//     kill switch is on, a segment nobody can enforce yet, and GOVERNED on a real tenant without a committed evidence record (CheckGoverned; no waiver path, A1792 (d)), GOVERNED for a capability that not exactly
//     one pack of the tenant's set declares (CheckDeclaring; A2116), and any ASSISTED setting until nobody can approve their own action (A2126). A refusal returns no
//     setting, so the prior setting stays the one in force: nothing ever falls to a lower mode by itself. A strict lowering is always accepted.
//   - AuthorizeStep and RevalidateDispatch: what Trust asks before it issues a grant and what Execution asks before it spends one. The grant is bound to the config version; a later version, a
//     missing setting or a closed window refuses dispatch (fail closed).
//
// May import: the standard library and internal/contracts. Must never: import trust/recorder, execution or outcome, read a clock, hold a threshold, name an industry or a pack, or read the
// oracle (INV-22).
package modes
