package bridge_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// recorder is a Case that remembers the calls it received and answers as told. It is used only to check what the
// bridge sends and how it reports the answer; how the real adapter behaves under faults is the adapter's own
// contract tests and the end-to-end run against mock-case.
type recorder struct {
	creates []adapters.CreateCaseInput
	routes  []adapters.RouteCaseInput
	write   adapters.WriteResult
	get     adapters.CaseRecord
	getErr  error
	page    adapters.CasePage
	findErr error
	finds   []adapters.CaseQuery
}

func (r *recorder) CreateCase(_ context.Context, in adapters.CreateCaseInput) adapters.WriteResult {
	r.creates = append(r.creates, in)
	return r.write
}
func (r *recorder) RouteCase(_ context.Context, in adapters.RouteCaseInput) adapters.WriteResult {
	r.routes = append(r.routes, in)
	return r.write
}
func (r *recorder) GetCase(context.Context, string, string) (adapters.CaseRecord, error) {
	return r.get, r.getErr
}
func (r *recorder) FindCases(_ context.Context, q adapters.CaseQuery) (adapters.CasePage, error) {
	r.finds = append(r.finds, q)
	return r.page, r.findErr
}

func createReq() controller.DispatchRequest {
	return controller.DispatchRequest{TenantID: "ten_aa", GrantID: "grt_1", PrincipalID: "usr_100", IdempotencyKey: "idk_v1_abc", Attempt: 1,
		CapabilityID: capCreate, TargetRef: "TX1", TimeoutMS: 1500,
		Params: map[string]any{"transaction_ref": "TX1", "reason_code": "CUSTOMER_DISPUTE_UNRECOGNIZED", "created_by_intent": "int_01", "epoch": int64(1)}}
}

func routeReq() controller.DispatchRequest {
	return controller.DispatchRequest{TenantID: "ten_aa", GrantID: "grt_2", PrincipalID: "usr_100", IdempotencyKey: "idk_v1_def", Attempt: 1,
		CapabilityID: capRoute, TargetRef: "sim.transaction:TX1", TimeoutMS: 1500, Params: map[string]any{"case_id": "case_01", "reason_code": "REASON_ONE", "owner_queue": "disputes_l2"},
		ExpectedFrom: []controller.TargetVersion{{ResourceRef: liveTarget, Source: "fin_case_system", VersionToken: "v7"}}}
}

// REQ-EXE-002, REQ-ENV-001: create sends the controller's key, the grant's principal and the plan's parameters, once.
func TestCreateSendsTheKeyThePrincipalAndTheParametersOnce(t *testing.T) {
	r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "CMP-1", RawCode: "201"}}
	got := caseDispatcher{Case: r}.Dispatch(context.Background(), createReq())
	if got.Class != controller.TransportAck2xx || got.ExternalAck != "CMP-1" || got.RawCode != "201" || got.KeyCollision {
		t.Fatalf("result %+v", got)
	}
	if len(r.creates) != 1 || len(r.routes) != 0 {
		t.Fatalf("calls: %d creates, %d routes; want one create", len(r.creates), len(r.routes))
	}
	in := r.creates[0]
	if in.IdempotencyKey != "idk_v1_abc" || in.TenantID != "ten_aa" || in.PrincipalID != "usr_100" || in.TransactionRef != "TX1" ||
		in.ReasonCode != "CUSTOMER_DISPUTE_UNRECOGNIZED" || in.CreatedByIntent != "int_01" || in.Epoch != 1 || in.Timeout != 1500*time.Millisecond {
		t.Fatalf("create input %+v", in)
	}
}

// REQ-EXE-004: a route is a conditional write; it sends the expected version token from the grant.
func TestRouteSendsTheExpectedVersionToken(t *testing.T) {
	r := &recorder{write: adapters.WriteResult{Class: adapters.ClassVersionConflict, RawCode: "409:VERSION_MISMATCH", CurrentVersionToken: "v8"}}
	got := caseDispatcher{Case: r}.Dispatch(context.Background(), routeReq())
	if got.Class != controller.TransportVersionConflict || got.RawCode != "409:VERSION_MISMATCH" {
		t.Fatalf("result %+v", got)
	}
	if len(r.routes) != 1 || r.routes[0].ExpectedVersionToken != "v7" || r.routes[0].CaseID != "case_01" || r.routes[0].OwnerQueue != "disputes_l2" || r.routes[0].TenantID != "ten_aa" {
		t.Fatalf("route input %+v", r.routes)
	}
}

// EC-E06: the key collision flag crosses the bridge, so the controller can raise the security event.
func TestKeyCollisionCrossesTheBridge(t *testing.T) {
	r := &recorder{write: adapters.WriteResult{Class: adapters.ClassRejected4xx, RawCode: "409:IDEMPOTENCY_CONFLICT", KeyCollision: true}}
	if got := (caseDispatcher{Case: r}).Dispatch(context.Background(), createReq()); !got.KeyCollision || got.Class != controller.TransportRejected4xx {
		t.Fatalf("result %+v", got)
	}
}

// Every class the adapter can report is a class the controller knows, and silence stays silence (REQ-EXE-005).
func TestEveryAdapterClassIsAControllerClass(t *testing.T) {
	known := map[controller.TransportClass]bool{}
	for _, c := range []controller.TransportClass{controller.TransportAck2xx, controller.TransportVersionConflict, controller.TransportDuplicate409,
		controller.TransportDuplicateCreate, controller.TransportRejected4xx, controller.TransportTimeout, controller.TransportConnectionReset, controller.TransportServer5xx,
		controller.TransportNoResponse, controller.TransportDefect} {
		known[c] = true
	}
	for _, c := range []adapters.TransportClass{adapters.ClassAck2xx, adapters.ClassVersionConflict, adapters.ClassDuplicate409, adapters.ClassDuplicateCreate, adapters.ClassRejected4xx,
		adapters.ClassTimeout, adapters.ClassConnectionReset, adapters.ClassServer5xx, adapters.ClassNoResponse, adapters.ClassDefect} {
		r := &recorder{write: adapters.WriteResult{Class: c, ExternalAck: "CMP-1"}} // an acknowledgement or a duplicate with no reference is an unknown outcome (REQ-EXE-007)
		got := caseDispatcher{Case: r}.Dispatch(context.Background(), createReq())
		if !known[got.Class] || string(got.Class) != string(c) {
			t.Errorf("adapter class %q became %q", c, got.Class)
		}
	}
}

// REQ-CAP-002, REQ-EXE-004: what has no mapping, or is malformed, makes no call at all.
func TestDefectsMakeNoAdapterCall(t *testing.T) {
	cases := map[string]func(*controller.DispatchRequest){
		"a capability with no adapter": func(r *controller.DispatchRequest) { r.CapabilityID = "fin.cap.transfer_funds" },
		"an unknown parameter on create": func(r *controller.DispatchRequest) {
			r.Params = map[string]any{"transaction_ref": "TX1", "reason_code": "X", "created_by_intent": "i", "epoch": int64(1), "amount_minor": int64(5)}
		},
		"a missing parameter on create":    func(r *controller.DispatchRequest) { delete(r.Params, "reason_code") },
		"an epoch of another integer type": func(r *controller.DispatchRequest) { r.Params["epoch"] = 1 },
		"an epoch with a leading zero":     func(r *controller.DispatchRequest) { r.Params["epoch"] = "01" },
		"an epoch with a sign":             func(r *controller.DispatchRequest) { r.Params["epoch"] = "+1" },
		"a negative epoch string":          func(r *controller.DispatchRequest) { r.Params["epoch"] = "-1" },
		"an epoch with a space":            func(r *controller.DispatchRequest) { r.Params["epoch"] = "1 " },
		"an epoch float string":            func(r *controller.DispatchRequest) { r.Params["epoch"] = "1.0" },
		"an empty epoch string":            func(r *controller.DispatchRequest) { r.Params["epoch"] = "" },
		"an epoch string over the cap":     func(r *controller.DispatchRequest) { r.Params["epoch"] = "9007199254740992" },
		"an epoch string too long":         func(r *controller.DispatchRequest) { r.Params["epoch"] = "00000000000000001" },
	}
	for name, mutate := range cases {
		r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "x"}}
		req := createReq()
		mutate(&req)
		got := caseDispatcher{Case: r}.Dispatch(context.Background(), req)
		if got.Class != controller.TransportDefect || len(r.creates)+len(r.routes) != 0 {
			t.Errorf("%s: result %+v, calls %d", name, got, len(r.creates)+len(r.routes))
		}
	}
	routeCases := map[string]func(*controller.DispatchRequest){
		"a route with no expected version":   func(r *controller.DispatchRequest) { r.ExpectedFrom = nil },
		"a route with an empty version":      func(r *controller.DispatchRequest) { r.ExpectedFrom[0].VersionToken = "" },
		"a route with two expected versions": func(r *controller.DispatchRequest) { r.ExpectedFrom = append(r.ExpectedFrom, r.ExpectedFrom[0]) },
		"a route with an unknown parameter":  func(r *controller.DispatchRequest) { r.Params["priority"] = "HIGH" },
		"a route with no queue":              func(r *controller.DispatchRequest) { delete(r.Params, "owner_queue") },
		"a route with no case":               func(r *controller.DispatchRequest) { delete(r.Params, "case_id") },
	}
	for name, mutate := range routeCases {
		r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "x"}}
		req := routeReq()
		mutate(&req)
		got := caseDispatcher{Case: r}.Dispatch(context.Background(), req)
		if got.Class != controller.TransportDefect || len(r.creates)+len(r.routes) != 0 {
			t.Errorf("%s: result %+v, calls %d", name, got, len(r.creates)+len(r.routes))
		}
	}
}

// liveTarget is the grant's target as the live path issues it: the transaction, never a case (A1315). SYNTHETIC.
const liveTarget = "sim.transaction:TX1"

// ownCase is case_01 as the target holds it for the grant of grant(): the grant's tenant, principal and transaction.
func ownCase(status, version string) adapters.CaseRecord {
	return adapters.CaseRecord{CaseID: "case_01", Status: status, VersionToken: version, TenantID: "ten_aa", PrincipalID: "usr_100", TransactionRef: liveTarget}
}

// ownRow is a case of that grant's own as a list holds it.
func ownRow(status string, epoch int64) adapters.CaseRecord {
	c := ownCase(status, "v1")
	c.Epoch = epoch
	return c
}

func grant() controller.Grant {
	return controller.Grant{TenantID: "ten_aa", PrincipalID: "usr_100", TargetRef: liveTarget}
}

// A1315, REQ-EXE-003, US-19: the route's revalidation reads the plan's case fresh, requires it open or routed and returns its current version token as the version the write is conditional on.
func TestRouteRevalidation(t *testing.T) {
	step := controller.PlanStep{CapabilityID: capRoute, Params: routeReq().Params}
	cases := []struct {
		name    string
		rec     adapters.CaseRecord
		err     error
		passed  bool
		facts   []string
		wantErr bool
	}{
		{"open", ownCase("OPEN", "v7"), nil, true, nil, false},
		{"already routed", ownCase("ROUTED", "v7"), nil, true, nil, false},
		{"version moved since the snapshot is not a change", ownCase("OPEN", "v8"), nil, true, nil, false},
		{"status no longer open or routed", ownCase("CLOSED", "v7"), nil, false, []string{factCaseStatus}, false},
		{"read unavailable", adapters.CaseRecord{}, &adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "503"}, false, nil, true},
	}
	for _, c := range cases {
		got, err := caseRevalidator{Case: &recorder{get: c.rec, getErr: c.err}}.Revalidate(context.Background(), grant(), step)
		if (err != nil) != c.wantErr || got.Passed != c.passed || !sameFacts(got.ChangedFacts, c.facts) {
			t.Errorf("%s: %+v, %v", c.name, got, err)
			continue
		}
		if c.passed && (len(got.ExpectedFrom) != 1 || got.ExpectedFrom[0].VersionToken != c.rec.VersionToken || got.ExpectedFrom[0].ResourceRef != liveTarget) {
			t.Errorf("%s: expected-from %+v, want the case's own version token", c.name, got.ExpectedFrom)
		}
	}
}

// A1315: a case that is not the grant's tenant's, principal's or transaction's own fails revalidation, for every follow-up capability, and the plan must name its case.
func TestAFollowUpWhoseCaseIsNotTheGrantsOwnFailsRevalidation(t *testing.T) {
	for _, cap := range []string{capRoute, capEvidence, capComplaint} {
		step := controller.PlanStep{CapabilityID: cap, Params: map[string]any{"case_id": "case_01"}}
		for name, mutate := range map[string]func(*adapters.CaseRecord){
			"another transaction": func(c *adapters.CaseRecord) { c.TransactionRef = "sim.transaction:TX2" },
			"the bare id":         func(c *adapters.CaseRecord) { c.TransactionRef = "TX1" },
			"another tenant":      func(c *adapters.CaseRecord) { c.TenantID = "ten_bb" },
			"another principal":   func(c *adapters.CaseRecord) { c.PrincipalID = "usr_200" },
			"another case id":     func(c *adapters.CaseRecord) { c.CaseID = "case_02" },
		} {
			rec := ownCase("OPEN", "v7")
			mutate(&rec)
			got, err := caseRevalidator{Case: &recorder{get: rec}, Records: &recordsRecorder{cpage: adapters.ComplaintPage{Complete: true}}}.Revalidate(context.Background(), grant(), step)
			if err == nil || got.Passed {
				t.Errorf("%s, %s: %+v, %v; want an error", cap, name, got, err)
			}
		}
		if _, err := (caseRevalidator{Case: &recorder{get: ownCase("OPEN", "v7")}, Records: &recordsRecorder{}}).Revalidate(context.Background(), grant(),
			controller.PlanStep{CapabilityID: cap, Params: map[string]any{}}); err == nil {
			t.Errorf("%s: a step that names no case revalidated", cap)
		}
	}
}

// The create's revalidation: the dedupe read is scoped to the principal and transaction, and it never concludes
// absence from an incomplete page.
func TestCreateRevalidation(t *testing.T) {
	step := controller.PlanStep{CapabilityID: capCreate, Params: map[string]any{"transaction_ref": liveTarget, "epoch": int64(1)}}
	for name, c := range map[string]struct {
		page   adapters.CasePage
		err    error
		passed bool
		isErr  bool
	}{
		"none exist":                    {page: adapters.CasePage{Complete: true}, passed: true},
		"an open case in this epoch":    {page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{ownRow("OPEN", 1)}}},
		"a routed case in this epoch":   {page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{ownRow("ROUTED", 1)}}},
		"an open case of another epoch": {page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{ownRow("OPEN", 2)}}, passed: true},
		"an incomplete page":            {page: adapters.CasePage{Complete: false}, isErr: true},
		"the read failed":               {err: errors.New("unavailable"), isErr: true},
	} {
		r := &recorder{page: c.page, findErr: c.err}
		got, err := caseRevalidator{Case: r}.Revalidate(context.Background(), grant(), step)
		if (err != nil) != c.isErr || got.Passed != c.passed {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		if len(r.finds) != 1 || r.finds[0].TenantID != "ten_aa" || r.finds[0].PrincipalID != "usr_100" || r.finds[0].TransactionRef != liveTarget {
			t.Errorf("%s: find query %+v", name, r.finds)
		}
	}
	// Stricter than the path this replaced (EXE-16): a create about another transaction than the grant's, and a list that holds a case of somebody else, are errors.
	other := controller.PlanStep{CapabilityID: capCreate, Params: map[string]any{"transaction_ref": "sim.transaction:TX2", "epoch": int64(1)}}
	if got, err := (caseRevalidator{Case: &recorder{page: adapters.CasePage{Complete: true}}}).Revalidate(context.Background(), grant(), other); err == nil || got.Passed {
		t.Errorf("a create about another transaction: %+v, %v", got, err)
	}
	foreign := ownRow("CLOSED", 1)
	foreign.PrincipalID = "usr_200"
	if got, err := (caseRevalidator{Case: &recorder{page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{foreign}}}}).Revalidate(context.Background(), grant(), step); err == nil || got.Passed {
		t.Errorf("a list with another principal's case: %+v, %v", got, err)
	}
	if _, err := (caseRevalidator{Case: &recorder{}}).Revalidate(context.Background(), grant(), controller.PlanStep{CapabilityID: "fin.cap.adjust_balance"}); err == nil {
		t.Error("a capability with no mapping revalidated")
	}
}

// The read-back is complete and names exactly one case of this tenant and key; anything else is an error.
func TestReadCaseByKey(t *testing.T) {
	one := adapters.CaseRecord{CaseID: "case_1", Reference: "CMP-1", Status: "OPEN", OwnerQueue: "DISPUTES", VersionToken: "v3", IdempotencyKey: "idk_v1_k", TenantID: "ten_aa"}
	for name, c := range map[string]struct {
		page adapters.CasePage
		err  error
		ok   bool
	}{
		"exactly one":      {page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{one}}, ok: true},
		"none":             {page: adapters.CasePage{Complete: true}},
		"incomplete":       {page: adapters.CasePage{Complete: false, Items: []adapters.CaseRecord{one}}},
		"two":              {page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{one, one}}},
		"another key":      {page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{{CaseID: "c", VersionToken: "v", IdempotencyKey: "idk_v1_other", TenantID: "ten_aa"}}}},
		"another tenant":   {page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{{CaseID: "c", VersionToken: "v", IdempotencyKey: "idk_v1_k", TenantID: "ten_bb"}}}},
		"no version token": {page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{{CaseID: "c", IdempotencyKey: "idk_v1_k", TenantID: "ten_aa"}}}},
		"the read failed":  {err: &adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "503"}},
	} {
		r := &recorder{page: c.page, findErr: c.err}
		got, err := bridge.CaseReadBack{Case: r}.ReadCaseByKey(context.Background(), "ten_aa", "idk_v1_k")
		if (err == nil) != c.ok {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		if c.ok && (got.CaseID != "case_1" || got.VersionToken != "v3" || got.Reference != "CMP-1") {
			t.Errorf("%s: view %+v", name, got)
		}
		if len(r.finds) != 1 || r.finds[0].IdempotencyKey != "idk_v1_k" || r.finds[0].TenantID != "ten_aa" || r.finds[0].PrincipalID != "" {
			t.Errorf("%s: query %+v, want a scoped find by key only", name, r.finds)
		}
	}
}

// A1303, REQ-EXE-004: the epoch of a create may arrive as the canonical decimal string a plan fact carries it as; it is parsed to the integer the case system takes, up to the cap.
func TestCreateAcceptsTheEpochAsACanonicalDecimalString(t *testing.T) {
	for in, want := range map[string]int64{"0": 0, "1": 1, "42": 42, "9007199254740991": 9007199254740991} {
		r := &recorder{write: adapters.WriteResult{Class: adapters.ClassAck2xx, ExternalAck: "x"}}
		req := createReq()
		req.Params["epoch"] = in
		got := caseDispatcher{Case: r}.Dispatch(context.Background(), req)
		if got.Class != controller.TransportAck2xx || len(r.creates) != 1 || r.creates[0].Epoch != want {
			t.Errorf("epoch %q: result %+v, creates %+v, want one create with epoch %d", in, got, r.creates, want)
		}
	}
}

// Regression, REQ-EXE-003, INV-17, A1303: the plan carries the epoch as a canonical decimal string, and E7 compares the open cases with that epoch, not with 0. An open case of the plan's epoch voids
// the create, one of another epoch does not, and an epoch that cannot be read is an error, never epoch 0.
func TestCreateRevalidationReadsTheEpochAsThePlanCarriesIt(t *testing.T) {
	for name, c := range map[string]struct {
		epoch  any
		held   int64
		passed bool
		isErr  bool
	}{
		"an open case of the plan's epoch":        {epoch: "2", held: 2},
		"an open case of epoch 0, plan epoch 2":   {epoch: "2", held: 0, passed: true},
		"an open case of epoch 0, plan epoch 0":   {epoch: "0", held: 0},
		"the same epoch as an integer":            {epoch: int64(2), held: 2},
		"an epoch with a leading zero":            {epoch: "02", held: 1, isErr: true},
		"an epoch of a type no plan carries":      {epoch: true, held: 1, isErr: true},
		"no epoch in the plan":                    {epoch: nil, held: 1, isErr: true},
		"an open case of epoch 2, plan epoch 200": {epoch: "200", held: 2, passed: true},
	} {
		r := &recorder{page: adapters.CasePage{Complete: true, Items: []adapters.CaseRecord{ownRow("OPEN", c.held)}}}
		step := controller.PlanStep{CapabilityID: capCreate, Params: map[string]any{"transaction_ref": liveTarget, "epoch": c.epoch}}
		got, err := caseRevalidator{Case: r}.Revalidate(context.Background(), grant(), step)
		if (err != nil) != c.isErr || got.Passed != c.passed {
			t.Errorf("%s: %+v, %v; want passed %v, error %v", name, got, err, c.passed, c.isErr)
		}
	}
}
