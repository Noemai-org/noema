package main

// CON-12 slice 4 round 2 (A900; REQ-TRU-015, REQ-UI-001, REQ-SEC-003; INV-12, INV-25; AGENT-13): GET /v1/confirmations/{confirmation_request_id}/packet gives the approver the
// approval-packet-view.v2 of one packet. Identity and tenant come from the session only; the approver role is required; the stored text is hashed again before anything is shown;
// every code is shown with the pack's label, and a code the pack has no label for, a label that holds a digit run, or a packet that is not the contract's refuses the whole answer. Fakes
// and the packet are SYNTHETIC.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/edgetest"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

const apvRequestID = "cfr_2Q8"

type apvPackets struct {
	row    approvalPacketRow
	found  bool
	err    error
	calls  int
	tenant string
	id     string
	noDL   bool
}

func (f *apvPackets) Packet(ctx context.Context, tenant, id string) (approvalPacketRow, bool, error) {
	f.calls++
	f.tenant, f.id = tenant, id
	if _, ok := ctx.Deadline(); !ok {
		f.noDL = true
	}
	return f.row, f.found, f.err
}

type apvLabels map[[2]string]string

func (l apvLabels) Label(kind, code string) (string, bool) {
	v, ok := l[[2]string{kind, code}]
	return v, ok
}

func apvLabelSet() apvLabels {
	return apvLabels{
		{labelCapability, "zz.widget_correction"}:             "Correct a widget",
		{labelReason, "zz.reason.charge_differs_from_widget"}: "The charge differs from the widget",
		{labelSlotStatus, "RESERVED"}:                         "Room is held for this correction",
		{labelConnectorTier, "A"}:                             "Verified connector",
		{labelRiskSignal, "new_payee"}:                        "The payee is new",
		{labelRiskSignal, "high_amount"}:                      "The amount is high",
		{labelActorKind, "AGENT"}:                             "An automated agent asked for this",
	}
}

// apvStored is the fixture packet of the contract, made the session tenant's, in canonical form with its own hash (what the 0053 table holds).
func apvStored(t *testing.T, edit func(doc map[string]any)) approvalPacketRow {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/approval-packet.v2/correction_over_threshold.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	doc["tenant_id"] = confTenant
	// the contract fixture names the fintech pack's words; the route test uses neutral ones, which its label set is written for (INV-14)
	doc["action"].(map[string]any)["capability_id"] = "zz.widget_correction"
	doc["eligibility"].(map[string]any)["reason_code"] = "zz.reason.charge_differs_from_widget"
	if edit != nil {
		edit(doc)
	}
	canon, err := crypto.CanonicalJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canon)
	return approvalPacketRow{Hash: "sha256:" + hex.EncodeToString(sum[:]), JSON: string(canon)}
}

func apvSetup(t *testing.T, rows *apvPackets, labels PacketLabels) (http.Handler, *edgetest.Issuer) {
	t.Helper()
	iss := edgetest.NewIssuer(t)
	clk := clock.NewManual(apiEpoch)
	e := sessionEnv(t, iss)
	e[edge.EnvTenants] = confTenant
	h, err := edge.Load(e.get, os.ReadFile, clk, ids.New(clk, nil), []edge.Route{approvalPacketRoute(approvalPacketRouteConfig{Packets: rows, Labels: labels, Timeout: time.Second})})
	if err != nil || h == nil {
		t.Fatalf("edge: %v, %v", h, err)
	}
	return h, iss
}

func apvGet(h http.Handler, authz, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if authz != "" {
		req.Header.Set("Authorization", authz)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const apvPath = "/v1/confirmations/" + apvRequestID + "/packet"

// The approver gets the view of the stored packet: its action, value, reason and safety facts with the pack's labels, the packet's own hash, and nothing of the tenant, the policy or the
// hashes of the binding (A900, REQ-TRU-015). The tenant and the request come from the session and the path only (INV-12).
func TestTheApproverGetsTheViewOfTheStoredPacketWithThePacksLabels(t *testing.T) {
	rows := &apvPackets{found: true, row: apvStored(t, nil)}
	h, iss := apvSetup(t, rows, apvLabelSet())
	rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if rows.tenant != confTenant || rows.id != apvRequestID || rows.calls != 1 || rows.noDL {
		t.Errorf("read for %q %q (%d calls, no deadline %v)", rows.tenant, rows.id, rows.calls, rows.noDL)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("headers %v", rec.Header())
	}
	var got contracts.ApprovalPacketViewV2
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("the answer is not approval-packet-view.v2: %v\n%s", err, rec.Body.String())
	}
	if string(got.PacketHash) != rows.row.Hash || string(got.ConfirmationRequestId) != apvRequestID || string(got.DecisionId) != "dec_9F1" || string(got.ExpiresAt) != "2026-10-01T09:58:00Z" {
		t.Errorf("identity members %+v", got)
	}
	if got.Action.Capability.Label != "Correct a widget" || string(got.Action.Capability.Code) != "zz.widget_correction" || got.Eligibility.Reason.Label != "The charge differs from the widget" ||
		got.Safety.SlotStatus.Label != "Room is held for this correction" || got.Safety.ConnectorTier.Label != "Verified connector" || len(got.Safety.RiskSignals) != 2 ||
		got.Safety.RiskSignals[0].Label != "The payee is new" || got.Safety.RiskSignals[1].Label != "The amount is high" || got.Safety.Delegation == nil ||
		got.Safety.Delegation.ActorKind.Label != "An automated agent asked for this" || got.Safety.Delegation.DelegationId == nil || string(*got.Safety.Delegation.DelegationId) != "dlg_9K2" {
		t.Errorf("labelled members %+v", got)
	}
	for _, banned := range []string{"tenant_id", "correlation_id", "policy", "intent_hash", "params_hash", "plan_hash", "evidence_set_hash", "binding_hash"} {
		if strings.Contains(rec.Body.String(), banned) {
			t.Errorf("the view carries %q", banned)
		}
	}
}

// A packet of no delegation shows none.
func TestAPacketOfNoDelegationShowsNone(t *testing.T) {
	rows := &apvPackets{found: true, row: apvStored(t, func(d map[string]any) { delete(d["safety"].(map[string]any), "delegation") })}
	h, iss := apvSetup(t, rows, apvLabelSet())
	rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "delegation") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// Only the approver role is served: a end-user, ops or audit session, and no session at all, never reach the read (INV-12; the edge's role gate is not the only gate).
func TestOnlyTheApproverRoleReadsAPacket(t *testing.T) {
	for name, tc := range map[string]struct {
		role session.Role
		want int
	}{"end-user": {session.RoleEndUser, http.StatusNotFound}, "ops": {session.RoleOps, http.StatusNotFound}, "audit": {session.RoleAudit, http.StatusNotFound}} {
		t.Run(name, func(t *testing.T) {
			rows := &apvPackets{found: true, row: apvStored(t, nil)}
			h, iss := apvSetup(t, rows, apvLabelSet())
			rec := apvGet(h, confToken(iss, tc.role, "prn_x"), apvPath)
			if code, _ := errBody(t, rec); rec.Code != tc.want || code != "NOT_FOUND_OR_NOT_AUTHORIZED" || rows.calls != 0 {
				t.Errorf("%d %s (reads %d)", rec.Code, rec.Body.String(), rows.calls)
			}
		})
	}
	t.Run("no session", func(t *testing.T) {
		rows := &apvPackets{found: true, row: apvStored(t, nil)}
		h, _ := apvSetup(t, rows, apvLabelSet())
		if rec := apvGet(h, "", apvPath); rec.Code != http.StatusUnauthorized || rows.calls != 0 {
			t.Errorf("%d %s (reads %d)", rec.Code, rec.Body.String(), rows.calls)
		}
	})
}

// A request the tenant does not have, a path that is not a request ID, and a packet that names another tenant all answer the one not-found, byte for byte (REQ-SEC-004).
func TestAMissingPacketAnotherTenantsPacketAndABadIDAreOneNotFound(t *testing.T) {
	other := &apvPackets{found: true, row: apvStored(t, func(d map[string]any) { d["tenant_id"] = "ten_zz" })}
	missing := &apvPackets{}
	var bodies []string
	for name, tc := range map[string]struct {
		rows *apvPackets
		path string
	}{"missing": {missing, apvPath}, "another tenant's": {other, apvPath}, "bad id": {&apvPackets{found: true, row: apvStored(t, nil)}, "/v1/confirmations/cfr_!!/packet"}} {
		h, iss := apvSetup(t, tc.rows, apvLabelSet())
		rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), tc.path)
		code, _ := errBody(t, rec)
		if rec.Code != http.StatusNotFound || code != "NOT_FOUND_OR_NOT_AUTHORIZED" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		bodies = append(bodies, normaliseCorrelation(rec.Body.String()))
	}
	if len(bodies) == 3 && (bodies[0] != bodies[1] || bodies[1] != bodies[2]) {
		t.Errorf("the three answers differ: %q", bodies)
	}
}

func normaliseCorrelation(s string) string {
	var env map[string]map[string]any
	if json.Unmarshal([]byte(s), &env) != nil || env["error"] == nil {
		return s
	}
	env["error"]["correlation_id"] = ""
	b, _ := json.Marshal(env)
	return string(b)
}

// INV-25: the approver is never shown a packet that is not the one that was hashed. A stored hash that is not the hash of the stored text refuses the answer and shows nothing of the packet.
func TestAPacketWhoseHashIsNotItsTextsIsNeverShown(t *testing.T) {
	row := apvStored(t, nil)
	row.Hash = "sha256:" + strings.Repeat("0", 64)
	h, iss := apvSetup(t, &apvPackets{found: true, row: row}, apvLabelSet())
	rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
	if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" || strings.Contains(rec.Body.String(), "widget") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}

// A packet that is not approval-packet.v1 is never shown: an unknown member, an unmasked text, a packet of another request.
func TestAStoredPacketThatIsNotTheContractsIsNeverShown(t *testing.T) {
	for name, edit := range map[string]func(d map[string]any){
		"an unknown member":   func(d map[string]any) { d["binding_hash"] = "sha256:" + strings.Repeat("c", 64) },
		"an unmasked target":  func(d map[string]any) { d["action"].(map[string]any)["target"] = "widget 1234567890" },
		"another request's":   func(d map[string]any) { d["confirmation_request_id"] = "cfr_9ZZ" },
		"a missing next step": func(d map[string]any) { delete(d, "next_step") },
		"a total that is a string": func(d map[string]any) {
			d["value"].(map[string]any)["total"].(map[string]any)["amount_minor"] = "2000000"
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, edit)}, apvLabelSet())
			rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
			if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// Every code is shown with a label from the pack. A code the pack has no label for, and a label that holds a digit run, refuse the whole answer (fail closed; AGENT-13).
func TestACodeWithoutALabelOrWithAnUnmaskedOneRefusesTheAnswer(t *testing.T) {
	for key := range apvLabelSet() {
		t.Run("no label for "+key[0]+" "+key[1], func(t *testing.T) {
			l := apvLabelSet()
			delete(l, key)
			h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, nil)}, l)
			rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
			if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		})
		t.Run("empty label for "+key[0]+" "+key[1], func(t *testing.T) {
			l := apvLabelSet()
			l[key] = ""
			h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, nil)}, l)
			rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
			if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		})
		t.Run("unmasked label for "+key[0]+" "+key[1], func(t *testing.T) {
			l := apvLabelSet()
			l[key] = "Account 1234567890"
			h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, nil)}, l)
			rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
			if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" || strings.Contains(rec.Body.String(), "1234567890") {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// A955: a label is at most the contract's 80 characters. A longer one is never truncated and never shown: the whole answer is INTERNAL_SAFETY_BLOCK with nothing of the label in it. A label of exactly 80
// characters is shown whole, and the bound counts characters, not bytes (JSON Schema maxLength).
func TestAnOverLongLabelRefusesTheAnswerAndIsNeverTruncated(t *testing.T) {
	long := strings.Repeat("Long label ", 9) // 99 characters
	for key := range apvLabelSet() {
		t.Run("81 characters for "+key[0]+" "+key[1], func(t *testing.T) {
			l := apvLabelSet()
			l[key] = strings.Repeat("x", 81)
			h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, nil)}, l)
			rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
			if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" || strings.Contains(rec.Body.String(), "xxx") {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		})
		t.Run("99 characters for "+key[0]+" "+key[1], func(t *testing.T) {
			l := apvLabelSet()
			l[key] = long
			h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, nil)}, l)
			rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
			if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" || strings.Contains(rec.Body.String(), "Long label") {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		})
		t.Run("exactly 80 characters for "+key[0]+" "+key[1], func(t *testing.T) {
			l := apvLabelSet()
			l[key] = strings.Repeat("é", 80) // 160 bytes, 80 characters
			h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, nil)}, l)
			rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), strings.Repeat("é", 80)) {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// A store that fails is DEPENDENCY_UNAVAILABLE and names nothing of the failure; a route with no store or no label source serves nothing.
func TestAFailingStoreIsUnavailableAndAnUnwiredRouteServesNothing(t *testing.T) {
	h, iss := apvSetup(t, &apvPackets{err: errors.New("synthetic store failure with detail")}, apvLabelSet())
	rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
	if code, _ := errBody(t, rec); rec.Code != http.StatusServiceUnavailable || code != "DEPENDENCY_UNAVAILABLE" || strings.Contains(rec.Body.String(), "detail") {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
	h, iss = apvSetup(t, &apvPackets{found: true, row: apvStored(t, nil)}, nil)
	if rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no label source: %d %s", rec.Code, rec.Body.String())
	}
}

// A982, REQ-TRU-015, INV-25: the view shows each part's sign, as the pack declared it and the packet stored it, so the approver can read the total from its parts. A stored packet whose
// part has no sign, or one that is neither add nor subtract, is never shown (fail closed).
func TestTheViewShowsEachPartsSignAndAPacketWithoutOneIsNeverShown(t *testing.T) {
	signs := func(d map[string]any) {
		parts := d["value"].(map[string]any)["derivation"].([]any)
		parts[0].(map[string]any)["op"] = "add"
		parts[1].(map[string]any)["op"] = "subtract"
	}
	h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, signs)}, apvLabelSet())
	rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var view struct {
		Value struct {
			Derivation []map[string]any `json:"derivation"`
		} `json:"value"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Value.Derivation) != 2 || view.Value.Derivation[0]["op"] != "add" || view.Value.Derivation[1]["op"] != "subtract" {
		t.Errorf("the view's derivation %v", view.Value.Derivation)
	}
	for name, edit := range map[string]func(d map[string]any){
		"a part with no sign": func(d map[string]any) {
			signs(d)
			delete(d["value"].(map[string]any)["derivation"].([]any)[1].(map[string]any), "op")
		},
		"a part with an unknown sign": func(d map[string]any) {
			signs(d)
			d["value"].(map[string]any)["derivation"].([]any)[1].(map[string]any)["op"] = "multiply"
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, edit)}, apvLabelSet())
			rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
			if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" {
				t.Errorf("%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

// A1598: the read route serves the view of approval-packet.v1 in which `value` is required, so a version 3 packet that has none is never shown (fail closed) until a view without a value is a contract.
func TestAPacketWithNoValueIsNeverShownByTheViewThatRequiresOne(t *testing.T) {
	h, iss := apvSetup(t, &apvPackets{found: true, row: apvStored(t, func(d map[string]any) { d["schema_version"] = "3.0"; delete(d, "value") })}, apvLabelSet())
	rec := apvGet(h, confToken(iss, session.RoleApprover, "prn_apr"), apvPath)
	if code, _ := errBody(t, rec); rec.Code != http.StatusInternalServerError || code != "INTERNAL_SAFETY_BLOCK" {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}
