package main

// OBS-06 · REQ-OBS-002, SoT 48 ("model-service call"), INV-21, REQ-INT-001: the model-service hop is timed on the injected clock where the Interpreter's compiler is built (buildUnderstandingWith applies the
// wrapper the composition passes), on a real turn through the verified session, the real model-service client over mutual TLS to a stand-in model service, and the real Record. SYNTHETIC.

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// newUndWorldObserved is newUndWorld with the compiler wrapper the composition passes to buildUnderstandingWith.
func newUndWorldObserved(t *testing.T, o *obsMetrics) *undWorld {
	t.Helper()
	w := newWireWorld(t)
	// The orchestrator's signing key is a file the process mounts; the database knows its public half, as the deploy step registers it.
	seed, err := hex.DecodeString(aSeed)
	must(t, err)
	pub := []byte(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	var keyID string
	must(t, w.admin.QueryRow(deadline(t), `SELECT key_register('core-workflows', 1, $1)`, pub).Scan(&keyID))

	iss := edgetest.NewIssuer(t)
	m := newModelStub(t)
	e := merged(w.settings(t), undSettings(copyPack(t), m))
	for k, v := range sessionEnv(t, iss) {
		e[k] = v
	}
	e[edge.EnvTenants] = "ten_aa,ten_bb,ten_cc"
	env := osEnv(e)
	clk := clock.NewManual(apiEpoch)
	records, closeRecords, err := buildRecordReader(t.Context(), env)
	must(t, err)
	rec, closeRec, err := buildRecorder(t.Context(), env, clk, ids.New(clk, nil), records)
	must(t, err)
	t.Cleanup(func() { closeRec(); closeRecords() })
	parts, err := buildUnderstandingWith(env, clk, rec, undTurnAdmissions{}, nil, o.compilerWrap()) // what composeUnderstanding passes it
	if err != nil {
		t.Fatal(err)
	}
	probe := &undProbe{port: parts.Interpreter}
	route := edge.Route{Pattern: "GET /v1/investigations/probe", Roles: []session.Role{session.RoleEndUser, session.RoleOps}, Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		p, _ := session.FromContext(r.Context())
		s := orchestrator.Session{TenantID: p.Tenant, PrincipalID: p.ID, Role: string(p.Role), AuthnRef: p.AuthnRef, PrincipalType: p.PrincipalType, AssertedBy: p.AssertedBy} // a route that fills every member from the verified session (A514)
		if probe.mutate != nil {
			s = probe.mutate(s)
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		probe.in, probe.err = probe.port.Interpret(ctx, s, orchestrator.Turn{InvestigationID: "inv_01ARZ3NDEKTSV4RRFFQ69G5FAA", CorrelationID: undCorr, Text: undText, RequestID: undRequestID, InputReceivedRef: "recev_01ARZ3NDEKTSV4RRFFQ69G5FAV"})
		probe.ctxErr = ctx.Err()
		rw.WriteHeader(http.StatusNoContent)
	})}
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{route})
	if err != nil || h == nil {
		t.Fatalf("edge %v, %v", h, err)
	}
	return &undWorld{wireWorld: w, iss: iss, model: m, parts: parts, handle: h, probe: probe}
}

// REQ-OBS-002: a real turn is compiled through the model-service client; the hop is observed once on the Understanding hop stage and on no other, and the turn's answer is the unchanged one.
func TestOBS06ARealTurnsModelServiceHopIsTimed(t *testing.T) {
	o, err := newObsMetrics(clock.System{})
	if err != nil {
		t.Fatal(err)
	}
	u := newUndWorldObserved(t, o)
	if code := u.as(t, session.RoleEndUser, "ten_aa", "usr_88213"); code != http.StatusNoContent || u.probe.err != nil {
		t.Fatalf("the turn: %d, %v", code, u.probe.err)
	}
	if u.probe.in.Kind != orchestrator.Admitted {
		t.Fatalf("the turn was not admitted: %+v", u.probe.in)
	}
	for _, st := range []string{stageUnderstanding} {
		if got := countOf(t, o, st); got != 1 {
			t.Errorf("%s observed %d times for one turn; want 1", st, got)
		}
	}
	for _, st := range []string{stageTrustDecision, stageExecution, stageOutcomeVerify, stageRecordAppend, stageIntentCompile} {
		if got := countOf(t, o, st); got != 0 {
			t.Errorf("%s observed %d times; the hop wrapper must time the hop alone", st, got)
		}
	}
}
