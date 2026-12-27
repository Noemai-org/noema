package proposalgateway

// BEN-39 P7 (A2101, AGENT-16, design v4.3 §19): the agent-edge limits are read from a settings document the deployment supplies, never from code. This stub refuses
// every document, so the tests of the loader fail until the loader is written.

import "io"

// LoadLimits reads one agent-edge limits document.
func LoadLimits(r io.Reader) (Limits, error) { return Limits{}, ErrLimitsNotSet }
