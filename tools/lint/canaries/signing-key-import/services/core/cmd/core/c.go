// Package main is a canary: it loads Trust's private signing key outside package trust (SEC-20).
package main

import "github.com/Noemai-org/noema/services/core/trust/grants/trustkey"

func main() { trustkey.Load() }
