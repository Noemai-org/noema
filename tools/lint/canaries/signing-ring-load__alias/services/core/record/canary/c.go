// Package canary is a canary: a service package loads a ring of private signing keys through an import alias (SEC-21-3, EL P2 on noema#1692).
package canary

import s "github.com/Noemai-org/noema/services/core/execution/signing"

func Load() { s.LoadRing() }
