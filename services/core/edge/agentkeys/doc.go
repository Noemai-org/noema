// Package agentkeys holds what the core's edge trusts about third-party agents (BEN-39, Mode 2; A1490, OD-P-228 as decided by A1507, A1508, A1515,
// A1518, A1556): the Founder-owned settings of the agent routes, and each tenant's file-mounted list of agent keys and the one-link delegations bound to
// them.
//
// A list is read whole or not at all. A file that is missing, unreadable, larger than its cap (read through a limit, never stat), not JSON, not
// agent-key-list.v1, or that breaks a rule JSON Schema cannot state (unique ids, a delegation naming a key in the same file, a usable P-256 key, the
// counts, the tenant) is INVALID with one reason of the contract's AgentKeyListInvalidReason, and nothing of it is used. A refusal never carries the
// document, a path, a line or an offset (AGENT-13; OD-P-228 point 5).
//
// The KeySource interface is the key-verifier seam of A1490: the edge asks it for a tenant's current list and checks the request against that list.
// The POC implementation in this package reads each tenant's file once at start (BEN-39 P2). The synchronous reload of OD-P-228 (digest compare on
// every check, atomic swap, a monotonic generation, the transition event) is BEN-39 P4, behind the same interface.
//
// No value of A1518 is in this package: every bound comes from the settings document, and there is no default (AGENT-16).
package agentkeys
