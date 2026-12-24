package main

// EDG-02, RES-03 (A1957; REQ-API-001, REQ-UI-002; INV-11, INV-12, INV-21): the answer recorded with an explanation reaches the person as the stream's `answer` event and, after a reload, as `last_answer` of
// GET /v1/investigations/{id}, in the recorded words. Nothing is worded here. Every identifier and text is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func evAnswerDoc(found string) string {
	return `{"schema_version":"1.0","found":["` + found + `"],"not_known":[],"done":{"summary":"Synthetic summary.","verified":false},"advice":{"do":[],"do_not":[]},"next":{"what":"Synthetic next step."}}`
}

func evRendered(corr, id, answer string) chain.Row {
	p := `{"template":"T"}`
	if answer != "" {
		p = `{"template":"T","answer":` + answer + `}`
	}
	return chain.Row{EventID: id, EventType: "EXPLANATION_RENDERED", Actor: "core-explainer", WrittenBy: "core-explainer", CorrelationID: corr, ObjectRef: "dec_AA11", Body: `{"at":"2026-11-12T09:00:04.500Z"}`, Payload: &p}
}

// answeredRows is a run whose explanation carries an answer, before the state that ends it.
func answeredRows() []chain.Row {
	r := ownRows()
	return append(r[:5:5], evRendered(evCorr, "recev_E1", evAnswerDoc("One.")), r[5])
}

func answersOf(t *testing.T, rows []chain.Row, after int64) string {
	t.Helper()
	b, err := newFeed(t, map[string][]chain.Row{evTen: rows}, 32, nil).Since(evCtx(t), princ(evTen, evOwner), evInv, after)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range b.Events {
		if e.Answer != nil {
			out = append(out, string(rune('0'+e.Cursor))+":"+strings.Join(e.Answer.Answer.Found, "")+"@"+string(e.Answer.At))
		}
	}
	return strings.Join(out, " ")
}

// REQ-API-001, INV-21: the answer takes its own place before the stage that ends the run; a reader that has it is not told again; another conversation's answer is not this one's.
func TestEDG02TheRecordedAnswerIsOneEventBeforeTheEndOfTheRun(t *testing.T) {
	rows := append(answeredRows(), evRendered("corr_BB22", "recev_E9", evAnswerDoc("Other.")))
	b, err := newFeed(t, map[string][]chain.Row{evTen: rows}, 32, nil).Since(evCtx(t), princ(evTen, evOwner), evInv, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Events) != 4 || b.Events[2].Answer == nil || b.Events[2].Cursor != 3 || b.Events[3].Progress == nil || b.Events[3].Cursor != 4 || !b.Done {
		t.Fatalf("%+v, done %v; want understanding, working, the answer, answered", b.Events, b.Done)
	}
	if got, _ := json.Marshal(b.Events[2].Answer.Answer); string(got) != evAnswerDoc("One.") {
		t.Errorf("the answer sent\n%s\nis not the one recorded", got)
	}
	if got := answersOf(t, rows, 0); got != "3:One.@2026-11-12T09:00:04.5Z" {
		t.Errorf("answers %q", got)
	}
	if got := answersOf(t, rows, 3); got != "" {
		t.Errorf("told again: %q", got)
	}
}

// An answer that no longer stands is not shown, and its place stays taken: a later explanation replaces it, and a newer version of the request or a blocked explanation withdraws it.
func TestEDG02OnlyTheAnswerThatStandsIsShown(t *testing.T) {
	admitted := chain.Row{EventType: "INTENT_ADMITTED", Actor: "core-workflows", CorrelationID: evCorr, ObjectRef: "int_AA11", Body: `{"at":"2026-11-12T09:00:06Z"}`}
	other := admitted
	other.CorrelationID = "corr_BB22"
	blocked := evRendered(evCorr, "recev_E3", "")
	blocked.EventType = "EXPLANATION_BLOCKED"
	for name, c := range map[string]struct {
		more []chain.Row
		want string
	}{
		"a second explanation":               {[]chain.Row{admitted, evRendered(evCorr, "recev_E2", evAnswerDoc("Two."))}, "5:Two.@2026-11-12T09:00:04.5Z"},
		"a second one without an answer":     {[]chain.Row{evRendered(evCorr, "recev_E2", "")}, ""},
		"a newer version of the request":     {[]chain.Row{admitted}, ""},
		"a blocked explanation":              {[]chain.Row{blocked}, ""},
		"another conversation's new request": {[]chain.Row{other}, "3:One.@2026-11-12T09:00:04.5Z"},
	} {
		if got := answersOf(t, append(answeredRows(), c.more...), 0); got != c.want {
			t.Errorf("%s: %q; want %q", name, got, c.want)
		}
	}
}

// Fail closed: a recorded answer that is not the explainer's, or not of the contract's shape, stops the stream and is never shown in part.
func TestEDG02AnAnswerThatCannotBeReadIsAnErrorAndNeverShown(t *testing.T) {
	forged := evRendered(evCorr, "recev_E1", evAnswerDoc("One."))
	forged.WrittenBy = "core-trust"
	noTime := evRendered(evCorr, "recev_E1", evAnswerDoc("One."))
	noTime.Body = `{"at":"yesterday"}`
	noPayload := evRendered(evCorr, "recev_E1", "")
	noPayload.Payload = nil
	for name, row := range map[string]chain.Row{"another writer": forged, "no instant": noTime, "no payload": noPayload, "a part of an answer": evRendered(evCorr, "recev_E1", `{"schema_version":"1.0","found":["One."]}`)} {
		rows := append(ownRows(), row)
		if b, err := newFeed(t, map[string][]chain.Row{evTen: rows}, 32, nil).Since(evCtx(t), princ(evTen, evOwner), evInv, 0); err == nil || len(b.Events) != 0 {
			t.Errorf("%s: %+v, %v", name, b, err)
		}
	}
}

// reloadAPI is the investigation route over the Record rows of evTen.
func reloadAPI(t *testing.T, iss *edgetest.Issuer, fr *fakeReader, rows []chain.Row, calls *int, fail error) http.Handler {
	t.Helper()
	return invAPI(t, iss, answeringReader{InvestigationReader: fr, timeout: time.Second, read: func(ctx context.Context, tenant string) ([]chain.Row, error) {
		if _, bounded := ctx.Deadline(); !bounded || tenant != evTen {
			t.Errorf("read of %q, bounded %v", tenant, bounded)
		}
		*calls++
		return rows, fail
	}})
}

// REQ-UI-002: a reload shows the recorded answer that stands, for the owner only, and only once a person can have been answered; a Record that cannot be read is 503 and never "no answer".
func TestEDG02AReloadShowsTheRecordedAnswer(t *testing.T) {
	iss := edgetest.NewIssuer(t)
	auth := bearer(iss, session.RoleEndUser, evTen)
	for _, c := range []struct {
		state orchestrator.State
		found bool
		fail  error
		code  int
		reads int
		body  string
	}{
		{"COMPLETED", true, nil, 200, 1, `{"last_answer":` + "%s" + `,"schema_version":"1.0","state":"answered"}`},
		{"REJECTED", true, nil, 200, 1, "last_answer"},
		{"ESCALATING", true, nil, 200, 1, "last_answer"},
		{"ESCALATED", true, nil, 200, 1, "last_answer"},
		{"EXPLAINING", true, nil, 200, 0, `{"schema_version":"1.0","state":"working"}`},
		{"EXPIRED", true, nil, 200, 0, `{"schema_version":"1.0","state":"answered"}`},
		{"COMPLETED", false, nil, 404, 0, "NOT_FOUND_OR_NOT_AUTHORIZED"},
		{"COMPLETED", true, errors.New("pq: secret_user"), 503, 1, "DEPENDENCY_UNAVAILABLE"},
	} {
		calls := 0
		rec := getInv(reloadAPI(t, iss, &fakeReader{state: c.state, found: c.found}, answeredRows(), &calls, c.fail), auth, evInv)
		if rec.Code != c.code || calls != c.reads || strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("%s: %d after %d reads: %s", c.state, rec.Code, calls, rec.Body)
		}
		if !strings.Contains(c.body, "%s") && !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: body %s; want %s", c.state, rec.Body, c.body)
		}
		if strings.Contains(c.body, "%s") {
			var got struct {
				Answer explanation.Answer `json:"last_answer"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || strings.Join(got.Answer.Found, "") != "One." || got.Answer.Next.What != "Synthetic next step." {
				t.Errorf("%s: %s, %v", c.state, rec.Body, err)
			}
		}
	}
	// An investigation the Record says nothing of, and one whose answer was withdrawn, have none.
	calls := 0
	for name, rows := range map[string][]chain.Row{"another investigation": {evChange(evCorr, "inv_ZZ", "COMPLETED", 1), evRendered(evCorr, "recev_E1", evAnswerDoc("One."))}, "no explanation": ownRows()} {
		if rec := getInv(reloadAPI(t, iss, &fakeReader{state: "COMPLETED", found: true}, rows, &calls, nil), auth, evInv); rec.Code != 200 || strings.Contains(rec.Body.String(), "last_answer") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}
