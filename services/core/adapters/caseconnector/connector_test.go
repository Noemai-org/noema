package caseconnector_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// held is a SYNTHETIC case system in memory that answers as set and counts its writes.
type held struct {
	mu         sync.Mutex
	writes     int
	record     adapters.CaseRecord
	cases      adapters.CasePage
	evidence   adapters.EvidencePage
	complaints adapters.ComplaintPage
	answer     adapters.WriteResult
	err        error
}

func (h *held) write() adapters.WriteResult {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.writes++
	return h.answer
}
func (h *held) CreateCase(context.Context, adapters.CreateCaseInput) adapters.WriteResult {
	return h.write()
}
func (h *held) RouteCase(context.Context, adapters.RouteCaseInput) adapters.WriteResult {
	return h.write()
}
func (h *held) GetCase(context.Context, string, string) (adapters.CaseRecord, error) {
	return h.record, h.err
}
func (h *held) FindCases(context.Context, adapters.CaseQuery) (adapters.CasePage, error) {
	return h.cases, h.err
}
func (h *held) AppendEvidence(context.Context, adapters.AppendEvidenceInput) adapters.WriteResult {
	return h.write()
}
func (h *held) FindEvidence(context.Context, adapters.RecordQuery) (adapters.EvidencePage, error) {
	return h.evidence, h.err
}
func (h *held) LogComplaint(context.Context, adapters.LogComplaintInput) adapters.WriteResult {
	return h.write()
}
func (h *held) FindComplaints(context.Context, adapters.RecordQuery) (adapters.ComplaintPage, error) {
	return h.complaints, h.err
}

func (h *held) GetEvidence(context.Context, string, string) (adapters.EvidenceRecord, error) {
	return adapters.EvidenceRecord{}, h.err
}
func (h *held) GetComplaint(context.Context, string, string) (adapters.ComplaintRecord, error) {
	return adapters.ComplaintRecord{}, h.err
}

var _ interface {
	adapters.Case
	adapters.CaseRecords
} = (*held)(nil)

func syntheticClock() clock.Clock {
	return clock.NewManual(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
}

func system(h *held) caseconnector.System {
	return caseconnector.System{Case: h, Records: h, Clock: syntheticClock()}
}

func ownCase() adapters.CaseRecord {
	return adapters.CaseRecord{CaseID: caseID, Reference: "CMP-1", Status: "OPEN", IdempotencyKey: key, RouteIdempotencyKey: key, VersionToken: version, CreatedAt: "2026-12-24T08:00:00Z", TenantID: tenant,
		PrincipalID: principal, TransactionRef: subject, Epoch: 2}
}

func wholeHeld() *held {
	return &held{record: ownCase(), cases: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{ownCase()}},
		evidence:   adapters.EvidencePage{Complete: true, Items: []adapters.EvidenceRecord{{AttachmentID: "att_1", CaseID: caseID, IdempotencyKey: key, AttachedAt: "2026-12-24T08:00:00Z", TenantID: tenant}}},
		complaints: adapters.ComplaintPage{Complete: true, Items: []adapters.ComplaintRecord{{ComplaintRef: "cmp_1", CaseID: caseID, IdempotencyKey: key, LoggedAt: "2026-12-24T08:00:00Z", TenantID: tenant}}}}
}

func encoded(t *testing.T, params map[string]any) map[string]caseconnector.Param {
	t.Helper()
	out := map[string]caseconnector.Param{}
	for k, v := range params {
		out[k] = caseconnector.Param(jsonOf(v))
	}
	return out
}

var commandOf = map[string]string{bridge.CapCreateEscalationCase: caseconnector.CommandCreate, bridge.CapRouteToInternalOwner: caseconnector.CommandRoute,
	bridge.CapRecordInvestigationEvidence: caseconnector.CommandEvidence, bridge.CapLogComplaintReference: caseconnector.CommandComplaint}

func find(t *testing.T, h *held, capability, asPrincipal, onSubject, withKey string) (string, string) {
	t.Helper()
	c := system(h).For(asPrincipal, commandOf[capability], encoded(t, paramsOf(capability)), 0)
	raw := c.FindEffect(context.Background(), contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: tenant,
		SubjectRef: contracts.CommonV1ResourceRef(onSubject), IdempotencyKey: contracts.CommonV1IdempotencyKeyId(withKey)})
	var checked contracts.ActionConnectorV1FindEffectResponse
	if err := json.Unmarshal(raw, &checked); err != nil {
		t.Errorf("not an answer of the contract: %s: %v", raw, err)
	}
	var a struct {
		Result string `json:"result"`
		Effect struct {
			Ref string `json:"effect_ref"`
		} `json:"effect"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	return a.Result, a.Effect.Ref
}

// INV-37, INV-12 (REQ-CAP-007): an effect is found only by its key, on the grant's own tenant, principal and subject; everything else is not yet known, and no answer is ever an absence.
func TestFindEffectFindsTheKeyAndNeverProvesAnAbsence(t *testing.T) {
	refs := map[string]string{bridge.CapCreateEscalationCase: "CMP-1", bridge.CapRouteToInternalOwner: "CMP-1", bridge.CapRecordInvestigationEvidence: "att_1", bridge.CapLogComplaintReference: "cmp_1"}
	for _, capability := range capabilities {
		if result, ref := find(t, wholeHeld(), capability, principal, subject, key); result != "FOUND" || ref != refs[capability] {
			t.Errorf("%s: %s %q", capability, result, ref)
		}
		other := "idk_v1_" + strings.Repeat("cd", 32)
		for name, got := range map[string]func() (string, string){
			"another key":       func() (string, string) { return find(t, wholeHeld(), capability, principal, subject, other) },
			"another principal": func() (string, string) { return find(t, wholeHeld(), capability, "usr_200", subject, key) },
			"another subject": func() (string, string) {
				return find(t, wholeHeld(), capability, principal, "sim.transaction:TX2", key)
			},
			"no principal": func() (string, string) { return find(t, wholeHeld(), capability, "", subject, key) },
		} {
			if result, ref := got(); result != "NOT_YET_KNOWN" || ref != "" {
				t.Errorf("%s, %s: %s %q", capability, name, result, ref)
			}
		}
		for name, edit := range map[string]func(*held){
			"nothing there": func(h *held) {
				h.cases.Items, h.evidence.Items, h.complaints.Items, h.record.RouteIdempotencyKey = nil, nil, nil, ""
			},
			"incomplete": func(h *held) {
				h.cases.Complete, h.evidence.Complete, h.complaints.Complete, h.record.RouteIdempotencyKey = false, false, false, ""
			},
			"two of them": func(h *held) {
				h.cases.Items, h.evidence.Items, h.complaints.Items = append(h.cases.Items, h.cases.Items...), append(h.evidence.Items, h.evidence.Items...), append(h.complaints.Items, h.complaints.Items...)
				h.record.RouteIdempotencyKey = ""
			},
			"of another tenant": func(h *held) {
				h.record.TenantID, h.cases.Items[0].TenantID, h.evidence.Items[0].TenantID, h.complaints.Items[0].TenantID = "ten_bb", "ten_bb", "ten_bb", "ten_bb"
			},
			"only the record is of another tenant": func(h *held) {
				h.cases.Items[0].TenantID, h.evidence.Items[0].TenantID, h.complaints.Items[0].TenantID, h.record.RouteIdempotencyKey = "ten_bb", "ten_bb", "ten_bb", ""
			},
			"of another case": func(h *held) {
				h.cases.Items[0].TransactionRef, h.evidence.Items[0].CaseID, h.complaints.Items[0].CaseID, h.record.RouteIdempotencyKey = "sim.transaction:TX2", "case_02", "case_02", ""
			},
			"the record carries another key": func(h *held) {
				h.cases.Items[0].IdempotencyKey, h.evidence.Items[0].IdempotencyKey, h.complaints.Items[0].IdempotencyKey, h.record.RouteIdempotencyKey = other, other, other, other
			},
			"the target is down": func(h *held) { h.err = errors.New("SYNTHETIC outage") },
		} {
			h := wholeHeld()
			edit(h)
			if result, ref := find(t, h, capability, principal, subject, key); result != "NOT_YET_KNOWN" || ref != "" {
				t.Errorf("%s, %s: %s %q; an absence is never proved here", capability, name, result, ref)
			}
		}
	}
}

// REQ-CAP-007: the description is the composition's, and it is refused when it does not name exactly the commands served.
func TestDescribeStatesOnlyWhatTheCompositionStated(t *testing.T) {
	describe := func(records bool, commands ...string) error {
		s := system(&held{})
		if !records {
			s.Records = nil
		}
		for _, c := range commands {
			s.Description.Commands = append(s.Description.Commands, contracts.ActionConnectorV1DescribeResponseCommandsItem{Command: c})
		}
		s.Description.InFlightHorizonSeconds = 7 // SYNTHETIC
		d, err := s.For("", "", nil, 0).Describe(context.Background())
		if err == nil && (d.InFlightHorizonSeconds != 7 || len(d.Commands) != len(commands)) {
			t.Errorf("the description was changed: %+v", d)
		}
		return err
	}
	all := []string{caseconnector.CommandCreate, caseconnector.CommandRoute, caseconnector.CommandEvidence, caseconnector.CommandComplaint}
	if err := describe(true, all...); err != nil {
		t.Errorf("all four: %v", err)
	}
	if err := describe(false, all[:2]...); err != nil {
		t.Errorf("no record half: %v", err)
	}
	for name, err := range map[string]error{"none": describe(true), "one missing": describe(true, all[:3]...), "one twice": describe(true, append(all, all[0])...), "one unknown": describe(true, append(all, "resend")...), "one with no path": describe(false, all...)} {
		if err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func applyTo(t *testing.T, s caseconnector.System, capability string, edit func(*contracts.ActionConnectorV1ApplyRequest)) (string, string, string) {
	t.Helper()
	req := contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: tenant, SubjectRef: subject, Command: commandOf[capability],
		IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key), ExpectedVersion: version, SlotKey: key, Params: encoded(t, paramsOf(capability))}
	edit(&req)
	c := s.For(principal, commandOf[capability], req.Params, time.Second)
	answer, class, raw, _ := c.ApplyReport(context.Background(), req)
	var checked contracts.ActionConnectorV1ApplyResponse
	if err := json.Unmarshal(answer, &checked); err != nil {
		t.Errorf("not an answer of the contract: %s: %v", answer, err)
	}
	var a struct {
		Result string `json:"result"`
		Class  string `json:"transport_class"`
	}
	if err := json.Unmarshal(answer, &a); err != nil {
		t.Fatal(err)
	}
	return a.Result + strings.TrimSuffix(":"+a.Class, ":"), class, raw
}

// REQ-CAP-002: a request the connector was not made for, or cannot make, is refused and no write leaves.
func TestARequestTheConnectorWasNotMadeForIsRefused(t *testing.T) {
	keep := func(*contracts.ActionConnectorV1ApplyRequest) {}
	for name, c := range map[string]struct {
		system     func(*caseconnector.System)
		capability string
		edit       func(*contracts.ActionConnectorV1ApplyRequest)
		raw        string
	}{
		"no clock":          {func(s *caseconnector.System) { s.Clock = nil }, bridge.CapCreateEscalationCase, keep, "CONNECTOR_NOT_CONFIGURED"},
		"no case system":    {func(s *caseconnector.System) { s.Case = nil }, bridge.CapCreateEscalationCase, keep, "NO_ADAPTER_FOR_CAPABILITY"},
		"no evidence half":  {func(s *caseconnector.System) { s.Records = nil }, bridge.CapRecordInvestigationEvidence, keep, "NO_ADAPTER_FOR_CAPABILITY"},
		"no complaint half": {func(s *caseconnector.System) { s.Records = nil }, bridge.CapLogComplaintReference, keep, "NO_ADAPTER_FOR_CAPABILITY"},
		"another command": {nil, bridge.CapCreateEscalationCase, func(r *contracts.ActionConnectorV1ApplyRequest) {
			r.Command, r.Params = caseconnector.CommandComplaint, encoded(t, paramsOf(bridge.CapLogComplaintReference))
		}, "NO_ADAPTER_FOR_CAPABILITY"},
		"another major version": {nil, bridge.CapCreateEscalationCase, func(r *contracts.ActionConnectorV1ApplyRequest) { r.SchemaVersion = "2.0" }, "UNSUPPORTED_CONTRACT_VERSION"},
		"no version to route":   {nil, bridge.CapRouteToInternalOwner, func(r *contracts.ActionConnectorV1ApplyRequest) { r.ExpectedVersion = "none" }, "CONDITIONAL_WRITE_WITHOUT_EXPECTED_VERSION"},
		"an empty version":      {nil, bridge.CapRouteToInternalOwner, func(r *contracts.ActionConnectorV1ApplyRequest) { r.ExpectedVersion = "" }, "CONDITIONAL_WRITE_WITHOUT_EXPECTED_VERSION"},
		"another subject":       {nil, bridge.CapCreateEscalationCase, func(r *contracts.ActionConnectorV1ApplyRequest) { r.SubjectRef = "sim.transaction:TX2" }, "SUBJECT_MISMATCH"},
	} {
		h := wholeHeld()
		h.answer = adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "CMP-1", RawCode: "201"}
		s := system(h)
		if c.system != nil {
			c.system(&s)
		}
		if result, class, raw := applyTo(t, s, c.capability, c.edit); result != "REFUSED" || class != string(adapters.ClassDefect) || raw != c.raw || h.writes != 0 {
			t.Errorf("%s: %s %s %s after %d writes, want REFUSED %s and none", name, result, class, raw, h.writes, c.raw)
		}
	}
}

// A finished case of the planned epoch does not stop a new one, on the old path and on the generic one, and passes no version. Every other status: status_words_test.go. The client of the case
// system knows no such status today, so this one is proved over the port.
func TestParityOfACaseThatIsNoLongerActive(t *testing.T) {
	h := wholeHeld()
	h.cases.Items[0].Status = "CLOSED"
	sys := system(h)
	params := paramsOf(bridge.CapCreateEscalationCase)
	params["epoch"] = int64(2)
	grant := controller.Grant{TenantID: tenant, PrincipalID: principal, TargetRef: subject}
	step := controller.PlanStep{CapabilityID: bridge.CapCreateEscalationCase, Params: params}
	for name, r := range map[string]controller.Revalidator{"old": bridge.CaseRevalidator{Case: h, Records: h},
		"generic": bridge.ConnectorRevalidator{Table: packTable(t), Scope: scopeOf(t, sys), Unread: caseconnector.Unread()}} {
		if got, err := r.Revalidate(context.Background(), grant, step); err != nil || !got.Passed || got.ExpectedFrom != nil {
			t.Errorf("%s: %+v, %v; want a pass with no version", name, got, err)
		}
	}
}

// INV-17, A886: a state that is not the subject's own, or that cannot be read whole, is an error and never a verdict.
func TestTheStateIsTheSubjectsOwnOrAnError(t *testing.T) {
	read := func(s caseconnector.System, capability, asPrincipal, inTenant, onSubject string) error {
		_, err := s.For(asPrincipal, commandOf[capability], encoded(t, paramsOf(capability)), 0).ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state",
			Kind: "request", TenantId: contracts.CommonV1TenantId(inTenant), SubjectRef: contracts.CommonV1ResourceRef(onSubject)})
		return err
	}
	for _, capability := range capabilities {
		if err := read(system(wholeHeld()), capability, principal, tenant, subject); err != nil {
			t.Errorf("%s: %v", capability, err)
		}
		noCase, noClock, noToken := system(wholeHeld()), system(wholeHeld()), wholeHeld()
		noCase.Case, noClock.Clock = nil, nil
		noToken.record.VersionToken = "none"
		cases := map[string]error{
			"no principal": read(system(wholeHeld()), capability, "", tenant, subject), "no tenant": read(system(wholeHeld()), capability, principal, "", subject), "no subject": read(system(wholeHeld()), capability, principal, tenant, ""),
			"another principal": read(system(wholeHeld()), capability, "usr_200", tenant, subject), "another tenant": read(system(wholeHeld()), capability, principal, "ten_bb", subject),
			"another subject": read(system(wholeHeld()), capability, principal, tenant, "sim.transaction:TX2"), "no case system": read(noCase, capability, principal, tenant, subject), "no clock": read(noClock, capability, principal, tenant, subject),
		}
		if capability != bridge.CapCreateEscalationCase {
			cases["a version that reads as none"] = read(system(noToken), capability, principal, tenant, subject)
		}
		for name, err := range cases {
			if err == nil {
				t.Errorf("%s, %s: want an error", capability, name)
			}
		}
	}
	empty := wholeHeld()
	empty.cases.Items = nil
	if read(system(empty), bridge.CapCreateEscalationCase, "", tenant, subject) == nil {
		t.Error("no principal and an empty list: want an error, not an absence")
	}
	noRecords := system(wholeHeld())
	noRecords.Records = nil
	if read(noRecords, bridge.CapLogComplaintReference, principal, tenant, subject) == nil {
		t.Error("a complaint with no complaint half: want an error")
	}
	if _, err := system(wholeHeld()).For(principal, "resend", nil, 0).ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{TenantId: tenant, SubjectRef: subject}); err == nil {
		t.Error("a command that is not served: want an error")
	}
}

// AGENT-08: a connector never sends twice, and one system serves many writes at once without sharing anything between them.
func TestManyWritesAtOnceAreOneCallEach(t *testing.T) {
	h := wholeHeld()
	h.answer = adapters.WriteResult{Class: adapters.ClassTimeout}
	s := system(h)
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, _, _ := applyTo(t, s, capabilities[i%len(capabilities)], func(*contracts.ActionConnectorV1ApplyRequest) {}); got != "TRANSPORT_UNKNOWN:TIMEOUT" {
				t.Errorf("got %s", got)
			}
		}()
	}
	wg.Wait()
	if h.writes != 64 {
		t.Errorf("%d writes for 64 requests", h.writes)
	}
}
