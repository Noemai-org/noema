// Package tripwire evaluates pack-declared tripwire rules against observed signals and says which brake scope to engage (EXE-13; REQ-EXE-008, REQ-OPS-002; INV-03, AGENT-16).
// The rules, their signals and their thresholds are pack data. The package holds no rule and no threshold of its own, only the closed list of signals the core can observe (packrules.go), and it never clears a brake: only an operator does.
package tripwire
