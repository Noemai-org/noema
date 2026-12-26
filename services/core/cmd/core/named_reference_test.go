package main

// AMB-01 (US-07, EC-A13, EC-A12; REQ-AMB-001, REQ-TRU-003, REQ-INT-001; INV-02, INV-06, INV-12, INV-14, AGENT-09, AGENT-13): "Where is TX2077?", from the message to the decision. compose_unresolved_world_test.go
// says what is real; the read of who owns what is the real one here too, over SYNTHETIC rows. TX0001 and TX0002 are the person's, TX0003 is another person's and TX0404 does not exist.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	ownershipport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/ownership"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/packset"
	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

// changing is what differs in every run.
var changing = regexp.MustCompile(`sha256:[0-9a-f]{64}|(?:dec|recev|evi|sig)_[0-9A-Za-z]+|"(?:value|nonce)": ?"[^"]*"|\d{4}-\d{2}-\d{2}T[0-9:.]+Z`)

// packRefs has the pack say how a reference of the owned kind is written. The format is test data: the shipped pack has none yet.
func packRefs(t *testing.T) func(string) string {
	return func(pack string) string {
		t.Helper()
		var doc map[string]any
		if err := json.Unmarshal([]byte(pack), &doc); err != nil {
			t.Fatal(err)
		}
		_, kind := tiOwnedNode(t)
		doc["resource_kinds"] = map[string]any{kind: map[string]any{"reference_format": map[string]any{"prefix": "TX", "min_digits": 4, "max_digits": 12}}}
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
}

// owner is the Interpreter's question about who owns what, over the real read.
func (w *clzWorld) owner() *namedOwner {
	o := &namedOwner{}
	o.set(w.theirs)
	return o
}

// namEvidence says that a source of the decision is not available, so a run that gets past ownership ends in a recorded handoff.
type namEvidence struct{ intake.Evidence }

func (namEvidence) SnapshotFreshness(context.Context, string, string) (intake.SnapshotEvidence, error) {
	return intake.SnapshotEvidence{IntentID: unrIntent, IntentVersion: 1, RequiredUnavailable: true}, nil
}

// openSubject is what the model makes of "Where is TX2077?": no resource, no time, and the flag of a search with no match.
func openSubject(doc map[string]any) {
	delete(docSlots(doc), "when")
	docSlots(doc)["subject_resource"] = map[string]any{"type": "Resource", "status": "UNRESOLVED", "surface_form": "the transfer"}
	doc["ambiguity_flags"] = []any{"NO_TRANSACTION_MATCH"}
}

func newNamWorld(t *testing.T, change func(map[string]any), spoken bool) *unrWorld {
	t.Helper()
	w := newUnrWorldHeard(t, change, spoken, packRefs(t))
	w.svc.Ports.Ownership, w.svc.Ports.Evidence = w.theirs, namEvidence{}
	return w
}

func (w *unrWorld) sayText(text string) (orchestrator.Result, error) {
	w.t.Helper()
	return w.runner.RunWrite(clzCtx(w.t), unrSession, orchestrator.Turn{InvestigationID: unrInv, CorrelationID: unrCorr, Text: text, InputReceivedRef: unrInput, RequestID: resRequest})
}

// said is what the message left: the subject slot as stored, the outcome and the reasons of its last decision.
func (w *unrWorld) said() (slot, flags, outcome, reasons string) {
	w.t.Helper()
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT json #>> '{slots,subject_resource}', json ->> 'ambiguity_flags' FROM admitted_intent WHERE intent_id = $1 ORDER BY version DESC LIMIT 1`, unrIntent).Scan(&slot, &flags); err != nil {
		w.t.Fatal(err)
	}
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT outcome, json ->> 'reason_codes' FROM decision_record WHERE json ->> 'correlation_id' = $1 ORDER BY created_at DESC LIMIT 1`, unrCorr).Scan(&outcome, &reasons); err != nil {
		w.t.Fatal(err)
	}
	return slot, flags, outcome, reasons
}

// record is everything the Record, the decision and the intent hold about the message, without what differs in every run: ids, hashes, signatures and times.
func (w *unrWorld) record() string {
	w.t.Helper()
	rows, err := w.admin.Query(clzCtx(w.t), `SELECT event_type || ' ' || written_by || ' ' || coalesce(payload::text, 'no payload') FROM record_event WHERE correlation_id = $1 ORDER BY seq`, unrCorr)
	if err != nil {
		w.t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		w.t.Fatal(err)
	}
	var decision, intent string
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT json::text FROM decision_record WHERE json ->> 'correlation_id' = $1`, unrCorr).Scan(&decision); err != nil {
		w.t.Fatal(err)
	}
	if err := w.admin.QueryRow(clzCtx(w.t), `SELECT json::text || coalesce(subject_ref, 'no subject') || logical_resolution_epoch FROM admitted_intent WHERE intent_id = $1`, unrIntent).Scan(&intent); err != nil {
		w.t.Fatal(err)
	}
	return changing.ReplaceAllString(strings.Join(append(lines, decision, intent), "\n"), "~")
}

// US-07, EC-A13: a resource of somebody else and one that does not exist are refused alike, whatever the model said about them: the same result, the same trace on the Record, the same reads and
// nothing in the log. Nothing is asked, nothing is offered instead and no evidence is read.
func TestAMB01APaymentThatIsNotTheirsIsAnsweredLikeOneThatDoesNotExist(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(id string) func(map[string]any){
		"the model found nothing": func(string) func(map[string]any) { return openSubject },
		"the model says it is resolved": func(id string) func(map[string]any) {
			return func(doc map[string]any) {
				openSubject(doc)
				_, kind := tiOwnedNode(t)
				docSlots(doc)["subject_resource"] = map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": kind + ":" + id, "surface_form": id, "confidence": 9900}
				doc["ambiguity_flags"] = []any{}
			}
		},
		"another part is missing too": func(string) func(map[string]any) {
			return func(doc map[string]any) { openSubject(doc); delete(docSlots(doc), "question_type") }
		},
	} {
		seen := map[string]string{}
		for _, id := range []string{"TX0003", "TX0404"} {
			w := newNamWorld(t, change(id), false)
			res, err := w.sayText("Where is transfer " + id + "?")
			if err != nil || res.Investigation.State != "REJECTED" || w.state() != "REJECTED" || res.Answer != "" {
				t.Fatalf("%s, %s: %+v, %v; stored %s", name, id, res, err, w.state())
			}
			slot, _, outcome, reasons := w.said()
			if outcome != "REJECT" || !strings.Contains(reasons, "NOT_FOUND_OR_NOT_AUTHORIZED") || strings.Contains(slot, "resolved_ref") {
				t.Errorf("%s, %s: %s %s, slot %s", name, id, outcome, reasons, slot)
			}
			if len(w.ev.reads) != 0 || strings.Contains(w.log.String()+w.warned.String(), id) {
				t.Errorf("%s, %s: %d evidence reads, log %q %q", name, id, len(w.ev.reads), w.log, w.warned)
			}
			for _, ev := range w.events() {
				if ev == "CLARIFICATION_REQUESTED" || ev == "CANDIDATES_RESOLVED" {
					t.Errorf("%s, %s: %s", name, id, ev)
				}
			}
			w.ungranted()
			raw := w.record()
			if strings.Count(raw, id) != 1 {
				t.Errorf("%s, %s: named %d times; want only the person's own words in the intent:\n%s", name, id, strings.Count(raw, id), raw)
			}
			seen[id] = strings.ReplaceAll(raw, id, "THE REFERENCE") + "\nreads " + strings.Repeat("|", int(w.source.calls.Load()))
		}
		if seen["TX0003"] != seen["TX0404"] {
			t.Errorf("%s: the two can be told apart:\n%s\n\n%s", name, seen["TX0003"], seen["TX0404"])
		}
	}
}

// Their own resource is found by its reference: nobody is asked for a time, its evidence is read and Trust goes past ownership. What the person wrote wins over what the model made of it.
func TestAMB01TheirOwnPaymentIsFoundByItsReference(t *testing.T) {
	t.Parallel()
	_, kind := tiOwnedNode(t)
	for name, c := range map[string]struct {
		text   string
		change func(map[string]any)
	}{
		"as it is written": {"Where is transfer TX0001?", openSubject},
		"in small letters": {"where is tx0001", openSubject},
		"said twice":       {"TX0001, I mean (TX0001)!", openSubject},
		"the model took another": {"Where is TX0001", func(doc map[string]any) {
			openSubject(doc)
			docSlots(doc)["subject_resource"] = map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": kind + ":TX0002", "confidence": 9900}
			doc["ambiguity_flags"] = []any{}
		}},
	} {
		w := newNamWorld(t, c.change, false)
		res, err := w.sayText(c.text)
		if err != nil || res.Investigation.State != "ESCALATING" {
			t.Fatalf("%s: %+v, %v; events %v", name, res.Investigation, err, w.events())
		}
		slot, flags, outcome, reasons := w.said()
		if !strings.Contains(slot, `"resolved_ref": "`+kind+`:TX0001"`) || flags != "[]" || outcome != "ESCALATE" || !strings.Contains(reasons, "INSUFFICIENT_EVIDENCE") || len(w.ev.reads) != 1 {
			t.Errorf("%s: slot %s, flags %s, %s %s, %d reads", name, slot, flags, outcome, reasons, len(w.ev.reads))
		}
		if all := strings.Join(w.events(), " "); strings.Contains(all, "CLARIFICATION_REQUESTED") {
			t.Errorf("%s: %s", name, all)
		}
	}
}

// When another part of the message is missing, that part alone is asked about, and only for a resource that is theirs.
func TestAMB01OnlyTheMissingPartOfTheirOwnPaymentIsAskedAbout(t *testing.T) {
	t.Parallel()
	w := newNamWorld(t, func(doc map[string]any) { openSubject(doc); delete(docSlots(doc), "question_type") }, false)
	w.asks(func(pack string) string { return withSlotKey(t, pack, "question_type", "synthetic.clarify.what") }, "synthetic.clarify.what")
	if res, err := w.sayText("TX0001"); err != nil || res.Investigation.State != "AWAITING_CLARIFICATION" {
		t.Fatalf("%+v, %v", res.Investigation, err)
	}
	if q := w.lastQuestion(); q.Slot != "question_type" {
		t.Errorf("asked %+v; want the part that is missing", q)
	}
	if slot, _, _, _ := w.said(); !strings.Contains(slot, "TX0001") || !strings.Contains(slot, `"RESOLVED"`) {
		t.Errorf("the resource they named was lost: %s", slot)
	}
}

// Two references, none, and one that was spoken settle nothing: the person is asked as before. Nor does a reference that only the model says the person gave.
func TestAMB01WhatNamesNoSinglePaymentIsAskedAboutAsBefore(t *testing.T) {
	t.Parallel()
	claims := func(doc map[string]any) {
		docSlots(doc)["subject_resource"] = map[string]any{"type": "Resource", "status": "UNRESOLVED", "surface_form": "TX0003"}
	}
	for name, c := range map[string]struct {
		text   string
		spoken bool
	}{"two": {"TX0001 or TX0003?", false}, "none": {"the one this morning", false}, "too short to be one": {"TX003", false}, "spoken": {"where is TX0003", true}} {
		w := newNamWorld(t, claims, c.spoken)
		res, err := w.sayText(c.text)
		if err != nil || res.Investigation.State != "AWAITING_CLARIFICATION" {
			t.Fatalf("%s: %+v, %v", name, res.Investigation, err)
		}
		if slot, _, outcome, _ := w.said(); outcome != "CLARIFY" || strings.Contains(slot, "TX0003") {
			t.Errorf("%s: %s, slot %s; want the model's claim dropped", name, outcome, slot)
		}
	}
}

// INV-16: when it cannot be read whose the resource is, the run stops: nothing is saved, asked or refused. More resources than one answer holds can tell nothing either way, so the person is asked.
func TestAMB01WhoseItIsCannotBeRead(t *testing.T) {
	t.Parallel()
	w := newNamWorld(t, openSubject, false)
	w.source.rows[clzUser][0]["transaction_ref"] = strings.Repeat("x", 200) // an answer off its contract
	n := len(w.events())
	if res, err := w.sayText("Where is TX0003?"); err == nil || w.versions() != 0 || strings.Contains(w.since(n), "DECISION_MADE") {
		t.Errorf("%+v, %v; %d versions, events %s", res.Investigation, err, w.versions(), w.since(n))
	}
	for _, id := range []string{"TX0003", "TX0404"} {
		w = newNamWorld(t, nil, false)
		for i := len(w.source.rows[clzUser]); i < 20; i++ {
			w.source.rows[clzUser] = append(w.source.rows[clzUser], ccRow("TX1"+strings.Repeat("0", i), "2026-11-01T08:10:00Z"))
		}
		if res, err := w.sayText("Where is " + id + "?"); err != nil || res.Investigation.State != "AWAITING_CLARIFICATION" {
			t.Errorf("%s: %+v, %v", id, res.Investigation, err)
		}
	}
}

// PUS-08 by reference, through the mounted route: the new name answers the contradiction, and one that is not theirs is refused with the same HTTP answer as one that does not exist.
func TestAMB01AFollowUpThatNamesAPayment(t *testing.T) {
	t.Parallel()
	var refused []*httptest.ResponseRecorder
	for id, want := range map[string]string{"TX0002": "theirs", "TX0003": "", "TX0404": ""} {
		w := newFupWorld(t, packRefs(t))
		w.standing()
		w.says(func(doc map[string]any) { openSubject(doc) })
		n := len(w.events())
		rec := w.write(clzTenant, clzUser, w.nextTurn(), "No, I meant "+strings.ToLower(id))
		w.conversationOf(rec)
		w.idle()
		got, ev := w.latest(), w.since(n)
		if w.failed.all() != "" || w.state() != "REJECTED" || strings.Contains(ev, "CLARIFICATION_REQUESTED") || strings.Contains(ev, "CANDIDATES_RESOLVED") { // this world's ownership refuses at T8
			t.Fatalf("%s: state %s, failed %q, events %s", id, w.state(), w.failed.all(), ev)
		}
		if want != "" {
			if got.Slot.Ref != w.kind+":"+id || strings.Count(ev, "EVIDENCE_READ") != 1 {
				t.Errorf("%s: stored %+v, events %s", id, got, ev)
			}
			continue
		}
		if got.Slot.Ref != "" || strings.Contains(ev, "EVIDENCE_READ") || rec.Code != http.StatusAccepted {
			t.Errorf("%s: stored %+v, events %s", id, got, ev)
		}
		refused = append(refused, rec)
	}
	if len(refused) != 2 || refused[0].Body.String() != refused[1].Body.String() {
		t.Errorf("the HTTP answers differ: %v", refused)
	}
}

// namOwns is a scripted Ownership.
type namOwns struct {
	owned bool
	err   error
	got   intake.AdmittedIntent
}

func (o *namOwns) OwnsTarget(_ context.Context, _, _ string, a intake.AdmittedIntent) (bool, error) {
	o.got = a
	return o.owned, o.err
}

// The one question about an owner: before Trust is composed nothing is known, and only a read that says so says "not theirs".
func TestAMB01WhatTheOwnersReadMeansForAName(t *testing.T) {
	t.Parallel()
	q := interpreter.OwnerQuery{TenantID: clzTenant, PrincipalID: clzUser, CorrelationID: ansCorr, IntentNode: "n", Ref: "k:TX0001"}
	var o namedOwner
	if owned, known, err := o.Owns(context.Background(), q); owned || known || err != nil {
		t.Errorf("not composed: %v %v %v", owned, known, err)
	}
	broken := errors.New("synthetic")
	for name, c := range map[string]struct {
		own          namOwns
		owned, known bool
		err          error
	}{"theirs": {namOwns{owned: true}, true, true, nil}, "not theirs": {namOwns{}, false, true, nil}, "none": {namOwns{err: intake.ErrNotFound}, false, true, nil},
		"cannot be told": {namOwns{err: ownershipport.ErrInconclusive}, false, false, nil}, "failed": {namOwns{owned: true, err: broken}, false, false, broken}} {
		o.set(&c.own)
		owned, known, err := o.Owns(context.Background(), q)
		if owned != c.owned || known != c.known || !errors.Is(err, c.err) {
			t.Errorf("%s: %v %v %v", name, owned, known, err)
		}
		if a := c.own.got; a.TenantID != clzTenant || a.PrincipalID != clzUser || a.TargetRef != q.Ref || a.IntentNode != q.IntentNode || a.CorrelationID != ansCorr {
			t.Errorf("%s: asked about %+v", name, a)
		}
	}
	var none *packRegistry
	none.judgeNamesBy(&namOwns{}) // a composition with no packs has nothing to judge
	r := &packRegistry{owner: &namedOwner{}}
	r.judgeNamesBy(&namOwns{owned: true})
	if owned, known, err := r.owner.Owns(context.Background(), q); !owned || !known || err != nil {
		t.Errorf("composed: %v %v %v", owned, known, err)
	}
}

// Both places that make an Interpreter of the composed core give it the pack's formats and the one owner read: the one pack of a tenant with no pack set, and a pack of a tenant's set.
func TestAMB01TheComposedInterpretersKnowTheNames(t *testing.T) {
	t.Parallel()
	_, kind := tiOwnedNode(t)
	for _, bound := range []bool{false, true} {
		dir := copyPack(t)
		path := filepath.Join(dir, "fintech_v1.json")
		raw, err := os.ReadFile(path)
		must(t, err)
		raw = []byte(packRefs(t)(string(raw)))
		if !bound { // with a set, the one pack of the process says nothing and must not be the one that counts
			must(t, os.WriteFile(path, raw, 0o600))
			reseal(t, dir)
		}
		u := newUndWorld(t, envMap{EnvPackDir: dir})
		if bound {
			solo := soloSet(t, realSet(t), firstSet)
			members := map[string][]byte{}
			for _, name := range solo.MemberNames(firstSet) {
				members[name], _ = solo.Member(firstSet, name)
			}
			members["pack"] = raw
			hash := solo.Loaded()[0].ManifestSHA256
			set, err := packset.Resolve([]packset.Binding{{Ref: firstSet, ManifestSHA256: hash}}, []packset.Verified{{Ref: firstSet, ManifestSHA256: hash, Members: members}})
			must(t, err)
			must(t, u.parts.BindPacks(map[string]packset.Set{"ten_aa": set}))
		}
		u.parts.Packs.judgeNamesBy(&namOwns{owned: true})
		u.probe.text = "where is tx2077?"
		if code := u.as(t, session.RoleEndUser, "ten_aa", "usr_88213"); code != http.StatusNoContent || u.probe.err != nil {
			t.Fatalf("set %v: %d, %v", bound, code, u.probe.err)
		}
		var ref string
		must(t, u.admin.QueryRow(deadline(t), `SELECT json #>> '{slots,subject_resource,resolved_ref}' FROM admitted_intent WHERE tenant_id = 'ten_aa'`).Scan(&ref))
		if ref != kind+":TX2077" {
			t.Errorf("set %v: resolved to %s; want what the person named", bound, ref)
		}
	}
}

type namPrior struct {
	slotanswer.Intents
	node string
}

func (p namPrior) Latest(context.Context, understanding.Session, string) (slotanswer.Prior, bool, error) {
	return slotanswer.Prior{IntentNode: p.node}, true, nil
}

// namRequired says that the pack has the node.
type namRequired struct {
	interpreterport.Required
	node string
}

func (r namRequired) RequiredSlots(node string) ([]string, bool) { return nil, node == r.node }

type namCompiler string

func (c namCompiler) Compile(context.Context, understanding.CompileRequest) (understanding.Compiled, error) {
	return understanding.Compiled{IntentObject: []byte(c)}, nil
}

// INV-02: an answer about a missing part is compiled too, and its words are the model's: a bare reference among them is never kept as what the person named.
func TestAMB01AnAnswerCannotCarryTheModelsReference(t *testing.T) {
	t.Parallel()
	node, _ := tiOwnedNode(t)
	pack := packRefs(t)(string(newClzWorld(t).pack.Pack))
	packs := newPackRegistry(packParts{Ref: unrPack, Pack: []byte(pack), Required: namRequired{node: node}})
	held := heldQuestion{handler: slotanswer.OptionHandler{Intents: namPrior{node: node}, Clock: clock.NewManual(clzNow)}}
	for words, want := range map[string]string{"TX0003": `{"status":"UNRESOLVED","type":"Resource"}`, "the big one": `{"status":"UNRESOLVED","surface_form":"the big one","type":"Resource"}`} {
		model := namCompiler(`{"slots":{"subject_resource":{"status":"UNRESOLVED","surface_form":"` + words + `","type":"Resource"}}}`)
		got, err := slotWords{a: &slotContinuation{packs: packs, compile: model}, held: held}.SlotValue(t.Context(), understanding.Session{TenantID: clzTenant}, "subject_resource", "that one")
		if err != nil || string(got) != want {
			t.Errorf("%s: %s, %v; want %s", words, got, err, want)
		}
	}
}
