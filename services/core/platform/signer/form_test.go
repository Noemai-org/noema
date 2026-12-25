package signer_test

// SEC-24, A2130, A2016 (REQ-SEC-005, AGENT-15): which signing form a writer uses is decided by the signer that is ACTIVE, in one place. A managed signer takes the fixed-size digest form
// of every kind that has one; a signer with a configured message limit takes it when the full-form message would exceed the limit; any other signer keeps the full form of the version it
// always wrote. A signer that says nothing, and no signer at all, are the full form (the safe side: nothing changes where no managed signer is composed). SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/signer"
)

type plain struct{}

func (plain) KeyID() string                                { return "trust.ed25519.1" }
func (plain) Algorithm() string                            { return "ed25519" }
func (plain) Sign(context.Context, []byte) (string, error) { return "", nil }

type managedLike struct {
	plain
	backend string
}

func (m managedLike) Backend() string { return m.backend }

type limited struct {
	plain
	limit int
}

func (l limited) MessageLimit() int { return l.limit }

func TestTheFormFollowsTheActiveSigner(t *testing.T) {
	cases := []struct {
		name string
		s    signer.Signer
		size int
		want bool
	}{
		{"no signer", nil, 10, false},
		{"a key file signer, any size", plain{}, 1 << 20, false},
		{"a managed signer, a small message", managedLike{backend: "managed"}, 10, true},
		{"a managed signer, a huge message", managedLike{backend: "managed"}, 1 << 20, true},
		{"another backend name is not managed", managedLike{backend: "file"}, 10, false},
		{"a look-alike backend name is not managed", managedLike{backend: "Managed"}, 10, false},
		{"a limited signer, exactly at the limit", limited{limit: 4096}, 4096, false},
		{"a limited signer, one byte over", limited{limit: 4096}, 4097, true},
		{"a limited signer, far under", limited{limit: 4096}, 1, false},
		{"a limit of zero is no limit", limited{limit: 0}, 1 << 20, false},
		{"a negative limit is no limit", limited{limit: -1}, 1 << 20, false},
		{"a negative size is never over", limited{limit: 4096}, -1, false},
	}
	for _, c := range cases {
		if got := signer.DigestFormFor(c.s, c.size); got != c.want {
			t.Errorf("%s: DigestFormFor = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestOnlyAManagedSignerIsManaged(t *testing.T) {
	if !signer.IsManaged(managedLike{backend: "managed"}) || signer.IsManaged(plain{}) || signer.IsManaged(nil) || signer.IsManaged(limited{limit: 1}) {
		t.Fatal("IsManaged must be true for a signer that declares the managed backend and for nothing else")
	}
}

func TestAnyValueThatDeclaresTheManagedBackendReadsAsManaged(t *testing.T) {
	type receiptSignerLike struct{ managedLike }
	for name, c := range map[string]struct {
		v    any
		want bool
	}{
		"nil":                         {nil, false},
		"a value with no backend":     {struct{}{}, false},
		"a signer with the backend":   {managedLike{backend: "managed"}, true},
		"a port that is not a Signer": {receiptSignerLike{managedLike{backend: "managed"}}, true},
		"another backend":             {managedLike{backend: "file"}, false},
	} {
		if got := signer.HasManagedBackend(c.v); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
