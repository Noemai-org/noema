package main

// EDG-02, RES-03, US-18 (A1957; REQ-API-001, REQ-UI-002, REQ-RES-003; INV-11, INV-12, INV-21): the composed explainer over a real PostgreSQL stores the answer with its explanation, and the person who asked
// reads it on the stream and again after a reload, from the Record alone. The decision is Trust's own refusal of a late confirmation. The pack's texts here are SYNTHETIC.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/events"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	saSummary = "SYNTHETIC: it was not done."
	saNext    = "SYNTHETIC: ask again."
	saAdvice  = "SYNTHETIC: do not send."
)

// saExplainer is the composed explainer with its own Record login, its own registered key and a pack that words this refusal.
func saExplainer(t *testing.T, w *us18World, reason string) func(ctx context.Context, s explanation.Subject, decisionID string) (explanation.Explanation, error) {
	t.Helper()
	settings := explainerSettingsFor(t)
	settings[EnvExplainerNoWriteOutcome] = us18Pack.NoWriteOutcome
	login := testpg.EmitterLogin(t, w.admin, w.admin.Config().ConnString(), confTenant, explainerIdentity)
	logins, keys := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(logins, confTenant), []byte(login.Config().ConnString()+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	seed, _ := hex.DecodeString(aSeed)
	var id string
	if err := w.admin.QueryRow(deadline(t), `SELECT key_register($1, 2, $2)`, explainerIdentity, []byte(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))).Scan(&id); err != nil {
		t.Fatal(err)
	}
	writeKey(t, keys, "core-explainer.ed25519.2.key", aSeed, 0o400)
	settings[EnvExplainerDSNDir], settings[EnvExplainerKeyFile] = logins, filepath.Join(keys, "core-explainer.ed25519.2.key")
	in := explainerInput(t, settings)
	in.Clock, in.IDs, in.TrustLogins = w.clk, ids.New(w.clk, nil), map[string]*pgxpool.Pool{confTenant: w.trust}
	in.Seams.Templates = func(Env) (explanation.Templates, map[string][]string, error) {
		key := us18Pack.NoWriteOutcome + "/REJECT_" + reason
		raw, _ := json.Marshal(map[string]string{key: saSummary, key + "/next_what": saNext, key + "/advice_do_not": saAdvice})
		tpl, err := explanation.ParseTemplates(map[string][]byte{"en-NG": raw})
		return tpl.WithMaskingLimits(rqMasking(t)), map[string][]string{"en-NG": {"SYNTHETIC forbidden"}}, err
	}
	ex, gaps, closer, err := buildExplainer(t.Context(), in)
	if err != nil || ex == nil || len(gaps) != 0 {
		t.Fatalf("explainer %v, gaps %v, %v", ex, gaps, err)
	}
	t.Cleanup(closer)
	return ex.Explain
}

func TestEDG02TheAnswerOfAComposedExplanationIsReadOnTheStreamAndAfterAReload(t *testing.T) {
	w := newUS18World(t, us18Terms{})
	edgeLogin := testpg.EmitterLogin(t, w.admin, w.admin.Config().ConnString(), confTenant, "core-edge")
	tx, err := edgeLogin.Begin(deadline(t))
	if err != nil {
		t.Fatal(err)
	}
	app := &chain.Appender{Clock: w.clk, IDs: ids.New(w.clk, bytes.NewReader(bytes.Repeat([]byte{9}, 4096))), Signers: recordsig.For(t, w.admin, "us18", nil, "core-edge")}
	if _, err := app.Append(deadline(t), tx, chain.Event{TenantID: confTenant, CorrelationID: us18Corr, WrittenBy: "core-edge", Actor: chain.StoredKind("end_user") + ":" + us18User, EventType: evtInput, ObjectRef: us18Input,
		Payload: map[string]any{"channel": "text", "locale": "en-NG", "request_id": us18Turn.RequestID}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(deadline(t)); err != nil {
		t.Fatal(err)
	}
	id := w.ask()
	w.seal("BB2", us18Pack.After)
	w.accept(id)
	var decision, reason string
	if err := w.admin.QueryRow(deadline(t), `SELECT decision_id, json -> 'reason_codes' ->> 0 FROM decision_record WHERE outcome = 'REJECT'`).Scan(&decision, &reason); err != nil {
		t.Fatal(err)
	}
	got, err := saExplainer(t, w, reason)(deadline(t), explanation.Subject{TenantID: confTenant, PrincipalID: us18User}, decision)
	if err != nil || !strings.HasPrefix(got.Text, saSummary) || got.NoAnswer != "" {
		t.Fatalf("explanation %+v, %v", got, err)
	}

	records := clzRecords{confTenant: testpg.TenantLogin(t, w.admin, w.admin.Config().ConnString(), "record_read", confTenant)}
	env := osEnv(envMap{EnvReadTimeoutMS: "5000"})
	own, err := buildInvestigationReader(env, w.cont.waiting.(tenantWaiting).rec)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := withAnswers(env, own, records)
	if err != nil {
		t.Fatal(err)
	}
	table, err := orchestrator.LoadTable()
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(w.clk.Now())
	stream, err := events.New(events.Options{Feed: &recordFeed{read: readVerifiedChain(records), table: table, maxBatch: 32, readTimeout: 5 * time.Second}, Mask: redaction.New().MaskIdentifiers,
		Wait: func(context.Context, time.Duration) error { return errors.New("one batch") }, Clock: clk, Poll: time.Second, MaxStream: time.Minute, MaxEventBytes: 4096, WriteTimeout: time.Second, MaxStreams: 8,
		MaxStreamsPerPrincipal: 2, MaxBatch: 32})
	if err != nil {
		t.Fatal(err)
	}
	e := sessionEnv(t, w.iss)
	e[edge.EnvTenants] = confTenant
	api, err := edge.Load(e.get, os.ReadFile, w.clk, ids.New(w.clk, nil), []edge.Route{investigationRoute(reader), {Pattern: events.Route, Roles: rolesEndUser, Handler: stream}})
	if err != nil {
		t.Fatal(err)
	}
	read := func(user, path, last string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", confToken(w.iss, session.RoleEndUser, user))
		if last != "" {
			req.Header.Set("Last-Event-ID", last)
		}
		rec := evqDeadline{httptest.NewRecorder()}
		api.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	const conversation, investigation = "/v1/conversations/" + us18Inv + "/events", "/v1/investigations/" + us18Inv
	for range 2 { // a second read, as a page that is loaded again makes, is told the same
		code, body := read(us18User, conversation, "")
		if code != 200 || strings.Count(body, "event: answer\n") != 1 || !strings.Contains(body, saSummary) || !strings.Contains(body, saNext) || !strings.Contains(body, saAdvice) || strings.Contains(body, reason) || strings.Contains(body, decision) {
			t.Fatalf("the stream: %d\n%s", code, body)
		}
		code, body = read(us18User, investigation, "")
		if code != 200 || !strings.Contains(body, `"last_answer":{`) || !strings.Contains(body, saSummary) || !strings.Contains(body, `"state":"answered"`) || strings.Contains(body, reason) {
			t.Fatalf("the reload: %d\n%s", code, body)
		}
	}
	for _, path := range []string{conversation, investigation} {
		if code, body := read("usr_other", path, ""); code != 404 || strings.Contains(body, "SYNTHETIC") {
			t.Errorf("another person at %s: %d %s", path, code, body)
		}
	}
	w.chainVerifies()
}
