package main

// The case Site of the Execution side (A707, A1037, A1045; REQ-EXE-003, REQ-EXE-006, REQ-STM-001; INV-03, INV-14, AGENT-16): the Dispatcher and the Revalidator, built from the two case
// settings by execution/casesource, which may import the client where cmd/core may not (A949).

import (
	"github.com/Noemai-org/noema/services/core/execution/casesource"
)

// completeCaseSeams fills the Dispatcher and the Revalidator seams that are still nil from the case settings. A seam that was given is kept, and with both given nothing is read. With no
// setting it changes nothing and names nothing (the Execution side's own gap text stays). With some it returns fixed text naming the missing ones, and builds no stand-in. A setting that
// cannot be applied is an error that names it (AGENT-13).
func completeCaseSeams(env Env, s writePathSeams) (writePathSeams, []string, error) {
	if s.Dispatcher != nil && s.Revalidator != nil {
		return s, nil, nil
	}
	site, missing, err := casesource.Build(env.Getenv)
	if err != nil {
		return s, nil, err
	}
	var gaps []string
	for _, n := range missing {
		gaps = append(gaps, "execution: "+n+" missing")
	}
	if site == nil {
		return s, gaps, nil
	}
	if s.Dispatcher == nil {
		d, err := site.Dispatcher()
		if err != nil {
			return s, nil, err
		}
		s.Dispatcher = d
	}
	if s.Revalidator == nil {
		r, err := site.Revalidator()
		if err != nil {
			return s, nil, err
		}
		s.Revalidator = r
	}
	return s, nil, nil
}
