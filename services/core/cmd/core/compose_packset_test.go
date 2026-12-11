package main

// TRU-19 composition (REQ-TRU-016, REQ-AUD-001; INV-14, INV-16, INV-12; SYNTHETIC): the core reads a tenant's bound packs, loads each through its manifest, resolves the set and records
// PACK_LOADED for each pack before the set is used. An unverified pack fails the whole load and records nothing.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const (
	packHashX = "sha256:" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	packHashY = "sha256:" + "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type fakePackBindings struct {
	byTenant map[string][]packset.Binding
	asked    []string
	err      error
}

func (f *fakePackBindings) Bindings(_ context.Context, tenantID string) ([]packset.Binding, error) {
	f.asked = append(f.asked, tenantID)
	return f.byTenant[tenantID], f.err
}

type fakePackLoader struct {
	packs map[string]packset.Verified
	err   map[string]error
}

func (f fakePackLoader) Load(ref string) (packset.Verified, error) {
	if e := f.err[ref]; e != nil {
		return packset.Verified{}, e
	}
	return f.packs[ref], nil
}

type fakePackRecorder struct {
	got []packset.Loaded
	err error
}

func (f *fakePackRecorder) PackLoaded(_ context.Context, _ string, l packset.Loaded) error {
	if f.err != nil {
		return f.err
	}
	f.got = append(f.got, l)
	return nil
}

func twoPacks() (*fakePackBindings, fakePackLoader) {
	b := &fakePackBindings{byTenant: map[string][]packset.Binding{
		"ten_aa": {{Ref: "x_vert@1", ManifestSHA256: packHashX}, {Ref: "y_vert@1", ManifestSHA256: packHashY}},
		"ten_bb": {{Ref: "x_vert@1", ManifestSHA256: packHashX}},
	}}
	l := fakePackLoader{packs: map[string]packset.Verified{
		"x_vert@1": {Ref: "x_vert@1", ManifestSHA256: packHashX, Members: map[string][]byte{"pack": []byte("x")}, RiskSignals: []string{"signal_one"}},
		"y_vert@1": {Ref: "y_vert@1", ManifestSHA256: packHashY, Members: map[string][]byte{"pack": []byte("y")}, RiskSignals: []string{"signal_two"}},
	}}
	return b, l
}

func TestTwoPacksRunInOneTenantAndEachRecordsPackLoaded(t *testing.T) { // REQ-TRU-016, REQ-AUD-001
	b, l := twoPacks()
	r := &fakePackRecorder{}
	set, err := composePackSet(context.Background(), "ten_aa", b, l, r)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(set.Refs(), []string{"x_vert@1", "y_vert@1"}) {
		t.Fatalf("refs %v", set.Refs())
	}
	if !reflect.DeepEqual(r.got, []packset.Loaded{{Ref: "x_vert@1", ManifestSHA256: packHashX}, {Ref: "y_vert@1", ManifestSHA256: packHashY}}) {
		t.Fatalf("PACK_LOADED %+v", r.got)
	}
	if got, ok := set.Member("y_vert@1", "pack"); !ok || string(got) != "y" {
		t.Fatalf("member %q %v", got, ok)
	}
}

func TestAnotherTenantsBindingsAreNeverUsed(t *testing.T) { // REQ-SEC-004, INV-12
	b, l := twoPacks()
	set, err := composePackSet(context.Background(), "ten_bb", b, l, &fakePackRecorder{})
	if err != nil || !reflect.DeepEqual(set.Refs(), []string{"x_vert@1"}) {
		t.Fatalf("%v %v", set.Refs(), err)
	}
	if !reflect.DeepEqual(b.asked, []string{"ten_bb"}) {
		t.Fatalf("bindings read for %v", b.asked)
	}
}

func TestAnUnverifiedPackFailsTheWholeLoadAndRecordsNothing(t *testing.T) { // INV-16
	b, l := twoPacks()
	l.err = map[string]error{"y_vert@1": errors.New("manifest does not verify")}
	r := &fakePackRecorder{}
	if _, err := composePackSet(context.Background(), "ten_aa", b, l, r); err == nil {
		t.Fatal("a set with an unverified pack was composed")
	}
	if len(r.got) != 0 {
		t.Fatalf("PACK_LOADED recorded for %+v", r.got)
	}
}

func TestAPackWhoseHashIsNotTheBoundOneFailsTheLoad(t *testing.T) { // INV-16
	b, l := twoPacks()
	v := l.packs["x_vert@1"]
	v.ManifestSHA256 = packHashY
	l.packs["x_vert@1"] = v
	if _, err := composePackSet(context.Background(), "ten_aa", b, l, &fakePackRecorder{}); err == nil {
		t.Fatal("a hash mismatch was composed")
	}
}

func TestATenantWithNoBindingHasNoSet(t *testing.T) { // REQ-TRU-016: no default set
	b, l := twoPacks()
	if _, err := composePackSet(context.Background(), "ten_cc", b, l, &fakePackRecorder{}); err == nil {
		t.Fatal("a tenant with no binding got a set")
	}
}

func TestTheSetIsNotUsedWhenThePackLoadedEventCannotBeRecorded(t *testing.T) { // EC-E16: the Record comes first
	b, l := twoPacks()
	if _, err := composePackSet(context.Background(), "ten_aa", b, l, &fakePackRecorder{err: errors.New("record down")}); err == nil {
		t.Fatal("the set was used with the Record down")
	}
	if _, err := composePackSet(context.Background(), "ten_aa", &fakePackBindings{err: errors.New("db down")}, l, &fakePackRecorder{}); err == nil {
		t.Fatal("the set was composed with the bindings unreadable")
	}
}
