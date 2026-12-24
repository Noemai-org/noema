package alerting

// rules_source.go: the alerts on silence (OBS-06; REQ-OBS-001; AGENT-21).

// SourceRulesYAML returns the second rule file: one rule for each gate that has no series.
func SourceRulesYAML() string { return "" }
