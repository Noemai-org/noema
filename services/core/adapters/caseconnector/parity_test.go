package caseconnector_test

// EXE-16 (A1860; REQ-EXE-003, REQ-EXE-004, REQ-EXE-006, REQ-EXE-007, REQ-EXE-011; INV-03, INV-07, INV-12, INV-14, INV-17; EC-E03, EC-E06): the generic path does to the case system exactly what the old
// per-capability path does, or refuses earlier. Every difference is listed in this file, with its reason. SYNTHETIC.

import (
	"maps"
	"net/http"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

type script = func(*http.Request, []byte) reply

func fixed(a reply) script { return func(*http.Request, []byte) reply { return a } }

func ackWith(status int, headers map[string]string, edits map[string]any) script {
	return func(r *http.Request, body []byte) reply {
		return reply{status: status, headers: headers, body: recordFor(r, body, edits)}
	}
}

// writeFaults is what the target can do with a write.
func writeFaults() map[string]script {
	return map[string]script{
		"created":                         ackWith(201, nil, nil),
		"ok":                              ackWith(200, nil, nil),
		"replay":                          ackWith(200, map[string]string{"Idempotent-Replay": "true"}, nil),
		"pending":                         fixed(reply{status: 200, body: `{"status":"PENDING"}`}),
		"foreign tenant in the answer":    ackWith(201, nil, map[string]any{"tenant_id": "ten_bb"}),
		"another key in the answer":       ackWith(201, nil, map[string]any{"idempotency_key": "idk_v1_other"}),
		"another case in the answer":      ackWith(201, nil, map[string]any{"case_id": "case_02"}),
		"a time that is not one":          ackWith(201, nil, map[string]any{"created_at": "soon", "attached_at": "soon", "logged_at": "soon"}),
		"garbled":                         fixed(reply{status: 201, body: `{"case_id":`}),
		"an unknown member":               fixed(reply{status: 201, body: `{"surprise":1}`}),
		"empty body":                      fixed(reply{status: 201}),
		"another content type":            ackWith(201, map[string]string{"Content-Type": "text/html"}, nil),
		"truncated":                       fixed(reply{status: 201, body: `{"case_id":"c`, mode: "truncate"}),
		"redirect":                        fixed(reply{status: 302, headers: map[string]string{"Location": "/elsewhere"}}),
		"duplicate create":                fixed(reply{status: 412, body: apiError("PRECONDITION_FAILED", map[string]string{"existing_case_id": "case_09", "existing_version_token": "v1", "existing_complaint_ref": "cmp_9"})}),
		"another precondition":            fixed(reply{status: 412, body: apiError("OTHER", nil)}),
		"key collision":                   fixed(reply{status: 409, body: apiError("IDEMPOTENCY_CONFLICT", nil)}),
		"version conflict":                fixed(reply{status: 409, body: apiError("VERSION_MISMATCH", map[string]string{"current_version_token": "v8"})}),
		"version conflict with no token":  fixed(reply{status: 409, body: apiError("VERSION_MISMATCH", nil)}),
		"conflict with no body":           fixed(reply{status: 409}),
		"bad request":                     fixed(reply{status: 400, body: apiError("VALIDATION_FAILED", nil)}),
		"unauthorised":                    fixed(reply{status: 401}),
		"forbidden":                       fixed(reply{status: 403, body: "<html>"}),
		"not found":                       fixed(reply{status: 404, body: apiError("NOT_FOUND", nil)}),
		"unprocessable":                   fixed(reply{status: 422, body: apiError("X", nil)}),
		"rate limited":                    fixed(reply{status: 429, headers: map[string]string{"Retry-After": "3"}, body: apiError("RATE_LIMITED", nil)}),
		"server error":                    fixed(reply{status: 500}),
		"unavailable":                     fixed(reply{status: 503, body: apiError("UNAVAILABLE", nil)}),
		"timeout":                         fixed(reply{mode: "hang"}),
		"reset":                           fixed(reply{mode: "reset"}),
		"closed with no answer":           fixed(reply{mode: "close"}),
		"server error with a record body": ackWith(500, nil, nil),
	}
}

// Every capability against everything the target can do: the same bytes reach it, once, and the same class, acknowledgement, raw code and collision come back.
func TestParityOfTheWriteAcrossEveryAnswerOfTheTarget(t *testing.T) {
	g := newTarget(t)
	old, generic := bothPaths(t, g)
	seen := map[controller.TransportClass]bool{}
	for _, capability := range capabilities {
		acknowledged := 0
		for name, s := range writeFaults() {
			req := requestOf(capability)
			if name == "timeout" {
				req.TimeoutMS = 700
			}
			a, b := dispatch(g, old, req, s), dispatch(g, generic, req, s)
			if !reflect.DeepEqual(a, b) {
				t.Errorf("%s, %s:\n old     %+v\n generic %+v", capability, name, a, b)
			}
			if len(b.wire) != 1 {
				t.Errorf("%s, %s: %d requests reached the target, want exactly one (AGENT-08)", capability, name, len(b.wire))
			}
			if controller.Classify(a.result) != controller.Classify(b.result) {
				t.Errorf("%s, %s: state %s and %s", capability, name, controller.Classify(a.result), controller.Classify(b.result))
			}
			seen[b.result.Class] = true
			if controller.Classify(b.result) == controller.StateAcknowledged && b.result.ExternalAck != "" {
				acknowledged++
			}
		}
		if acknowledged == 0 {
			t.Errorf("%s: no answer was an acknowledgement, so the parity of one is not proved", capability)
		}
	}
	for _, c := range []controller.TransportClass{controller.TransportAck2xx, controller.TransportVersionConflict, controller.TransportDuplicateCreate, controller.TransportRejected4xx, controller.TransportTimeout,
		controller.TransportConnectionReset, controller.TransportServer5xx, controller.TransportNoResponse} {
		if !seen[c] {
			t.Errorf("no case reached the class %s, so the parity of it is not proved", c)
		}
	}
}

// LISTED DIFFERENCE 1, stricter: an acknowledgement whose reference the contract cannot carry is an outcome that is not known, to be verified by key, instead of an acknowledgement with that text.
func TestAnAcknowledgementWithAReferenceTheContractCannotCarryIsUnknown(t *testing.T) {
	g := newTarget(t)
	old, generic := bothPaths(t, g)
	for _, capability := range capabilities {
		status := 201
		if capability == bridge.CapRouteToInternalOwner {
			status = 200
		}
		s := ackWith(status, nil, map[string]any{"reference": "CMP 1/<b>", "attachment_id": "att 1", "complaint_ref": "cmp 1"})
		a, b := dispatch(g, old, requestOf(capability), s), dispatch(g, generic, requestOf(capability), s)
		if controller.Classify(a.result) != controller.StateAcknowledged || controller.Classify(b.result) != controller.StateOutcomeUnknown || b.result.ExternalAck != "" || !reflect.DeepEqual(a.wire, b.wire) {
			t.Errorf("%s: old %+v, generic %+v", capability, a, b)
		}
	}
}

type paramCase struct {
	name   string
	change func(map[string]any)
	// differs is set where the old path sends and the generic one does not, with the reason.
	differs string
}

func paramCases(capability string) []paramCase {
	set := func(k string, v any) func(map[string]any) { return func(p map[string]any) { p[k] = v } }
	cs := []paramCase{{name: "as planned", change: func(map[string]any) {}}, {name: "an unknown parameter", change: set("amount_minor", int64(5))}, {name: "no parameter", change: func(p map[string]any) { clear(p) }}}
	for k := range paramsOf(capability) {
		optional := k == "owner_queue" && capability == bridge.CapCreateEscalationCase || k == "priority"
		cs = append(cs, paramCase{name: k + " absent", change: func(p map[string]any) { delete(p, k) }}, paramCase{name: k + " empty", change: set(k, "")})
		for kind, v := range map[string]any{"a boolean": true, "null": nil} {
			c := paramCase{name: k + " is " + kind, change: set(k, v)}
			if optional { // LISTED DIFFERENCE 2
				c.differs = "the old path drops an optional value of another type and sends the write without it, although the grant's hash covers the value; the generic path refuses"
			}
			cs = append(cs, c)
		}
		c := paramCase{name: k + " is not UTF-8", change: set(k, "a\xff")}
		if k != "epoch" && k != "payload" { // LISTED DIFFERENCE 3; the old client already refuses such a payload
			c.differs = "the old path sends the text rewritten by the encoder, which is not the value the grant's hash covers; the generic path refuses"
		}
		cs = append(cs, c)
	}
	if capability == bridge.CapCreateEscalationCase {
		for _, e := range []any{"0", int64(0), int64(7), int64(-1), "9007199254740991", "9007199254740992", "01", "+1", "-1", " 1", "1.0", "1e3", "99999999999999999999", 1, 1.0} {
			cs = append(cs, paramCase{name: "epoch " + jsonOf(e) + " " + reflect.TypeOf(e).String(), change: set("epoch", e)})
		}
		cs = append(cs, paramCase{name: "another subject", change: set("transaction_ref", "sim.transaction:TX2"), // LISTED DIFFERENCE 4
			differs: "the old path opens a case about another subject than the grant's; the generic path refuses (A886)"})
	}
	return cs
}

// Every capability against every shape of its parameters. A request that is refused sends nothing on either path; where only the generic path refuses, the case says why.
func TestParityOfTheWriteAcrossItsParameters(t *testing.T) {
	g := newTarget(t)
	old, generic := bothPaths(t, g)
	for _, capability := range capabilities {
		for _, c := range paramCases(capability) {
			req := requestOf(capability)
			c.change(req.Params)
			a, b := dispatch(g, old, req, ackWith(201, nil, nil)), dispatch(g, generic, req, ackWith(201, nil, nil))
			refused := b.result.Class == controller.TransportDefect && len(b.wire) == 0 && b.result.RawCode != ""
			switch {
			case c.differs != "":
				if !refused || len(a.wire) != 1 {
					t.Errorf("%s, %s: listed as stricter (%s) but old %+v, generic %+v", capability, c.name, c.differs, a, b)
				}
			case a.result.Class == controller.TransportDefect: // both refuse; when a request has two faults the raw code may name the other one
				if !refused || len(a.wire) != 0 {
					t.Errorf("%s, %s: old refuses with %+v, generic %+v", capability, c.name, a, b)
				}
			case !reflect.DeepEqual(a, b):
				t.Errorf("%s, %s:\n old     %+v\n generic %+v", capability, c.name, a, b)
			}
		}
	}
}

// The raw code of each single fault is the old one, so a receipt reads the same.
func TestParityOfTheRawCodeOfADefect(t *testing.T) {
	g := newTarget(t)
	old, generic := bothPaths(t, g)
	for _, capability := range append([]string{"fin.cap.transfer_funds"}, capabilities...) {
		for name, change := range map[string]func(*controller.DispatchRequest){
			"unknown parameter": func(r *controller.DispatchRequest) { r.Params["amount_minor"] = int64(5) },
			"missing case":      func(r *controller.DispatchRequest) { delete(r.Params, "case_id"); delete(r.Params, "transaction_ref") },
			"no version":        func(r *controller.DispatchRequest) { r.ExpectedFrom = nil },
			"no timeout":        func(r *controller.DispatchRequest) { r.TimeoutMS = 0 },
			"a negative epoch": func(r *controller.DispatchRequest) {
				if _, ok := r.Params["epoch"]; ok {
					r.Params["epoch"] = int64(-1)
				}
			},
		} {
			req, req2 := requestOf(capability), requestOf(capability)
			change(&req)
			change(&req2)
			a, b := dispatch(g, old, req, ackWith(201, nil, nil)), dispatch(g, generic, req2, ackWith(201, nil, nil))
			if !reflect.DeepEqual(a, b) {
				t.Errorf("%s, %s:\n old     %+v\n generic %+v", capability, name, a, b)
			}
		}
	}
}

// LISTED DIFFERENCE 5, stricter: a request with no key, tenant, principal or target is refused by the generic path before the connector, whatever the capability. The old path refuses the first two in
// the client and does not look at the others where the capability does not send them.
func TestARequestWithNoIdentityIsNeverSent(t *testing.T) {
	g := newTarget(t)
	_, generic := bothPaths(t, g)
	for _, capability := range capabilities {
		for name, change := range map[string]func(*controller.DispatchRequest){
			"key": func(r *controller.DispatchRequest) { r.IdempotencyKey = "" }, "tenant": func(r *controller.DispatchRequest) { r.TenantID = "" },
			"principal": func(r *controller.DispatchRequest) { r.PrincipalID = "" }, "target": func(r *controller.DispatchRequest) { r.TargetRef = "" },
		} {
			req := requestOf(capability)
			change(&req)
			if b := dispatch(g, generic, req, ackWith(201, nil, nil)); b.result.Class != controller.TransportDefect || len(b.wire) != 0 {
				t.Errorf("%s with no %s: %+v", capability, name, b)
			}
		}
	}
}

// readCases is what the target can say at the fresh read. strict names why only the generic path refuses.
type readCase struct {
	caseBody, pageBody reply
	strict             string
}

func readCases() map[string]readCase {
	ok := func(v any) reply { return reply{status: 200, body: jsonOf(v)} }
	page := func(complete bool, next string, items ...map[string]any) reply {
		if items == nil {
			items = []map[string]any{}
		}
		return ok(map[string]any{"items": items, "complete": complete, "next_cursor": next})
	}
	none := page(true, "")
	out := map[string]readCase{
		"open, nothing held":                  {caseBody: ok(aCase(nil)), pageBody: none},
		"routed":                              {caseBody: ok(aCase(map[string]any{"status": "ROUTED", "version_token": "v8"})), pageBody: none},
		"a status outside the client's words": {caseBody: ok(aCase(map[string]any{"status": "CLOSED"})), pageBody: none},
		"a status nobody declared":            {caseBody: ok(aCase(map[string]any{"status": "In progress"})), pageBody: none},
		"no status":                           {caseBody: ok(aCase(map[string]any{"status": ""})), pageBody: none},
		"foreign tenant":                      {caseBody: ok(aCase(map[string]any{"tenant_id": "ten_bb"})), pageBody: none},
		"foreign principal":                   {caseBody: ok(aCase(map[string]any{"principal_id": "usr_200"})), pageBody: none},
		"foreign transaction":                 {caseBody: ok(aCase(map[string]any{"transaction_ref": "sim.transaction:TX2"})), pageBody: none},
		"the bare id of the transaction":      {caseBody: ok(aCase(map[string]any{"transaction_ref": "TX1"})), pageBody: none},
		"another case":                        {caseBody: ok(aCase(map[string]any{"case_id": "case_02"})), pageBody: none},
		"incomplete page":                     {caseBody: ok(aCase(nil)), pageBody: page(false, "next")},
		"a page that contradicts itself":      {caseBody: ok(aCase(nil)), pageBody: page(false, "")},
	}
	for name, r := range map[string]reply{"garbled": {status: 200, body: "{"}, "not found": {status: 404}, "unavailable": {status: 503}, "rate limited": {status: 429}, "forbidden": {status: 403}, "timeout": {mode: "hang"}, "reset": {mode: "reset"}, "closed": {mode: "close"}} {
		out[name] = readCase{caseBody: r, pageBody: r}
		out[name+" at the second read"] = readCase{caseBody: ok(aCase(nil)), pageBody: r}
	}
	for name, edits := range map[string]map[string]any{"an open case of this epoch": nil, "a routed case of this epoch": {"status": "ROUTED"}, "a case in a status nobody declared": {"status": "In progress"}, "a finished case of this epoch": {"status": "CLOSED"}, "an open case of another epoch": {"epoch": 1}} {
		out[name] = readCase{caseBody: ok(aCase(nil)), pageBody: page(true, "", aCase(edits))}
	}
	for name, edits := range map[string]map[string]any{"tenant": {"tenant_id": "ten_bb"}, "principal": {"principal_id": "usr_200"}, "transaction": {"transaction_ref": "sim.transaction:TX2"}} {
		edits = maps.Clone(edits)
		edits["epoch"] = 1
		out["a row of a foreign "+name] = readCase{caseBody: ok(aCase(nil)), pageBody: page(true, "", aCase(edits)), // LISTED DIFFERENCE 6
			strict: "the target listed a case that is not the subject's; the old path skips it and concludes absence, the generic path does not trust the page"}
	}
	return out
}

// Every capability with a fresh read, against everything the target can say: the same reads, the same verdict, the same changed facts and the same error or refusal. The epoch is given to both as the
// text a plan carries (A1303) and as an integer.
func TestParityOfTheRevalidationAcrossEveryAnswerOfTheTarget(t *testing.T) {
	g := newTarget(t)
	old, generic := bothPaths(t, g)
	passed, voided, failed := 0, 0, 0
	for _, capability := range capabilities {
		for name, c := range readCases() {
			s := readScript(capability, c)
			params := paramsOf(capability)
			a, b := revalidate(g, old, capability, params, s), revalidate(g, generic, capability, params, s)
			if _, ok := params["epoch"]; ok {
				params["epoch"] = int64(2)
				if a2, b2 := revalidate(g, old, capability, params, s), revalidate(g, generic, capability, params, s); !reflect.DeepEqual(a, a2) || !reflect.DeepEqual(b, b2) {
					t.Errorf("%s, %s: the epoch as an integer reads otherwise than as text:\n old     %+v %+v\n generic %+v %+v", capability, name, a, a2, b, b2)
				}
			}
			if c.strict != "" && capability == bridge.CapCreateEscalationCase {
				if !a.passed || !b.failed || b.passed || !reflect.DeepEqual(a.wire, b.wire) {
					t.Errorf("%s, %s: listed as stricter (%s) but old %+v, generic %+v", capability, name, c.strict, a, b)
				}
				continue
			}
			if !reflect.DeepEqual(a, b) {
				t.Errorf("%s, %s:\n old     %+v\n generic %+v", capability, name, a, b)
			}
			switch {
			case b.failed:
				failed++
			case b.passed:
				passed++
			default:
				voided++
			}
		}
	}
	if passed == 0 || voided == 0 || failed == 0 {
		t.Errorf("the cases reached %d passes, %d changes and %d errors; each must be reached", passed, voided, failed)
	}
}

// readScript answers the reads of a capability: the case, then the list. The list of a complaint holds a complaint where the list of a create holds a case.
func readScript(capability string, c readCase) script {
	return func(r *http.Request, _ []byte) reply {
		switch {
		case r.URL.Path == "/v1/cases/"+caseID:
			return c.caseBody
		case r.URL.Path == "/v1/complaints" && c.pageBody.status == 200 && len(c.pageBody.body) > 200:
			return reply{status: 200, body: jsonOf(map[string]any{"items": []any{aComplaint()}, "complete": true, "next_cursor": ""})}
		}
		return c.pageBody
	}
}

// The epoch of the generic path is the plan's, as text or as an integer, and one that cannot be read is an error, never epoch 0.
func TestTheGenericRevalidationReadsTheEpochAsThePlanCarriesIt(t *testing.T) {
	g := newTarget(t)
	_, generic := bothPaths(t, g)
	s := fixed(reply{status: 200, body: jsonOf(map[string]any{"items": []any{aCase(nil)}, "complete": true, "next_cursor": ""})}) // an open case of epoch 2
	for name, c := range map[string]struct {
		epoch          any
		passed, failed bool
	}{"text": {epoch: "2"}, "integer": {epoch: int64(2)}, "another epoch": {epoch: "3", passed: true}, "epoch 0": {epoch: "0", passed: true}, "a leading zero": {epoch: "02", failed: true}, "null": {epoch: nil, failed: true}, "empty": {epoch: "", failed: true}} {
		params := paramsOf(bridge.CapCreateEscalationCase)
		params["epoch"] = c.epoch
		got := revalidate(g, generic, bridge.CapCreateEscalationCase, params, s)
		if got.passed != c.passed || got.failed != c.failed || (!c.passed && !c.failed && !reflect.DeepEqual(got.changed, []string{bridge.FactOpenCases})) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// LISTED DIFFERENCE 7, stricter: a plan step the dispatch would refuse after the grant is spent (an unknown parameter, another subject, no readable epoch) is already void at the revalidation.
func TestAStepThatCannotBeWrittenDoesNotRevalidate(t *testing.T) {
	g := newTarget(t)
	_, generic := bothPaths(t, g)
	s := readScript("", readCase{caseBody: reply{status: 200, body: jsonOf(aCase(nil))}, pageBody: reply{status: 200, body: `{"items":[],"complete":true,"next_cursor":""}`}})
	for _, capability := range capabilities {
		for name, change := range map[string]func(map[string]any){
			"unknown parameter": func(p map[string]any) { p["amount_minor"] = int64(1) },
			"another subject or no case": func(p map[string]any) {
				p["transaction_ref"] = "sim.transaction:TX2"
				if capability != bridge.CapCreateEscalationCase {
					clear(p)
				}
			},
		} {
			params := paramsOf(capability)
			change(params)
			if got := revalidate(g, generic, capability, params, s); !got.failed || got.passed || len(got.wire) != 0 {
				t.Errorf("%s, %s: %+v; want an error before any read", capability, name, got)
			}
		}
	}
}
