package main

// A1260: the Temporal client's identity is a fixed name, never the SDK's default of the process id and the host name, which the core's log prints on every worker line and which can hold a
// digit run the leak scan refuses.

import (
	"regexp"
	"testing"
)

func TestTheTemporalClientCarriesAFixedIdentityWithNoDigitRun(t *testing.T) {
	o := temporalOptions(&WorkerConfig{Address: "temporal:7233", Namespace: "default"}, nil)
	if o.Identity == "" || regexp.MustCompile(`[0-9]{5,}|@`).MatchString(o.Identity) {
		t.Errorf("identity %q; want a fixed name with no host, no process id and no long digit run", o.Identity)
	}
}
