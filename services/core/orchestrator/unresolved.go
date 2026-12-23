package orchestrator

import "errors"

// ErrNoTarget is what the Evidence port answers for an intent that names no resolved target: it read nothing (INV-06, INV-19).
var ErrNoTarget = errors.New("orchestrator: the intent names no resolved target, so no evidence was read")
