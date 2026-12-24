// Package main is a canary: non-test code holds a synthetic private-key ring (SEC-20).
package main

import "github.com/Noemai-org/noema/services/core/platform/sigverify/sigtest"

var _ sigtest.Ring

func main() {}
