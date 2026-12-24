package main

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

var errNoFailoverRecorder = errors.New("the Interpreter has no recorder for provider failovers: they would be lost with no error (REQ-INT-002)")

// composedInterpreter is the one way the composition makes an Interpreter.
func composedInterpreter(c interpreter.Config) (*interpreter.Interpreter, error) {
	return interpreter.New(c)
}
