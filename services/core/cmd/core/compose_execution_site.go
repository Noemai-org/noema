package main

// The case Site of the Execution side (A707, A1037, A1045; REQ-EXE-003, REQ-EXE-006, REQ-STM-001; INV-03, INV-14, AGENT-16): the Dispatcher and the Revalidator, built from the two case
// settings by execution/casesource, which may import the client where cmd/core may not (A949).

import "errors"

// completeCaseSeams fills the Dispatcher and the Revalidator seams from the case settings.
func completeCaseSeams(env Env, s writePathSeams) (writePathSeams, []string, error) {
	return s, nil, errors.New("cmd/core: the case site is not built")
}
