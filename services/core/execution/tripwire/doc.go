// Package tripwire evaluates pack-declared tripwire rules against observed signals and says which brake scope to engage (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-03, AGENT-16).
// The rules, their signals and their thresholds are pack data. The package holds no rule and no threshold of its own, only the closed list of signals the core can observe (packrules.go), and it never clears a brake: only an operator does.
//
// The default of OD-P-153 (A1705, A1721, DEC-2026-12-22-rulings-a1717-a1723 §5): absent rules mean no auto-engage, the only silent outcome (no Set is built). A rule that is present but cannot be
// loaded, parsed or evaluated, or whose signal cannot be read from a verified session, refuses to load and an error event is recorded; it is never ignored. An engaged scope stays engaged until an
// operator clears it through the existing route (A799); this package has no way to clear. The chain-verification failure needs no rule and no threshold: the Record verifier halts the tenant
// unconditionally (A1529). A rule engages only the scope its signal justifies, never the whole tenant (A828, A1529).
package tripwire
