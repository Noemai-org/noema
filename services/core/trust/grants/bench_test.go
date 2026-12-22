package grants_test

// SEC-20 (PERD §47 budgets are targets, no threshold is changed): the cost of issuing a grant and of verifying one, Ed25519 now. The same two benchmarks ran on the HMAC build (the
// numbers are in status/SEC-20.md). `cd services/core && go test -run '^$' -bench . -benchmem ./trust/grants`. SYNTHETIC keys.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func BenchmarkIssueGrant(b *testing.B) {
	t := &testing.T{}
	k := keys(t)
	i := issuer(t, k)
	d, s := decision(t, decide.Allow), step()
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		if _, err := i.Issue(d, s); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkVerifyGrant(b *testing.B) {
	t := &testing.T{}
	k := keys(t)
	g, err := issuer(t, k).Issue(decision(t, decide.Allow), step())
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		if err := k.Verify(g); err != nil {
			b.Fatal(err)
		}
	}
}
