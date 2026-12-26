package portread_test

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// movingTarget changes as soon as its facts have been read: its version is v1 before the first read and v2 after it.
type movingTarget struct{ facts *gSource }

func (m movingTarget) VersionToken(context.Context, sourceread.Scope, sourceread.Target, string) (string, error) {
	if len(m.facts.reqs) == 0 {
		return "v1", nil
	}
	return "v2", nil
}

// INV-17, REQ-EXE-004: the target changes while it is read. The item must never carry a version newer than its facts: the revalidation before the spend compares versions only, so a newer token would
// let a grant decided on the old facts pass. An older token makes that grant stale, which is safe.
func TestATargetThatChangesDuringTheReadNeverGivesANewerVersionThanItsFacts(t *testing.T) {
	src, rec := &gSource{}, &recorder{}
	r := generic(src, rec)
	r.Versions = movingTarget{src}
	if err := gRead(t, r); err != nil {
		t.Fatal(err)
	}
	payload, _ := rec.got[0].Payload.(map[string]any)
	if payload["version_token"] != "v1" || payload["complete"] != true {
		t.Errorf("version_token %v complete %v, want v1 (the version the facts are at least as new as) and true", payload["version_token"], payload["complete"])
	}
}
