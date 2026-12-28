package main

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

var errNoFailoverRecorder = errors.New("the Interpreter has no recorder for provider failovers: they would be lost with no error (REQ-INT-002)")

// composedInterpreter is the one way the composition makes an Interpreter. The Interpreter itself allows no failover recorder and then drops the failovers of a turn silently, which is how PUS-04 was
// built, tested and off in the real core; here a missing one stops the start of the core instead.
func composedInterpreter(c interpreter.Config) (*interpreter.Interpreter, error) {
	if isNilValue(c.Failovers) {
		return nil, errNoFailoverRecorder
	}
	return interpreter.New(c)
}
