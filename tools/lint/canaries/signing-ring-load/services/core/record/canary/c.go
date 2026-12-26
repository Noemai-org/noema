// Package canary is a canary: a service package outside cmd and execution/signing loads a ring of private signing keys itself (SEC-21-3).
package canary

import "github.com/Noemai-org/noema/services/core/execution/signing"

func Load() { signing.LoadRing() }
