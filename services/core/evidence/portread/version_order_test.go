package portread_test

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
)

type movingVersion struct{ now *string }

func (v movingVersion) VersionToken(context.Context, adapters.Scope, string) (string, error) {
	return *v.now, nil
}

// INV-17, REQ-EXE-004: the target changes while it is read. The item must never carry a version newer than its facts: the revalidation before the spend compares versions only, so a newer token would
// let a grant decided on the old facts pass. An older token makes that grant stale, which is safe.
func TestATargetThatChangesDuringTheReadNeverGivesANewerVersionThanItsFacts(t *testing.T) {
	version, p, rec := "v1", healthy(), &recorder{}
	inner := p.ledger
	p.ledger = func(ctx context.Context, s adapters.Scope, ref string) (adapters.LedgerRead, error) {
		out, err := inner(ctx, s, ref) // the facts of v1
		version = "v2"                 // the target changes as soon as they are read
		return out, err
	}
	r := reader(p, rec)
	r.Versions = movingVersion{&version}
	if _, err := run(t, r); err != nil {
		t.Fatal(err)
	}
	payload, _ := rec.got[0].Payload.(map[string]any)
	if payload["version_token"] != "v1" || payload["complete"] != true {
		t.Errorf("version_token %v complete %v, want v1 (the version the facts are at least as new as) and true", payload["version_token"], payload["complete"])
	}
}
