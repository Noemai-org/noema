// Package canary is a canary: a service package takes the ring loader as a function value and calls it later (SEC-21-3, EL P2 on noema#1692).
package canary

import "github.com/Noemai-org/noema/services/core/execution/signing"

func Load() {
	f := signing.LoadRing
	f()
}
