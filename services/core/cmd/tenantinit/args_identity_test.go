package main

// A810 (REQ-SEC-004, REQ-SEC-005; INV-12, INV-29): the identity whose public keys the command registers is chosen from a closed allowlist by one optional argument, never typed as a free
// string. Absent, it is core-trust, as before. The names are the short names of the identities that hold a signing key; an unknown name, an empty one and a second occurrence are usage
// refusals that repeat no value.

import "testing"

var allowlist = map[string]string{
	"admin": "admin", "evidence": "core-evidence", "execution": "core-execution", "outcome": "core-outcome", "edge": "core-edge", "workflows": "core-workflows", "explainer": "core-explainer",
}

func TestTheIdentityArgumentNamesOneIdentityOfTheAllowlist(t *testing.T) {
	w := newWorld(t)
	for short, want := range allowlist {
		s, ok := parseArgs(append(w.args("1"), "--identity", short))
		if !ok || s.identity != want {
			t.Errorf("--identity %s: ok %v, identity %q; want %q", short, ok, s.identity, want)
		}
	}
	if s, ok := parseArgs(w.args("1")); !ok || s.identity != "core-trust" {
		t.Errorf("no --identity: ok %v, identity %q; want core-trust", ok, s.identity)
	}
	if s, ok := parseArgs(append(w.args("1"), "--identity=explainer")); !ok || s.identity != "core-explainer" {
		t.Errorf("the equals form: ok %v, identity %q", ok, s.identity)
	}
}

func TestAnIdentityOutsideTheAllowlistIsAUsageRefusal(t *testing.T) {
	w := newWorld(t)
	for name, extra := range map[string][]string{
		"an unknown name":        {"--identity", "SECRET-NAME"},
		"a full identity":        {"--identity", "core-evidence"},
		"core-trust by name":     {"--identity", "trust"},
		"a model identity":       {"--identity", "model-service"},
		"a mock identity":        {"--identity", "mock-ledger"},
		"the benchmark identity": {"--identity", "benchmark-runner"},
		"an empty name":          {"--identity", ""},
		"upper case":             {"--identity", "ADMIN"},
		"a second occurrence":    {"--identity", "admin", "--identity", "evidence"},
		"no value":               {"--identity"},
	} {
		if s, ok := parseArgs(append(w.args("1"), extra...)); ok {
			t.Errorf("%s: accepted as %q", name, s.identity)
		}
		r := w.run(append(w.args("1"), extra...)...)
		if r.code != exitUsage || r.err != usageLine+"\n" {
			t.Errorf("%s: code %d, stderr %q", name, r.code, r.err)
		}
		mustContainNone(t, "stderr", r.err, "SECRET")
	}
}
