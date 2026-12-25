package main

// OUT-04, A2157 (REQ-EXP-003, REQ-AUD-001; INV-11, INV-13, INV-14): what the Record holds of a refusal for which nothing was read, over the composed intake, runner and explainer and a migrated PostgreSQL.
// The shapes are the ones a person meets: a prohibited request, a request the pack does not cover (an injected one ends there or at the prohibited one), a reference of somebody else and one that
// does not exist. und07_decline_test.go and named_reference_test.go say what is real and what is a double. The sentences are SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	explainerport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/explainer"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

const refusalText = "SYNTHETIC: this service cannot do that."

// shownText is one stored explanation: the version of its event and its payload as stored.
type shownText struct {
	version, payload string
}

func shownTexts(t *testing.T, admin *pgxpool.Pool, corr string) (texts []shownText, decision string) {
	t.Helper()
	rows, err := admin.Query(deadline(t), `SELECT schema_version, payload::text FROM record_event WHERE event_type = 'EXPLANATION_RENDERED' AND correlation_id = $1 ORDER BY seq`, corr)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var s shownText
		if err := rows.Scan(&s.version, &s.payload); err != nil {
			t.Fatal(err)
		}
		texts = append(texts, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(deadline(t), `SELECT decision_id FROM decision_record WHERE json ->> 'correlation_id' = $1 AND outcome = 'REJECT'`, corr).Scan(&decision); err != nil {
		t.Fatal(err)
	}
	return texts, decision
}

// wantNoClaim checks that the one explanation of the correlation is the contract's form with no claim, that it names the REJECT and the template, and that the Record serves it as it is: no
// EXPLANATION item, and the payload beside the events.
func wantNoClaim(t *testing.T, admin, record *pgxpool.Pool, corr, template string) {
	t.Helper()
	texts, decision := shownTexts(t, admin, corr)
	if len(texts) != 1 || texts[0].version != "4.15" {
		t.Fatalf("explanations %+v; want one at 4.15", texts)
	}
	var p contracts.RecordEventV4ExplanationNoClaimPayload
	if err := json.Unmarshal([]byte(texts[0].payload), &p); err != nil || string(p.DecisionId) != decision || len(p.Claims) != 0 || p.TemplateId != template || strings.Contains(texts[0].payload, refusalText) {
		t.Errorf("payload %s, %v; want no claim, decision %s and template %s", texts[0].payload, err, decision, template)
	}
	res, err := reconstruct.BuildWith(deadline(t), record, confTenant, corr, reconstruct.Options{Payloads: true})
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Chain struct {
			Verified bool `json:"verified"`
		} `json:"chain"`
		Events []struct {
			ID   string `json:"event_id"`
			Type string `json:"event_type"`
		} `json:"events"`
		Sections []struct {
			Kind  string            `json:"kind"`
			Items []json.RawMessage `json:"items"`
		} `json:"sections"`
		Payloads []struct {
			ID      string         `json:"record_event_id"`
			Payload map[string]any `json:"payload"`
		} `json:"payloads"`
	}
	if err := json.Unmarshal(res.Body, &body); err != nil || !body.Chain.Verified {
		t.Fatalf("reconstruction: %v, verified %v", err, body.Chain.Verified)
	}
	for _, s := range body.Sections {
		if s.Kind == "EXPLANATION" && len(s.Items) != 0 {
			t.Errorf("EXPLANATION items %s; want none: the text makes no claim", s.Items)
		}
	}
	served := 0
	for _, e := range body.Events {
		if e.Type == "EVIDENCE_READ" || e.Type == "CONTEXT_SNAPSHOT_SEALED" {
			t.Errorf("the refusal read evidence: %s", e.Type)
		}
		for _, sp := range body.Payloads {
			if e.Type == "EXPLANATION_RENDERED" && sp.ID == e.ID && sp.Payload["decision_id"] == decision && sp.Payload["template_id"] == template {
				served++
			}
		}
	}
	if served != 1 {
		t.Errorf("the reconstruction serves the form %d times; want once: %s", served, res.Body)
	}
}

func TestOUT04ARefusalThatReadNothingMakesNoClaimOnTheRecord(t *testing.T) {
	t.Parallel()
	uncovered, prohibited := und07Nodes(t)
	for name, s := range map[string]declineStory{
		"a prohibited request (US-22)":                  {us18Pack.IntentNode, prohibited, us18Pack.NoWriteOutcome + "/REJECT_PROHIBITED_CAPABILITY", refusalText},
		"a request the pack does not cover or injected": {uncovered, "", uncovered + "/REJECT_OUT_OF_SCOPE", refusalText},
		"a prohibited request at the uncovered node":    {uncovered, prohibited, us18Pack.NoWriteOutcome + "/REJECT_PROHIBITED_CAPABILITY", refusalText},
	} {
		t.Run(name, func(t *testing.T) {
			w, reads, res, err := und07Refuse(t, s)
			if err != nil || res.Investigation.State != "REJECTED" || res.Answer != refusalText || reads.n != 0 {
				t.Fatalf("state %s, answer %q, %d reads, %v; want REJECTED, the pack's sentence and none", res.Investigation.State, res.Answer, reads.n, err)
			}
			record := testpg.TenantLogin(t, w.admin, w.admin.Config().ConnString(), "record_read", confTenant)
			wantNoClaim(t, w.admin, record, und07Corr, "en-NG/"+s.key)
			w.chainVerifies()
		})
	}
}

// The same refusal, once a row says that evidence was read for the investigation, keeps its claim: the text says nothing about what was read, and that stays counted.
func TestOUT04TheSameRefusalAfterAReadKeepsItsClaim(t *testing.T) {
	t.Parallel()
	uncovered, _ := und07Nodes(t)
	s := declineStory{uncovered, "", uncovered + "/REJECT_OUT_OF_SCOPE", refusalText}
	w, _, _, err := und07Refuse(t, s)
	if err != nil {
		t.Fatal(err)
	}
	_, decision := shownTexts(t, w.admin, und07Corr)
	hash := us18Hash("read")
	if _, err := w.evidence.Exec(deadline(t), `INSERT INTO evidence_payload (payload_ref, tenant_id, json, raw_hash, sensitivity, created_at) VALUES ('pay_out04', $1, '{"synthetic": true}', $2, 'S2_internal', $3)`, confTenant, hash, w.clk.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.evidence.Exec(deadline(t), `INSERT INTO evidence_item (evidence_id, tenant_id, correlation_id, source, source_record_id, read_by, read_at, effective_at, freshness_sla_seconds, authority_class,
		resource_scope, principal_scope, sensitivity, fact_status, payload_hash, payload_ref, created_at)
		VALUES ('evr_out04', $1, $2, 'synthetic', 'rec-1', 'TRUST', $3, $3, 600, 'NONE', 'res_synthetic', 'prn_synthetic', 'S2_internal', 'KNOWN', $4, 'pay_out04', $3)`, confTenant, und07Corr, w.clk.Now(), hash); err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(time.Minute) // the second event has an id of its own
	got, err := und07Explainer(t, w, s).Explain(deadline(t), us18Session, decision)
	if err != nil || got.Text != refusalText {
		t.Fatalf("%+v, %v; want the same words", got, err)
	}
	texts, _ := shownTexts(t, w.admin, und07Corr)
	if len(texts) != 2 || !strings.Contains(texts[1].payload, `"bound_fact_status": null`) || strings.Contains(texts[1].payload, "decision_id") {
		t.Errorf("explanations %+v; want the second with its claim and no fact status", texts)
	}
}

// US-07, EC-A13: the refusal of a reference that is somebody else's and of one that does not exist are the same event, so the form does not tell them apart either.
func TestOUT04AnUnauthorisedAndAnUnknownReferenceMakeTheSameEventWithNoClaim(t *testing.T) {
	t.Parallel()
	key := us18Pack.NoWriteOutcome + "/REJECT_NOT_FOUND_OR_NOT_AUTHORIZED"
	var seen []string
	for _, id := range []string{"TX0003", "TX0404"} {
		w := newNamWorld(t, openSubject, false)
		w.explains(key, refusalText)
		res, err := w.sayText("Where is transfer " + id + "?")
		if err != nil || res.Investigation.State != "REJECTED" || res.Answer != refusalText || len(w.ev.reads) != 0 {
			t.Fatalf("%s: %+v, %v, %d evidence reads", id, res, err, len(w.ev.reads))
		}
		wantNoClaim(t, w.admin, w.records[clzTenant], unrCorr, "en-NG/"+key)
		texts, decision := shownTexts(t, w.admin, unrCorr)
		seen = append(seen, strings.ReplaceAll(texts[0].payload, decision, "THE DECISION"))
	}
	if len(slices.Compact(seen)) != 1 {
		t.Errorf("the two can be told apart: %v", seen)
	}
}

// explains puts the composed explainer in the world, with one more sentence in the pack's templates.
func (w *unrWorld) explains(key, text string) {
	t := w.t
	t.Helper()
	e := explainerSettingsFor(t)
	e[EnvExplainerNoWriteOutcome] = us18Pack.NoWriteOutcome
	login := filepath.Join(e[EnvExplainerDSNDir], clzTenant)
	if err := os.Remove(login); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(login, []byte(us18ExplainerDSN(t, w.admin, w.dsn)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	in := explainerInput(t, e)
	in.TrustLogins, in.Clock, in.IDs = map[string]*pgxpool.Pool{clzTenant: w.trust[clzTenant]}, w.clk, ids.New(w.clk, nil)
	in.Seams.Templates = shippedTexts(tiVerified(t).Limits, func(texts map[string]string) {
		delete(texts, key+"/advice_do")
		texts[key] = text
	})
	ex, gaps, closer, err := buildExplainer(t.Context(), in)
	if err != nil || ex == nil || len(gaps) > 0 {
		t.Fatalf("explainer %v, gaps %v, %v", ex, gaps, err)
	}
	t.Cleanup(closer)
	w.c.Ports.Explainer = explainerport.Port{Explainer: ex}
	never := resNever{t}
	if w.runner, err = buildSurfaceRunner(w.c, orchestrator.WritePorts{Executor: never, Verifier: never, Journal: never, Bindings: never}); err != nil || w.runner == nil {
		t.Fatalf("runner %v, %v", w.runner, err)
	}
}

// The composed facts source passes the question on to the configured pack's source, and one that cannot say shows nothing.
func TestOUT04TheRoutedFactsAskTheConfiguredPacksSource(t *testing.T) {
	sub := explanation.Subject{TenantID: confTenant, PrincipalID: us18User}
	yes, no := unreadSource{yes: true}, unreadSource{}
	for name, c := range map[string]struct {
		r    routedFacts
		want bool
	}{"the first says yes": {routedFacts{yes, no}, true}, "the first says no": {routedFacts{no, yes}, false}, "the first cannot say": {routedFacts{routedFacts(nil), yes}, false}, "no source": {nil, false}} {
		src, ok := any(c.r).(explanation.UnreadRefusal)
		if !ok {
			t.Fatal("the composed facts source does not pass the question on")
		}
		if got, err := src.RefusedUnread(t.Context(), sub, "dec_AA1"); err != nil || got != c.want {
			t.Errorf("%s: %v, %v; want %v", name, got, err, c.want)
		}
	}
}

type unreadSource struct {
	explanation.FactsSource
	yes bool
}

func (u unreadSource) RefusedUnread(_ context.Context, _ explanation.Subject, _ string) (bool, error) {
	return u.yes, nil
}

// AGENT-13: a text that kept its claim because the rows could not be read leaves a fixed code in the log, and never its words.
func TestOUT04AKeptClaimIsLoggedByItsCodeOnly(t *testing.T) {
	var buf bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	logKeptClaim(explanation.Explanation{Text: "private words"})
	if buf.Len() != 0 {
		t.Errorf("logged %q for a text that kept nothing", buf.String())
	}
	logKeptClaim(explanation.Explanation{Text: "private words", KeptClaim: explanation.KeptReadsUnknown})
	if out := buf.String(); !strings.Contains(out, explanation.KeptReadsUnknown) || strings.Contains(out, "private") {
		t.Errorf("logged %q; want the code and no words", out)
	}
}
