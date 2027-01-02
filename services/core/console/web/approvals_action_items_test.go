package web_test

// UI-08 slice 4 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-017; INV-04, INV-12, INV-25, AGENT-13, AGENT-21; A1901 items 4 and 6, A1903, A2022): the approvals and actions screens' routes. The read
// side is a fake here (the real one is tested on a real database in console/read); what is tested is what the handler turns it into: contracts, words, masks, roles and the one answer for everything
// that is not allowed. All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/derive"
	"github.com/Noemai-org/noema/services/core/console/read"
	"github.com/Noemai-org/noema/services/core/console/web"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type fakeAC struct {
	mu        sync.Mutex
	approvals []derive.ApprovalFacts
	actions   []derive.ActionFacts
	err       error
	filters   []string
}

func (f *fakeAC) Approvals(_ context.Context, filter string, _ *read.Cursor, size int) (read.ApprovalPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.filters = append(f.filters, filter)
	if f.err != nil {
		return read.ApprovalPage{}, f.err
	}
	rows := f.approvals
	if len(rows) > size {
		rows = rows[:size]
	}
	return read.ApprovalPage{Rows: rows, Now: t0}, nil
}

func (f *fakeAC) Approval(_ context.Context, id string) (derive.ApprovalFacts, time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return derive.ApprovalFacts{}, time.Time{}, false, f.err
	}
	for _, a := range f.approvals {
		if a.RequestID == id {
			return a, t0, true, nil
		}
	}
	return derive.ApprovalFacts{}, t0, false, nil
}

func (f *fakeAC) Actions(_ context.Context, _ *read.Cursor, size int) (read.ActionPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return read.ActionPage{}, f.err
	}
	rows := f.actions
	if len(rows) > size {
		rows = rows[:size]
	}
	return read.ActionPage{Rows: rows, Now: t0}, nil
}

func (f *fakeAC) Action(_ context.Context, ref string) (derive.ActionFacts, time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return derive.ActionFacts{}, time.Time{}, false, f.err
	}
	for _, c := range f.actions {
		if c.Ref == ref {
			return c, t0, true, nil
		}
	}
	return derive.ActionFacts{}, t0, false, nil
}

type fakeLabels map[string]string

func (l fakeLabels) Label(kind, code string) (string, bool) { s, ok := l[kind+"/"+code]; return s, ok }

var packetLabels = fakeLabels{"capability/syn.cap.correction": "Correct an item", "reason/syn.reason.differs": "The amounts differ",
	"slot_status/RESERVED": "Reserved", "connector_tier/A": "Verified connector", "risk_signal/new_payee": "New payee", "risk_signal/high_amount": "High amount", "actor_kind/AGENT": "An agent"}

// storedPacket is the contract's fixture, made the bench tenant's, in the form the table holds: its text and the hash of that text.
func storedPacket(t *testing.T, request string, edit func(map[string]any)) (text, hash string) {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/approval-packet/correction_over_threshold.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["tenant_id"], doc["confirmation_request_id"] = tenant, request
	neutral(doc)
	if edit != nil {
		edit(doc)
	}
	canon, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canon)
	return string(canon), "sha256:" + hex.EncodeToString(sum[:])
}

// neutral makes the contract's fixture packet say nothing of any industry: the console's tests name no industry term (INV-14).
func neutral(doc map[string]any) {
	a := doc["action"].(map[string]any)
	a["capability_id"], a["summary"], a["target"] = "syn.cap.correction", "Correct the amount of an item the enterprise already handled", "item ending 2144"
	doc["eligibility"].(map[string]any)["reason_code"] = "syn.reason.differs"
	d := doc["value"].(map[string]any)["derivation"].([]any)
	d[0].(map[string]any)["label"], d[1].(map[string]any)["label"] = "Amount recorded by the enterprise", "Amount the person was charged"
}

func approvalRow(t *testing.T, id string, edit func(*derive.ApprovalFacts)) derive.ApprovalFacts {
	text, hash := storedPacket(t, id, nil)
	f := derive.ApprovalFacts{RequestID: id, CorrelationID: "corr_4c21f9", Capability: "syn.cap.correction", RequestedAt: t0.Add(-time.Hour), ExpiresAt: t0.Add(time.Hour), PacketJSON: text, PacketHash: hash, BindingHash: "sha256:" + strings.Repeat("bb", 32),
		InvestigationID: "inv_x1", InvestigationState: "AWAITING_CONFIRMATION"}
	if edit != nil {
		edit(&f)
	}
	return f
}

func acRig(t *testing.T, f *fakeAC) *rig {
	t.Helper()
	return newRigWith(t, rigOpts{mutate: func(c *web.Config) { c.Approvals, c.ActionItems, c.Labels, c.ActionScanMax = f, f, packetLabels, 100 }})
}

var fiveDigits = regexp.MustCompile(`[0-9]{5}`)

// shown is a body as a person could read it: the list's version is an opaque token the page never shows.
var versionRe = regexp.MustCompile(`"list_version":"[^"]*",?`)

// an amount is a number of minor units, which the page formats; it is not a text and is never the subject of the digit-run rule
var moneyRe = regexp.MustCompile(`"money":\{[^}]*\}`)

func shown(body string) string {
	return moneyRe.ReplaceAllString(versionRe.ReplaceAllString(body, ""), "")
}

func TestTheApproverReadsTheApprovalsOfItsTenantInPlainWords(t *testing.T) {
	f := &fakeAC{approvals: []derive.ApprovalFacts{approvalRow(t, "cfr_aa1", nil),
		approvalRow(t, "cfr_aa2", func(a *derive.ApprovalFacts) { a.Response, a.Dispatched, a.Verdict = "ACCEPT", true, "ACHIEVED" }),
		approvalRow(t, "cfr_aa3", func(a *derive.ApprovalFacts) { a.Response = "ACCEPT"; a.Dispatched = true })}}
	r := acRig(t, f)
	b := r.browser()
	b.signIn("approver-person")
	res := b.get("/console/v1/approvals?filter=ALL")
	if res.StatusCode != 200 {
		t.Fatalf("the list answered %d %s", res.StatusCode, res.Body)
	}
	var list contracts.ConsoleApprovalsListV1
	if err := json.Unmarshal([]byte(res.Body), &list); err != nil { // the generated type is the contract: a body that is not it does not decode
		t.Fatalf("the list is not console-approvals-list.v1: %v\n%s", err, res.Body)
	}
	if len(list.Items) != 3 || list.Items[0].State != contracts.ConsoleApprovalsListV1ItemsItemStateAWAITINGDECISION || list.Items[1].State != contracts.ConsoleApprovalsListV1ItemsItemStateAPPROVEDVERIFIED ||
		list.Items[2].State != contracts.ConsoleApprovalsListV1ItemsItemStateAPPROVEDSENT {
		t.Fatalf("the states: %+v", list.Items)
	}
	it := list.Items[0]
	if it.Capability.Label != "Correct an item" || !strings.Contains(string(it.TargetMasked), "2144") || it.Money == nil || it.Money.Currency == "" || it.Money.AmountMinor != 2000000 || !it.PacketAvailable {
		t.Errorf("the first item reads %+v", it)
	}
	// A sent action is never called verified (AGENT-21), and no word of the page is a code or holds five digits (AGENT-13).
	if string(list.Items[2].StateText) == string(list.Items[1].StateText) || strings.Contains(strings.ToLower(string(list.Items[2].StateText)), "verified") {
		t.Errorf("sent says %q, verified says %q", list.Items[2].StateText, list.Items[1].StateText)
	}
	if fiveDigits.MatchString(shown(res.Body)) || strings.Contains(res.Body, "sha256:") || strings.Contains(res.Body, "usr_") {
		t.Errorf("the body shows a digit run, a code, a hash or a subject:\n%s", res.Body)
	}
	for _, it := range list.Items {
		if strings.ContainsAny(string(it.StateText), "_") || strings.ToUpper(string(it.StateText)) == string(it.StateText) {
			t.Errorf("the state is said as a code: %q", it.StateText)
		}
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("an approvals answer is cached")
	}
}

func TestOnlyApproverAndAuditReadApprovalsAndEveryOtherAnswerIsTheSame(t *testing.T) {
	f := &fakeAC{approvals: []derive.ApprovalFacts{approvalRow(t, "cfr_aa1", nil)}}
	r := acRig(t, f)
	var wrong []string
	for _, c := range []struct {
		person string
		ok     bool
	}{{"approver-person", true}, {"audit-person", true}, {"ops-person", false}} {
		b := r.browser()
		b.signIn(c.person)
		res := b.get("/console/v1/approvals?filter=WAITING")
		if (res.StatusCode == 200) != c.ok {
			t.Errorf("%s: answered %d", c.person, res.StatusCode)
		}
		if !c.ok {
			wrong = append(wrong, res.Body)
		}
		p := b.get("/console/v1/approvals/cfr_aa1/packet")
		if (p.StatusCode == 200) != (c.person == "approver-person") { // the packet is the approver's own view (design note section 7)
			t.Errorf("%s: the packet answered %d", c.person, p.StatusCode)
		}
	}
	nobody := r.browser().get("/console/v1/approvals?filter=WAITING")
	if nobody.StatusCode != 401 {
		t.Errorf("no session: %d", nobody.StatusCode)
	}
	// a missing request, a request of another tenant and a role that has no packet are one answer
	b := r.browser()
	b.signIn("approver-person")
	missing := b.get("/console/v1/approvals/cfr_zz9/packet")
	bad := b.get("/console/v1/approvals/not-an-id/packet")
	if missing.StatusCode != 404 || bad.StatusCode != 404 || !sameShape(missing.Body, bad.Body) || !sameShape(missing.Body, wrong[0]) {
		t.Errorf("missing %d %q, malformed %d %q, wrong role %q", missing.StatusCode, missing.Body, bad.StatusCode, bad.Body, wrong[0])
	}
}

var acCorrRe = regexp.MustCompile(`"correlation_id":"[^"]*"`)

func sameShape(a, b string) bool {
	return acCorrRe.ReplaceAllString(a, "") == acCorrRe.ReplaceAllString(b, "")
}

// INV-25: a packet whose text no longer matches its hash is not shown, and neither is the item it belongs to.
func TestAnApprovalWhosePacketDoesNotMatchItsHashIsNeverShown(t *testing.T) {
	bad := approvalRow(t, "cfr_bb1", func(a *derive.ApprovalFacts) { a.PacketJSON = strings.Replace(a.PacketJSON, "2000000", "9000000", 1) })
	f := &fakeAC{approvals: []derive.ApprovalFacts{bad}}
	r := acRig(t, f)
	b := r.browser()
	b.signIn("approver-person")
	if res := b.get("/console/v1/approvals?filter=ALL"); res.StatusCode != 503 || strings.Contains(res.Body, "9000000") {
		t.Errorf("the list answered %d %s", res.StatusCode, res.Body)
	}
	if res := b.get("/console/v1/approvals/cfr_bb1/packet"); res.StatusCode != 503 || strings.Contains(res.Body, "9000000") {
		t.Errorf("the packet answered %d %s", res.StatusCode, res.Body)
	}
}

func TestAPacketOfAnotherTenantOrAnotherRequestIsNeverShown(t *testing.T) {
	text, hash := storedPacket(t, "cfr_cc1", func(d map[string]any) { d["tenant_id"] = "ten_other1" })
	other := approvalRow(t, "cfr_cc1", func(a *derive.ApprovalFacts) { a.PacketJSON, a.PacketHash = text, hash })
	text2, hash2 := storedPacket(t, "cfr_zz1", nil)
	mism := approvalRow(t, "cfr_cc2", func(a *derive.ApprovalFacts) { a.PacketJSON, a.PacketHash = text2, hash2 })
	r := acRig(t, &fakeAC{approvals: []derive.ApprovalFacts{other, mism}})
	b := r.browser()
	b.signIn("approver-person")
	for _, id := range []string{"cfr_cc1", "cfr_cc2"} {
		if res := b.get("/console/v1/approvals/" + id + "/packet"); res.StatusCode == 200 {
			t.Errorf("%s: the packet was shown: %s", id, res.Body)
		}
	}
}

func TestThePacketViewHasTheCodesLabelledAndNothingElse(t *testing.T) {
	r := acRig(t, &fakeAC{approvals: []derive.ApprovalFacts{approvalRow(t, "cfr_dd1", nil)}})
	b := r.browser()
	b.signIn("approver-person")
	res := b.get("/console/v1/approvals/cfr_dd1/packet")
	if res.StatusCode != 200 {
		t.Fatalf("answered %d %s", res.StatusCode, res.Body)
	}
	var v contracts.ApprovalPacketViewV1
	if err := json.Unmarshal([]byte(res.Body), &v); err != nil {
		t.Fatalf("not approval-packet-view.v1: %v", err)
	}
	if v.Action.Capability.Label != "Correct an item" || v.Eligibility.Reason.Label != "The amounts differ" || v.Safety.SlotStatus.Label != "Reserved" {
		t.Errorf("the labels: %+v", v)
	}
	// a code with no label from the pack is not shown as a code: the whole packet is refused
	r2 := newRigWith(t, rigOpts{mutate: func(c *web.Config) {
		c.Approvals, c.ActionItems, c.Labels, c.ActionScanMax = &fakeAC{approvals: []derive.ApprovalFacts{approvalRow(t, "cfr_dd1", nil)}}, &fakeAC{}, fakeLabels{"capability/syn.cap.correction": "Correct an item"}, 100
	}})
	b2 := r2.browser()
	b2.signIn("approver-person")
	if res := b2.get("/console/v1/approvals/cfr_dd1/packet"); res.StatusCode != 503 {
		t.Errorf("a packet with a code the pack has no label for answered %d", res.StatusCode)
	}
}

func TestNoApprovalsIsAnEmptyListNotAZeroAndAnOutageIsAnOutage(t *testing.T) {
	f := &fakeAC{}
	r := acRig(t, f)
	b := r.browser()
	b.signIn("approver-person")
	res := b.get("/console/v1/approvals?filter=WAITING")
	var list contracts.ConsoleApprovalsListV1
	if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &list) != nil || len(list.Items) != 0 || list.Page.Returned != 0 {
		t.Fatalf("empty: %d %s", res.StatusCode, res.Body)
	}
	f.err = context.DeadlineExceeded
	if res := b.get("/console/v1/approvals?filter=WAITING"); res.StatusCode != 503 || strings.Contains(res.Body, "deadline") {
		t.Errorf("an outage answered %d %s", res.StatusCode, res.Body)
	}
}

func TestTheListQueryIsClosed(t *testing.T) {
	r := acRig(t, &fakeAC{})
	b := r.browser()
	b.signIn("approver-person")
	for _, q := range []string{"filter=ALL&filter=WAITING", "filter=nope", "tenant=ten_other1", "limit=0", "limit=x", "limit=-1", "cursor=!!!", "cursor=" + strings.Repeat("a", 400)} {
		if res := b.get("/console/v1/approvals?" + q); res.StatusCode != 400 {
			t.Errorf("%q answered %d", q, res.StatusCode)
		}
	}
}

func actionRow(ref string, edit func(*derive.ActionFacts)) derive.ActionFacts {
	s := t0.Add(-time.Hour)
	c := derive.ActionFacts{Ref: ref, State: "EVALUATING", UpdatedAt: t0.Add(-time.Minute), StartedAt: &s, Capability: "syn.cap.correction", TargetMasked: "item ending 2144"}
	if edit != nil {
		edit(&c)
	}
	return c
}

func TestActionsAreMaskedAndOpenActionsAreNeverFailures(t *testing.T) {
	v := t0.Add(-time.Minute)
	f := &fakeAC{actions: []derive.ActionFacts{actionRow("inv_aa1", nil),
		actionRow("inv_aa2", func(c *derive.ActionFacts) {
			c.State, c.Verdict, c.VerdictAt, c.DispatchAt = "COMPLETED", "ACHIEVED", &v, &v
		}),
		actionRow("inv_aa3", func(c *derive.ActionFacts) {
			c.State, c.Verdict, c.VerdictAt, c.DispatchAt = "BLOCKED_UNKNOWN", "UNKNOWN", &v, &v
		})}}
	r := acRig(t, f)
	for _, person := range []string{"ops-person", "audit-person"} {
		b := r.browser()
		b.signIn(person)
		res := b.get("/console/v1/actions")
		var list contracts.ConsoleActionsListV1
		if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &list) != nil || len(list.Items) != 3 {
			t.Fatalf("%s: %d %s", person, res.StatusCode, res.Body)
		}
		if list.Items[0].Status != contracts.ConsoleActionsListV1ItemsItemStatusINPROGRESS || list.Items[1].Status != contracts.ConsoleActionsListV1ItemsItemStatusVERIFIEDRESOLVED || list.Items[2].Status != contracts.ConsoleActionsListV1ItemsItemStatusOUTCOMEUNKNOWN {
			t.Errorf("%s: statuses %+v", person, list.Items)
		}
		if fiveDigits.MatchString(shown(res.Body)) || strings.Contains(res.Body, "usr_") {
			t.Errorf("%s: the body shows a digit run, a code or a subject:\n%s", person, res.Body)
		}
	}
}

func TestTheActionsQueryFiltersByStateReferenceCapabilityAndDate(t *testing.T) {
	v := t0.Add(-time.Minute)
	f := &fakeAC{actions: []derive.ActionFacts{actionRow("inv_aa1", nil), actionRow("inv_aa2", func(c *derive.ActionFacts) {
		c.State, c.Verdict, c.VerdictAt, c.DispatchAt = "COMPLETED", "ACHIEVED", &v, &v
		c.TargetMasked = "item ending 7788"
	}),
		actionRow("inv_aa3", func(c *derive.ActionFacts) {
			c.Capability = "syn.cap.other"
			s := t0.Add(-48 * time.Hour)
			c.StartedAt = &s
		})}}
	r := acRig(t, f)
	b := r.browser()
	b.signIn("ops-person")
	count := func(q string) int {
		res := b.get("/console/v1/actions?" + q)
		if res.StatusCode != 200 {
			t.Fatalf("%q answered %d %s", q, res.StatusCode, res.Body)
		}
		var l contracts.ConsoleActionsListV1
		if err := json.Unmarshal([]byte(res.Body), &l); err != nil {
			t.Fatal(err)
		}
		return len(l.Items)
	}
	for q, want := range map[string]int{"state=VERIFIED_RESOLVED": 1, "state=IN_PROGRESS": 2, "reference=7788": 1, "capability=syn.cap.other": 1, "from=2026-12-24T08:00:00Z": 2, "to=2026-12-23T00:00:00Z": 1,
		"state=REFUSED": 0, "reference=0000": 0} {
		if got := count(q); got != want {
			t.Errorf("%q: %d actions, want %d", q, got, want)
		}
	}
	for _, q := range []string{"state=nope", "reference=1234567890", "reference=ab", "capability=Not A Cap", "from=yesterday", "to=2026-13-45T00:00:00Z", "state=A&state=B", "tenant=ten_x"} {
		if res := b.get("/console/v1/actions?" + q); res.StatusCode != 400 {
			t.Errorf("%q answered %d", q, res.StatusCode)
		}
	}
}

func TestOneActionIsNineStagesAndTheApproverSeesOnlyActionsWithAnApproval(t *testing.T) {
	v := t0.Add(-time.Minute)
	req := t0.Add(-30 * time.Minute)
	f := &fakeAC{actions: []derive.ActionFacts{
		actionRow("inv_aa1", func(c *derive.ActionFacts) { c.State, c.ApprovalRequestedAt = "AWAITING_CONFIRMATION", &req }),
		actionRow("inv_aa2", func(c *derive.ActionFacts) {
			c.State, c.Verdict, c.VerdictAt, c.DispatchAt = "BLOCKED_UNKNOWN", "UNKNOWN", &v, &v
		}),
	}}
	r := acRig(t, f)
	appr, ops, aud := r.browser(), r.browser(), r.browser()
	appr.signIn("approver-person")
	ops.signIn("ops-person")
	aud.signIn("audit-person")
	if res := appr.get("/console/v1/actions/inv_aa1"); res.StatusCode != 200 {
		t.Fatalf("the approver's own action answered %d %s", res.StatusCode, res.Body)
	}
	if res := appr.get("/console/v1/actions/inv_aa2"); res.StatusCode != 404 {
		t.Errorf("an action with no approval for an approver: %d", res.StatusCode)
	}
	var lst contracts.ConsoleActionsListV1
	if res := appr.get("/console/v1/actions"); json.Unmarshal([]byte(res.Body), &lst) != nil || len(lst.Items) != 1 {
		t.Errorf("the approver's list: %s", res.Body)
	}
	res := ops.get("/console/v1/actions/inv_aa2")
	var c contracts.ConsoleActionDetailV1
	if res.StatusCode != 200 || json.Unmarshal([]byte(res.Body), &c) != nil || len(c.Stages) != 9 || c.Status != contracts.ConsoleActionDetailV1StatusOUTCOMEUNKNOWN {
		t.Fatalf("ops reads the action: %d %s", res.StatusCode, res.Body)
	}
	if c.FullRecordAvailable || c.CheckAgain {
		t.Errorf("ops: full record %v, check again %v (no governed read exists to start)", c.FullRecordAvailable, c.CheckAgain)
	}
	res = aud.get("/console/v1/actions/inv_aa2")
	if json.Unmarshal([]byte(res.Body), &c) != nil || !c.FullRecordAvailable {
		t.Errorf("audit reads the action: %s", res.Body)
	}
	for _, id := range []string{"inv_nope9", "bad id", "inv_" + strings.Repeat("a", 40)} {
		if res := ops.get("/console/v1/actions/" + strings.ReplaceAll(id, " ", "%20")); res.StatusCode != 404 {
			t.Errorf("%q answered %d", id, res.StatusCode)
		}
	}
	if fiveDigits.MatchString(shown(res.Body)) || strings.Contains(res.Body, "hash") || strings.Contains(res.Body, "sha256") {
		t.Errorf("an action shows a digit run or a hash: %s", res.Body)
	}
}

func TestWithoutTheTwoSourcesTheRoutesAreTheOneAnswer(t *testing.T) {
	r := newRig(t)
	b := r.browser()
	b.signIn("audit-person")
	for _, p := range []string{"/console/v1/approvals", "/console/v1/approvals/cfr_aa1/packet", "/console/v1/actions", "/console/v1/actions/inv_aa1"} {
		if res := b.get(p); res.StatusCode != 404 {
			t.Errorf("%s answered %d", p, res.StatusCode)
		}
	}
}
