package gwsyn_test

// SYNTHETIC. EVD-07, A1117: the gwsyn read source behind the core's SourceReader port, so that the core reads gwsyn evidence without knowing the target's shapes.
// REQ-CTX-001, REQ-ENV-009; INV-11, INV-12, INV-19, INV-37, AGENT-10, AGENT-25.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/gwsyn"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

var (
	entryTarget  = sourceread.Target{Source: "gwsyn.src.entry_system", ResourceKind: "gwsyn.entry"}
	holdTarget   = sourceread.Target{Source: "gwsyn.src.hold_system", ResourceKind: "gwsyn.entry"}
	recordTarget = sourceread.Target{Source: "gwsyn.src.record_system", ResourceKind: "gwsyn.record"}
	owner        = sourceread.Scope{TenantID: tenant, PrincipalID: "usr_synthetic_owner"}
)

func targets() map[sourceread.Target]string {
	return map[sourceread.Target]string{entryTarget: "entry", holdTarget: "hold", recordTarget: "record"}
}

func owned(_ context.Context, s sourceread.Scope, _ string) (bool, error) {
	return s.PrincipalID == owner.PrincipalID, nil
}

func newSource(t *testing.T, w *world, owns gwsyn.Owns) sourceread.SourceReader {
	t.Helper()
	s, err := gwsyn.NewSource(tenant, w.c, targets(), owns)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func failure(t *testing.T, err error) sourceread.ReadFailure {
	t.Helper()
	var re *sourceread.ReadError
	if !errors.As(err, &re) {
		t.Fatalf("not a read error: %v", err)
	}
	return re.Failure
}

func TestAReadOfAnEntryIsALabelledHashedAnswer(t *testing.T) {
	w := newWorld(t)
	got, err := newSource(t, w, owned).Read(context.Background(), owner, entryTarget, "gwsyn.entry:E1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Unavailable || got.Malformed || !got.Determinate || !got.Complete || got.Empty || got.Payload["status"] != "FAILED" || len(got.Rows) != 1 || got.EffectiveAt.IsZero() {
		t.Fatalf("%+v", got)
	}
	if err := got.Provenance.Validate(); err != nil || got.Provenance.DataSource != entryTarget.Source {
		t.Fatalf("%+v %v", got.Provenance, err)
	}
}

func TestAPendingEntryIsNotDeterminate(t *testing.T) {
	w := newWorld(t)
	w.ledger.facts["status"] = "PENDING"
	got, err := newSource(t, w, owned).Read(context.Background(), owner, entryTarget, "gwsyn.entry:E1")
	if err != nil || got.Determinate || got.Payload["status"] != "PENDING" {
		t.Fatalf("%+v %v", got, err)
	}
}

// INV-19: no hold is an empty, complete list, never a determinate fact about a hold.
func TestNoHoldIsAnEmptyAnswerAndNotAFact(t *testing.T) {
	w := newWorld(t)
	got, err := newSource(t, w, owned).Read(context.Background(), owner, holdTarget, "gwsyn.entry:E1")
	if err != nil || !got.Empty || !got.Complete || got.Determinate || got.Payload != nil || len(got.Rows) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestAStateTheBindingDoesNotKnowIsMalformedAndStillHashed(t *testing.T) {
	w := newWorld(t)
	w.records.facts["contact_updated"] = "SOMETHING_NEW"
	got, err := newSource(t, w, owned).Read(context.Background(), owner, recordTarget, "gwsyn.record:R1")
	if err != nil || !got.Malformed || got.Determinate || got.Payload != nil || got.Provenance.Validate() != nil {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestAReadOutsideTheSessionsScopeNeverReachesTheTarget(t *testing.T) {
	other := sourceread.Scope{TenantID: tenant, PrincipalID: "usr_synthetic_other"}
	for name, c := range map[string]struct {
		scope  sourceread.Scope
		target sourceread.Target
		ref    string
		want   sourceread.ReadFailure
	}{
		"another principal's subject": {other, entryTarget, "gwsyn.entry:E1", sourceread.ReadNotFound},
		"another tenant":              {sourceread.Scope{TenantID: "ten_synthetic02", PrincipalID: owner.PrincipalID}, entryTarget, "gwsyn.entry:E1", sourceread.ReadUnauthorized},
		"no principal":                {sourceread.Scope{TenantID: tenant}, entryTarget, "gwsyn.entry:E1", sourceread.ReadInvalid},
		"a target it does not have":   {owner, sourceread.Target{Source: "gwsyn.src.other", ResourceKind: "gwsyn.entry"}, "gwsyn.entry:E1", sourceread.ReadInvalid},
		"a subject of another kind":   {owner, entryTarget, "gwsyn.record:R1", sourceread.ReadInvalid},
		"no subject id":               {owner, entryTarget, "gwsyn.entry:", sourceread.ReadInvalid},
	} {
		w := newWorld(t)
		_, err := newSource(t, w, owned).Read(context.Background(), c.scope, c.target, c.ref)
		if f := failure(t, err); f != c.want {
			t.Errorf("%s: %s, want %s", name, f, c.want)
		}
		if n := len(w.ledger.auth) + len(w.records.auth); n != 0 {
			t.Errorf("%s: the target was called %d times", name, n)
		}
	}
}

func TestAFailureIsUnavailableAndNeverAnEmptyAnswer(t *testing.T) {
	w := newWorld(t)
	w.ledger.status = 500
	_, err := newSource(t, w, owned).Read(context.Background(), owner, entryTarget, "gwsyn.entry:E1")
	if f := failure(t, err); f != sourceread.ReadUnavailable {
		t.Fatal(f)
	}
	broken := func(context.Context, sourceread.Scope, string) (bool, error) {
		return false, errors.New("the ownership read is down")
	}
	_, err = newSource(t, newWorld(t), broken).Read(context.Background(), owner, entryTarget, "gwsyn.entry:E1")
	if f := failure(t, err); f != sourceread.ReadUnavailable {
		t.Fatal(f)
	}
}

func TestASourceWithNoOwnershipCheckOrAWrongTargetIsNotBuilt(t *testing.T) {
	w := newWorld(t)
	if _, err := gwsyn.NewSource(tenant, w.c, targets(), nil); err == nil {
		t.Error("no ownership check")
	}
	for name, m := range map[string]map[sourceread.Target]string{
		"no target":                 nil,
		"an unknown entity":         {entryTarget: "thing"},
		"an entity of another kind": {recordTarget: "entry"},
		"a target with no source":   {{ResourceKind: "gwsyn.entry"}: "entry"},
	} {
		if _, err := gwsyn.NewSource(tenant, w.c, m, owned); err == nil {
			t.Error(name)
		}
	}
}
