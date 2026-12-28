package recorder_test

// A1957 (record-event 4.14; REQ-AUD-003): the structured answer is stored with its claims and read back from the Record as it was written. An event without one keeps the version it had. SYNTHETIC texts.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

const synAnswerDoc = `{"schema_version":"1.0","found":["Synthetic finding."],"not_known":[],"done":{"summary":"Synthetic summary.","verified":false},"advice":{"do":[],"do_not":[]},"next":{"what":"Synthetic next step."}}`

func synAnswer() *explanation.Answer {
	var a explanation.Answer
	if err := json.Unmarshal([]byte(synAnswerDoc), &a); err != nil {
		panic(err)
	}
	return &a
}

func TestRES03TheAnswerIsStoredWithItsClaimsAndServedFromTheRecord(t *testing.T) {
	w := newWorld(t)
	with := rendered("Synthetic summary.")
	with.Answer = synAnswer()
	for _, ev := range []explanation.Event{rendered("Synthetic summary."), with} {
		if err := w.recorder(tenantA).AppendExplanation(ctx(t), subject, ev); err != nil {
			t.Fatal(err)
		}
	}
	var versions []string
	rows, err := w.admin.Query(ctx(t), `SELECT schema_version FROM record_event WHERE event_type = 'EXPLANATION_RENDERED' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		versions = append(versions, v)
	}
	if minor, _ := contracts.EventMinor("EXPLANATION_RENDERED"); !reflect.DeepEqual(versions, []string{"3.0", minor}) {
		t.Errorf("versions %v; want 3.0 without the member and %s with it", versions, minor)
	}
	stored := w.events("EXPLANATION_RENDERED")
	raw, err := json.Marshal(stored[1].Payload["answer"])
	if err != nil {
		t.Fatal(err)
	}
	var back explanation.Answer
	if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(back, *synAnswer()) {
		t.Errorf("stored %s, %v", raw, err)
	}
	if _, has := stored[0].Payload["answer"]; has {
		t.Error("an explanation with no answer stores one")
	}
	res, err := reconstruct.BuildWith(ctx(t), w.read[tenantA], tenantA, corr, reconstruct.Options{Payloads: true})
	if err != nil || strings.Count(string(res.Body), "Synthetic next step.") != 1 {
		t.Errorf("the reconstruction: %v; %s", err, res.Body)
	}
}

// A blocked explanation carries no words at all, and a text the Record's guard refuses stores nothing.
func TestRES03ABlockedExplanationOrALongNumberStoresNoAnswer(t *testing.T) {
	w := newWorld(t)
	blocked := explanation.Event{CorrelationID: corr, Rules: []string{"NO_TEMPLATE"}, Answer: synAnswer()}
	long := rendered("Synthetic summary.")
	long.Answer = synAnswer()
	long.Answer.Found = []string{"Item 1234567."}
	for name, ev := range map[string]explanation.Event{"blocked": blocked, "a long number": long} {
		if err := w.recorder(tenantA).AppendExplanation(ctx(t), subject, ev); err == nil {
			t.Errorf("%s: stored", name)
		}
	}
	if n := len(w.events("EXPLANATION_RENDERED", "EXPLANATION_BLOCKED")); n != 0 {
		t.Errorf("%d events stored", n)
	}
}
