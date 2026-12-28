package main

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

// tiRecordReads is the Record's per-tenant read login: nothing is dialled, a tenant with none has none.
type tiRecordReads struct{}

type tiRecordTx struct{}

func (tiRecordTx) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, nil }

func (tiRecordReads) For(string) (reconstruct.TxBeginner, error) { return tiRecordTx{}, nil }

// REQ-TRU-009, REQ-RES-002, INV-16, INV-20 (STM-01, A788): with the Record's read login the wiring gives the Recorder its Record login and its sealed facts (the snapshots, the policy of the
// verified pack, and the step source over the T10 Reconciler and the freeze row); without it both stay named.
func TestTheRecorderIsGivenTheRecordLoginAndTheSealedFactsWhenTheRecordReadsAreGiven(t *testing.T) {
	has := func(w trustWired, text string) bool {
		for _, r := range w.Reasons["Recorder"] {
			if r == text {
				return true
			}
		}
		return false
	}
	in := twIn(t)
	keys := t.TempDir()
	writeKey(t, keys, "core-trust.ed25519.1.key", aSeed, 0o400) // the Record's signing key of Trust: the freeze row appends under it
	twEnv(&in, map[string]string{EnvTrustReconcileTimeout: "750", EnvTrustKeyDir: keys, EnvTrustKeyMaxActive: "2"})
	without, err := wireTrustInputs(in)
	if err != nil {
		t.Fatal(err)
	}
	if !has(without, needRecordLogin) || !has(without, needSealedFacts) {
		t.Fatalf("without the Record reads the reasons are %v; want the login and the facts named", without.Reasons["Recorder"])
	}
	in.RecordReads = tiRecordReads{}
	with, err := wireTrustInputs(in)
	if err != nil {
		t.Fatal(err)
	}
	if has(with, needRecordLogin) || has(with, needSealedFacts) {
		t.Errorf("with the Record reads the reasons are %v; want neither named", with.Reasons["Recorder"])
	}
	_ = time.Second
}
