package main

// A1046, A1047 (REQ-VER-001, REQ-VER-002, REQ-OUT-001, REQ-STM-001; INV-04, INV-12, INV-14, AGENT-13, AGENT-16, AGENT-21): the composition builds the Outcome verifier end to end from required
// settings, with no default for any number: Outcome's own verdict ring, the receipt public keys from the Execution ring, the pack's outcome definitions and bindings, one reader of the case
// system and one verifier for each tenant on that tenant's own outcome login. A part that is missing is a named gap with fixed text and builds no stand-in. Identifiers, keys and values are SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	verifierport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/verifier"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/outcome/request"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// vEnv is an environment with the case settings, the verifier settings and what the test overrides. The outcome key directory holds one SYNTHETIC core-outcome key.
func vEnv(t *testing.T, over map[string]string) Env {
	t.Helper()
	dir := outcomeKeyDir(t)
	tok := filepath.Join(t.TempDir(), "case.token")
	if err := os.WriteFile(tok, []byte("synthetic-runtime-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	m := map[string]string{
		"NOEMA_CASE_URL": "http://case.invalid:8080", "NOEMA_CASE_READ_TOKEN_FILE": tok,
		EnvExplainerCaseCapability: firstPackID("cap.create_escalation_case"), EnvVerifierRecordCapability: firstPackID("cap.record_investigation_evidence"), EnvOutcomeKeyDir: dir, EnvOutcomeKeyMaxActive: "2", EnvOutcomeReadBackoffs: "100,200", EnvOutcomeReadMaxPages: "5", EnvOutcomeRollbackTimeout: "5000", EnvOutcomeVerifyTimeout: "30000",
	}
	for k, v := range over {
		if v == "" {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	return Env{Getenv: func(n string) string { return m[n] }, ReadFile: os.ReadFile, ReadDir: os.ReadDir}
}

// outcomeKeyDir writes one SYNTHETIC key of the identity core-outcome as the deploy step does (mode 0400, 64 lower-case hex characters).
func outcomeKeyDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	sum := sha256.Sum256([]byte("SYNTHETIC core-outcome " + t.Name()))
	if err := os.WriteFile(filepath.Join(dir, "core-outcome.ed25519.1.key"), []byte(hex.EncodeToString(sum[:])+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	return dir
}

func vIn(t *testing.T, tenants ...string) verifierIn {
	t.Helper()
	_, parts := sideParts(t, tenants...)
	clk := clock.NewManual(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC))
	return verifierIn{Parts: parts, Clock: clk, IDs: ids.New(clk, nil), Pack: wpPack(t)}
}

// With none of the six settings nothing is built and nothing new is named: the Execution side's own "verifier not built" stays.
func TestNoVerifierSettingsBuildNothingAndNameNothingNew(t *testing.T) {
	e := vEnv(t, nil)
	for _, n := range verifierSettings {
		e = vOver(e, n, "")
	}
	s, gaps, err := completeVerifierSeam(e, vIn(t, "ten_aa"), writePathSeams{})
	if err != nil || len(gaps) != 0 || s.Verifier != nil {
		t.Fatalf("verifier %v, gaps %v, err %v; want nothing", s.Verifier, gaps, err)
	}
}

func vOver(e Env, name, value string) Env {
	base := e.Getenv
	e.Getenv = func(n string) string {
		if n == name {
			return value
		}
		return base(n)
	}
	return e
}

// AGENT-16: some of the settings give the names of the missing ones, in a fixed order, with fixed text and no value, and build nothing.
func TestSomeVerifierSettingsNameTheMissingOnesInFixedText(t *testing.T) {
	e := vOver(vOver(vEnv(t, nil), EnvOutcomeReadMaxPages, ""), EnvOutcomeVerifyTimeout, "")
	s, gaps, err := completeVerifierSeam(e, vIn(t, "ten_aa"), writePathSeams{})
	want := "execution: " + EnvOutcomeReadMaxPages + " missing|execution: " + EnvOutcomeVerifyTimeout + " missing"
	if err != nil || strings.Join(gaps, "|") != want || s.Verifier != nil {
		t.Fatalf("verifier %v, gaps %q, err %v; want only %q", s.Verifier, strings.Join(gaps, "|"), err, want)
	}
}

// The case settings are the reader's: with the verifier's settings given and the case's absent, the two case names are the gap.
func TestWithoutTheCaseSettingsTheVerifierNamesThem(t *testing.T) {
	e := vOver(vOver(vEnv(t, nil), "NOEMA_CASE_URL", ""), "NOEMA_CASE_READ_TOKEN_FILE", "")
	s, gaps, err := completeVerifierSeam(e, vIn(t, "ten_aa"), writePathSeams{})
	want := "execution: NOEMA_CASE_URL missing|execution: NOEMA_CASE_READ_TOKEN_FILE missing"
	if err != nil || strings.Join(gaps, "|") != want || s.Verifier != nil {
		t.Fatalf("verifier %v, gaps %q, err %v; want %q", s.Verifier, strings.Join(gaps, "|"), err, want)
	}
}

// With every setting the seam is the port of the Outcome verifier, one verifier for each tenant, and the write path no longer names the verifier.
func TestEverySettingBuildsTheVerifierPortAndTheWritePathStopsNamingIt(t *testing.T) {
	in := wpEnv(wpIn(t, "ten_aa", "ten_bb"))
	e := vEnv(t, nil)
	vi := verifierIn{Parts: in.Parts, Clock: in.Clock, IDs: in.IDs, Pack: in.Pack}
	seams, gaps, err := completeVerifierSeam(e, vi, in.Seams)
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v, err %v", gaps, err)
	}
	port, ok := seams.Verifier.(verifierport.Port)
	if !ok || port.Verifier == nil || port.Requests == nil {
		t.Fatalf("verifier %T; want a verifierport.Port with a verifier and a request source", seams.Verifier)
	}
	in.Seams = seams
	w, err := buildWritePath(context.Background(), in)
	if err != nil || w == nil {
		t.Fatalf("write path %v, err %v", w, err)
	}
	if strings.Contains(gapsOf(w), "verifier not built") {
		t.Errorf("gaps %q still name the verifier", gapsOf(w))
	}
}

// INV-12: a request of a tenant that has no verifier is refused before anything is read.
func TestATenantWithNoVerifierIsRefusedBeforeAnyRead(t *testing.T) {
	seams, _, err := completeVerifierSeam(vEnv(t, nil), vIn(t, "ten_aa"), writePathSeams{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = seams.Verifier.(verifierport.Port).Verifier.Verify(context.Background(), outcomeverifier.Request{TenantID: "ten_zz", ReceiptID: "rcp_synth01", VerificationID: "vrf_synth01"})
	if !errors.Is(err, ErrNoOutcomeForTenant) {
		t.Fatalf("err %v; want ErrNoOutcomeForTenant", err)
	}
}

// A verifier that was given is kept, and the settings are not read.
func TestAGivenVerifierIsKept(t *testing.T) {
	st := sideStub{}
	s, gaps, err := completeVerifierSeam(vOver(vEnv(t, nil), EnvOutcomeKeyDir, "/synthetic/unreadable"), vIn(t, "ten_aa"), writePathSeams{Verifier: st})
	if err != nil || len(gaps) != 0 || s.Verifier != orchestrator.Verifier(st) {
		t.Fatalf("verifier %v, gaps %v, err %v; want the given one", s.Verifier, gaps, err)
	}
}

// AGENT-13, AGENT-16: a setting that cannot be applied is an error that names it and quotes no value.
func TestASettingThatCannotBeAppliedIsAnErrorThatNamesItAndQuotesNoValue(t *testing.T) {
	for _, c := range []struct{ name, value string }{
		{EnvOutcomeReadBackoffs, "100,zero-marker"}, {EnvOutcomeReadBackoffs, "100,,200"}, {EnvOutcomeReadBackoffs, "0"},
		{EnvOutcomeReadMaxPages, "0"}, {EnvOutcomeReadMaxPages, "five-marker"},
		{EnvOutcomeRollbackTimeout, "-5-marker"}, {EnvOutcomeVerifyTimeout, "0"},
		{EnvOutcomeKeyMaxActive, "0"}, {EnvOutcomeKeyDir, "/synthetic/absent-marker"},
	} {
		_, _, err := completeVerifierSeam(vOver(vEnv(t, nil), c.name, c.value), vIn(t, "ten_aa"), writePathSeams{})
		if err == nil || !strings.Contains(err.Error(), c.name) || strings.Contains(err.Error(), "marker") {
			t.Errorf("%s=%q: err %v; want one that names the setting and quotes no value", c.name, c.value, err)
		}
	}
}

// INV-04, REQ-AUD-006: a verdict is signed by Outcome's own ring under the verdict tag, with Outcome's key id, and the signature verifies with the public key.
func TestAVerdictIsSignedByOutcomesOwnKeyUnderTheVerdictTag(t *testing.T) {
	ring, err := signing.LoadRing("core-outcome", outcomeKeyDir(t), signing.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	canonical := []byte(`{"schema_version":"1.0","verdict":"ACHIEVED","verdict_id":"ver_synth01"}`)
	sig, err := verdictSigner{ring: ring}.Sign(context.Background(), canonical)
	if err != nil || !strings.HasPrefix(sig.KeyID, "core-outcome.ed25519.") {
		t.Fatalf("sig %+v, err %v; want a core-outcome key id", sig, err)
	}
	if !signing.Verify(ring.PublicKeys()[sig.KeyID], signing.OutcomeVerdictTag, canonical, sig.Value) {
		t.Fatal("the signature does not verify under the verdict tag")
	}
	if _, err := (verdictSigner{ring: ring}).Sign(context.Background(), []byte(`{"b":1,"a":2}`)); err == nil {
		t.Error("bytes that are not canonical were signed")
	}
}

// REQ-AUD-006: the receipt keys are the Execution ring's public keys, Active, and a key the ring does not hold is not found.
func TestTheReceiptKeysAreTheExecutionRingsPublicKeys(t *testing.T) {
	ring := signingtest.Ring(t, 1)
	keys := receiptKeys(ring)
	for id, pub := range ring.PublicKeys() {
		pk, found, err := keys.Lookup(context.Background(), id)
		if err != nil || !found || pk.Status != receiptsig.Active || !pub.Equal(pk.Key) {
			t.Errorf("key %s: %+v, found %v, err %v", id, pk, found, err)
		}
	}
	if _, found, err := keys.Lookup(context.Background(), "core-execution.ed25519.99"); err != nil || found {
		t.Errorf("unknown key: found %v, err %v; want not found", found, err)
	}
}

// INV-14: the pack's bindings give the outcome definition, the subject variable (the one SUBJECT source), the sources and the retry safety; the core names no capability.
func TestThePacksBindingsGiveTheOutcomeDefinitionTheSubjectVariableAndTheSources(t *testing.T) {
	p, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	o, err := newPackOutcomes(p.PackBytes())
	if err != nil {
		t.Fatal(err)
	}
	got, err := o.For(context.Background(), "ten_aa", firstPackID("cap.log_complaint_reference"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Definition.OutcomeID != firstPackID("outcome.exception.complaint_logged") || got.Definition.SettleWindowSeconds != 30 || got.Definition.SuccessPredicate == "" ||
		got.SubjectVariable != "subject_resource" || got.Capability.ID != firstPackID("cap.log_complaint_reference") || got.Capability.RetrySafety != "QUERYABLE_BY_KEY" {
		t.Fatalf("outcome %+v", got)
	}
	if got.Bindings["subject_resource"].Kind != request.FromSubject || got.Bindings["logical_resolution_epoch"].Kind != request.FromEpoch {
		t.Errorf("bindings %+v", got.Bindings)
	}
	opened, err := o.For(context.Background(), "ten_aa", firstPackID("cap.create_escalation_case"))
	if err != nil || opened.Bindings["intent_id"].Kind != request.FromIntentID {
		t.Errorf("opened %+v, err %v", opened, err)
	}
	// A1316 (changes an assertion): the binding declares its subject variable, whatever its source. The route's is the SUBJECT, the evidence write's is the plan's case id.
	routed, err := o.For(context.Background(), "ten_aa", firstPackID("cap.route_to_internal_owner"))
	if err != nil || routed.SubjectVariable != "subject_resource" || routed.Bindings["subject_resource"].Kind != request.FromSubject || routed.Bindings["case_id"].Kind != request.FromPlanParam {
		t.Errorf("routed %+v, err %v", routed, err)
	}
	recorded, err := o.For(context.Background(), "ten_aa", firstPackID("cap.record_investigation_evidence"))
	if err != nil || recorded.SubjectVariable != "case_id" || recorded.Bindings["case_id"].Kind != request.FromPlanParam || recorded.Bindings["case_id"].Name != "case_id" {
		t.Errorf("recorded %+v, err %v", recorded, err)
	}
	// A1317: only the route updates a record an earlier write created, so only its reads ask for the key of the record's latest update.
	if !routed.Capability.FollowUp || opened.Capability.FollowUp || recorded.Capability.FollowUp {
		t.Errorf("follow-up: route %v, create %v, evidence %v; want true, false, false", routed.Capability.FollowUp, opened.Capability.FollowUp, recorded.Capability.FollowUp)
	}
	if _, err := o.For(context.Background(), "ten_aa", firstPackID("cap.not_in_the_pack")); err == nil {
		t.Error("a capability the pack does not bind was accepted")
	}
	if _, err := o.For(context.Background(), "", firstPackID("cap.log_complaint_reference")); err == nil {
		t.Error("a call with no tenant was accepted")
	}
}

func wpPackBytes(t *testing.T) []byte {
	t.Helper()
	p, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	return p.PackBytes()
}

// A1125, OUT-07: the entity the case reader serves is the one the outcome bound to the case capability reads, and only when it reads exactly one. A capability with no bound outcome, an unset
// capability, and an outcome that reads no entity or several are a typed refusal (ErrTargetEntity or a named gap); the first binding is never taken.
func TestTheTargetEntityIsTheOneEntityOfTheCaseCapabilitysBoundOutcome(t *testing.T) {
	p, err := wpPack(t)(Env{})
	if err != nil {
		t.Fatal(err)
	}
	o, err := newPackOutcomes(p.PackBytes())
	if err != nil {
		t.Fatal(err)
	}
	got, err := o.targetEntityOf(firstPackID("cap.create_escalation_case"))
	if err != nil || got != "case" {
		t.Fatalf("entity %q, err %v; want case", got, err)
	}
	if other, err := o.targetEntityOf(firstPackID("cap.record_investigation_evidence")); err != nil || other == got {
		t.Errorf("another capability's outcome gave %q (%v); the entity follows the capability, not the first binding", other, err)
	}
	for _, c := range []string{"", firstPackID("cap.not_bound")} {
		if e, err := o.targetEntityOf(c); !errors.Is(err, ErrTargetEntity) || e != "" {
			t.Errorf("capability %q gave %q, %v; want ErrTargetEntity", c, e, err)
		}
	}
	o.entities[firstPackID("cap.two")] = []string{"case", "attachment"}
	if _, err := o.targetEntityOf(firstPackID("cap.two")); !errors.Is(err, ErrTargetEntity) {
		t.Errorf("an outcome that reads two entities gave %v; want ErrTargetEntity", err)
	}
}

func TestAnUnsetCaseCapabilityIsANamedGapAndAnUnboundOneIsTheTypedRefusal(t *testing.T) {
	_, gaps, err := completeVerifierSeam(vOver(vEnv(t, nil), EnvExplainerCaseCapability, ""), vIn(t, "ten_aa"), writePathSeams{})
	if err != nil || len(gaps) != 1 || !strings.Contains(gaps[0], EnvExplainerCaseCapability) {
		t.Fatalf("gaps %v, err %v; want the capability setting named", gaps, err)
	}
	_, _, err = completeVerifierSeam(vOver(vEnv(t, nil), EnvExplainerCaseCapability, firstPackID("cap.not_bound")), vIn(t, "ten_aa"), writePathSeams{})
	if !errors.Is(err, ErrTargetEntity) {
		t.Fatalf("err %v; want ErrTargetEntity", err)
	}
}

// A1316: the capability whose outcome reads the record entity is a required setting with no default, and one that reads the case entity is refused: two entities, two readers, never one for both.
func TestTheRecordCapabilitySettingIsRequiredAndMustNameADifferentEntityFromTheCaseCapabilitys(t *testing.T) {
	_, gaps, err := completeVerifierSeam(vOver(vEnv(t, nil), EnvVerifierRecordCapability, ""), vIn(t, "ten_aa"), writePathSeams{})
	if err != nil || len(gaps) != 1 || !strings.Contains(gaps[0], EnvVerifierRecordCapability) {
		t.Fatalf("gaps %v, err %v; want only the record capability named", gaps, err)
	}
	_, _, err = completeVerifierSeam(vOver(vEnv(t, nil), EnvVerifierRecordCapability, firstPackID("cap.create_escalation_case")), vIn(t, "ten_aa"), writePathSeams{})
	if !errors.Is(err, ErrTargetEntity) {
		t.Fatalf("err %v; want ErrTargetEntity: one reader cannot serve two entities", err)
	}
	_, _, err = completeVerifierSeam(vOver(vEnv(t, nil), EnvVerifierRecordCapability, firstPackID("cap.not_bound")), vIn(t, "ten_aa"), writePathSeams{})
	if !errors.Is(err, ErrTargetEntity) {
		t.Fatalf("err %v; want ErrTargetEntity for a capability with no bound outcome", err)
	}
}
