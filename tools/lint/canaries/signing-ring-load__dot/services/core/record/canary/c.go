// Package canary is a canary: a service package dot-imports the signing package and calls the ring loader by its bare name (SEC-21-3, EL P2 on noema#1692).
package canary

import . "github.com/Noemai-org/noema/services/core/execution/signing"

func Load() { LoadRing() }
