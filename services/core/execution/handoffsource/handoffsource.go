// Package handoffsource builds the handoff connectors of a deployment from the kinds this build has (EXE-18; A1853, A1900; REQ-EXE-006; INV-14, AGENT-16). It is the builder cmd/core may not be: cmd/core
// imports no adapter (A949), so this package names the kinds' package and hands cmd/core a registry that holds none of their names. Nothing is dialled here. May import: adapters/handoffs,
// execution/handoffconn, platform/clock.
package handoffsource

import (
	"github.com/Noemai-org/noema/services/core/adapters/handoffs"
	"github.com/Noemai-org/noema/services/core/execution/handoffconn"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// Builders is every kind of handoff connector this build has, by the name a deployment's targets file gives it.
func Builders() map[string]handoffconn.Builder { return handoffs.Builders() }

// FromEnv is the registry of the targets file the setting names. An unset setting is an empty registry, through which nothing can be sent, and is named in missing.
func FromEnv(getenv func(string) string, clk clock.Clock) (r *handoffconn.Registry, missing []string, err error) {
	return handoffconn.Load(getenv, Builders(), clk)
}
