package main

import (
	"testing"
)

// A1022 (STM-01; INV-12, INV-29): the Trust signing ring and the evidence login are reached through accessors only; a tenant that has no login has none, and no part is built twice.
func TestTheTrustSignerIsExposedOnlyWhenTheWiringBuiltIt(t *testing.T) {
	in := twIn(t)
	keys := t.TempDir()
	writeKey(t, keys, "core-trust.ed25519.1.key", aSeed, 0o400)
	twEnv(&in, map[string]string{EnvTrustReconcileTimeout: "750", EnvTrustKeyDir: keys, EnvTrustKeyMaxActive: "2"})
	in.RecordReads = tiRecordReads{}
	with, err := wireTrustInputs(in)
	if err != nil {
		t.Fatal(err)
	}
	if with.TrustSigner() == nil {
		t.Error("the signer is nil with the Record reads and the key; want the ring the freeze row signs under")
	}
	in.RecordReads = nil
	without, err := wireTrustInputs(in)
	if err != nil {
		t.Fatal(err)
	}
	if without.TrustSigner() != nil {
		t.Error("the signer is exposed without the Record reads; want nil")
	}
}

func TestTheEvidenceLoginIsExposedPerTenantAndOnlyForThatTenant(t *testing.T) {
	rec, err := evBuild(t, evSettings(t))
	if err != nil || rec == nil {
		t.Fatalf("recorder %v, err %v", rec, err)
	}
	per, ok := rec.(tenantInjectionRecorder)
	if !ok {
		t.Fatalf("the recorder is %T; want the per-tenant recorder", rec)
	}
	if p, ok := per.Login("ten_aa"); !ok || p == nil {
		t.Error("the tenant's own login is not exposed")
	}
	if p, ok := per.Login("ten_zz"); ok || p != nil {
		t.Error("a tenant with no login got one (INV-12)")
	}
}
