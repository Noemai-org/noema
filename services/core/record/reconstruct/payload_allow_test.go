package reconstruct

// REC-19 (A1110, A1114; REQ-AUD-003, REQ-AUD-004, REQ-AUD-008, REQ-VER-007; INV-12, INV-14, AGENT-15): the reconstruction view serves the payload of an event under its contract, built
// member by member from an allow-list that is checked here against record-event.v4.json, never by returning the stored JSON. SYNTHETIC data only (AGENT-25).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// --- the contract, read from the schema files -------------------------------------------------------------------------------------------------------------------------------------

type schemaSet map[string]map[string]any

func loadSchemas(t *testing.T) schemaSet {
	t.Helper()
	return schemaSet{}
}

func (s schemaSet) file(t *testing.T, name string) map[string]any {
	t.Helper()
	if d, ok := s[name]; ok {
		return d
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", name))
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&d); err != nil {
		t.Fatal(err)
	}
	s[name] = d
	return d
}

// deref follows $ref (a whole file, or #/$defs/<name> of this or another file) to the schema it names and returns it with the file it lives in.
func (s schemaSet) deref(t *testing.T, node map[string]any, cur string) (map[string]any, string) {
	t.Helper()
	for {
		ref, ok := node["$ref"].(string)
		if !ok {
			return node, cur
		}
		file, frag := cur, ref
		if !strings.HasPrefix(ref, "#") {
			u, f, _ := strings.Cut(ref, "#")
			file, frag = u[strings.LastIndex(u, "/")+1:], "#"+f
		}
		doc := s.file(t, file)
		next := doc
		if rest := strings.TrimPrefix(frag, "#"); rest != "" {
			for _, p := range strings.Split(strings.Trim(rest, "/"), "/") {
				m, ok := next[p].(map[string]any)
				if !ok {
					t.Fatalf("$ref %s does not resolve at %s", ref, p)
				}
				next = m
			}
		}
		node, cur = next, file
	}
}

// shapeOf normalises a schema node into the shape the core checks a member by.
func (s schemaSet) shapeOf(t *testing.T, node map[string]any, cur string) shape {
	t.Helper()
	node, cur = s.deref(t, node, cur)
	if text, ok := shownText(node); ok { // ShownText (minor 4.14): a whole money string or a text with no digit run, which is the guard's one rule for a claim
		out := s.shapeOf(t, text, cur)
		if len(out.pats) != 1 || !strings.HasPrefix(answerPattern(t, "found"), strings.TrimSuffix(out.pats[0], `[\s\S]*$`)) {
			t.Fatalf("the text of a claim is checked by %q, which is not the first of the two digit rules", out.pats)
		}
		out.text, out.pats = textClaim, nil
		return out
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		alts, ok := node[k].([]any)
		if !ok {
			continue
		}
		var out shape
		for _, a := range alts {
			alt := s.shapeOf(t, a.(map[string]any), cur)
			switch {
			case alt.kind == "null":
				out.nullable = true
			case out.kind == "" || out.kind == alt.kind:
				if out.kind == "" {
					out.kind = alt.kind
				}
				out.pats = append(out.pats, alt.pats...)
				out.enum = append(out.enum, alt.enum...)
			default:
				t.Fatalf("an alternative of kind %s beside %s is not modelled", alt.kind, out.kind)
			}
		}
		return out
	}
	if c, ok := node["const"].(string); ok && node["type"] == nil { // a string constant is a one-value enum (to_status of GrantVoidedPayload, minor 4.5)
		return shape{kind: "string", enum: []string{c}}
	}
	out := shape{kind: node["type"].(string)}
	if p, ok := node["pattern"].(string); ok {
		out.pats = []string{p}
	}
	out.text = textRuleOf(t, node)
	if out.text == textDigits || out.text == textMasked {
		out.pats = nil // the pattern has a lookahead, which RE2 cannot read: the rule stands for it (payload_text_test.go holds the two together)
	}
	if v, ok := node["minLength"].(json.Number); ok {
		n, _ := v.Int64()
		out.minLen = int(n)
	}
	if v, ok := node["maxItems"].(json.Number); ok {
		n, _ := v.Int64()
		out.maxItems, out.empty = int(n), n == 0
	}
	if v, ok := node["maxLength"].(json.Number); ok { // changed_fact (minor 4.5, A1202)
		n, _ := v.Int64()
		out.maxLen = int(n)
	}
	if e, ok := node["enum"].([]any); ok {
		for _, v := range e {
			out.enum = append(out.enum, v.(string))
		}
	}
	if v, ok := node["minimum"].(json.Number); ok {
		out.lo, _ = v.Int64()
	}
	if v, ok := node["maximum"].(json.Number); ok {
		out.hi, _ = v.Int64()
		out.hasHi = true
	}
	if it, ok := node["items"].(map[string]any); ok {
		sh := s.shapeOf(t, it, cur)
		out.items = &sh
	}
	out.unique, _ = node["uniqueItems"].(bool)
	if v, ok := node["minItems"].(json.Number); ok { // rule_ids and reason_codes (minor 4.10, A1593)
		n, _ := v.Int64()
		out.minItems = int(n)
	}
	if props, ok := node["properties"].(map[string]any); ok && out.kind == "object" {
		out.members = map[string]shape{}
		for k, v := range props {
			out.members[k] = s.shapeOf(t, v.(map[string]any), cur)
		}
		for _, r := range node["required"].([]any) {
			out.required = append(out.required, r.(string))
		}
	}
	return out
}

func normalised(sh shape) shape {
	sh.pats = append([]string(nil), sh.pats...)
	sort.Strings(sh.pats)
	sh.enum = append([]string(nil), sh.enum...)
	sort.Strings(sh.enum)
	sh.required = append([]string(nil), sh.required...)
	sort.Strings(sh.required)
	sh.res = nil
	if sh.items != nil {
		it := normalised(*sh.items)
		sh.items = &it
	}
	if sh.members != nil {
		m := map[string]shape{}
		for k, v := range sh.members {
			m[k] = normalised(v)
		}
		sh.members = m
	}
	if len(sh.pats) == 0 {
		sh.pats = nil
	}
	if len(sh.enum) == 0 {
		sh.enum = nil
	}
	if len(sh.required) == 0 {
		sh.required = nil
	}
	return sh
}

func normalisedCond(c *conditional) *conditional {
	if c == nil {
		return nil
	}
	out := *c
	out.members = append([]string(nil), c.members...)
	sort.Strings(out.members)
	return &out
}

func keysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// defNamed is the definition of record-event.v4.json with that name.
func defNamed(t *testing.T, s schemaSet, name string) map[string]any {
	t.Helper()
	defs, _ := s.file(t, "record-event.v4.json")["$defs"].(map[string]any)
	d, ok := defs[name].(map[string]any)
	if !ok {
		t.Fatalf("record-event.v4.json has no definition %s", name)
	}
	return d
}

// REQ-AUD-004, A1110, AGENT-15, INV-14: the allow-list is the contract. For every event type and every form, the member names, the required members, the shape of every member (type,
// pattern, enum, bounds, items, the nested document of a verdict) and the one conditional rule are those of the definition in record-event.v4.json, and a definition that is not in the table is a
// definition the view would never serve: both directions fail.
func TestTheAllowListEqualsTheContractDefinitionsOfEveryEventType(t *testing.T) {
	s := loadSchemas(t)
	used := map[string]string{}
	for et, forms := range payloadAllow {
		for _, f := range forms {
			if prev, dup := used[f.def]; dup {
				t.Errorf("%s and %s are served from the same definition %s", prev, et, f.def)
			}
			used[f.def] = et
			def := defNamed(t, s, f.def)
			props, _ := def["properties"].(map[string]any)
			if got, want := keysOf(f.members), keysOf(props); !reflect.DeepEqual(got, want) {
				t.Errorf("%s (%s): the allow-list holds %v, the contract defines %v", et, f.def, got, want)
				continue
			}
			var req []string
			for _, r := range def["required"].([]any) {
				req = append(req, r.(string))
			}
			sort.Strings(req)
			got := append([]string(nil), f.required...)
			sort.Strings(got)
			if !reflect.DeepEqual(got, req) {
				t.Errorf("%s (%s): required %v in the allow-list, %v in the contract", et, f.def, got, req)
			}
			for name, want := range props {
				have := normalised(f.members[name])
				contract := normalised(s.shapeOf(t, want.(map[string]any), "record-event.v4.json"))
				if !reflect.DeepEqual(have, contract) {
					t.Errorf("%s (%s).%s: the allow-list's shape %+v is not the contract's %+v", et, f.def, name, have, contract)
				}
			}
			if !strings.Contains(def["description"].(string), et) {
				t.Errorf("%s: the description of %s does not name the event type", et, f.def)
			}
			// The one conditional rule of a payload (PostRemedyWatchClosedPayload, A1133): with the result LATE_SUCCESS the incident and the evidence hash are required, otherwise both are refused.
			var want *conditional
			if cond, ok := def["if"].(map[string]any); ok {
				when := keysOf(cond["properties"].(map[string]any))[0]
				want = &conditional{when: when, value: cond["properties"].(map[string]any)[when].(map[string]any)["const"].(string)}
				requires, refuses := def["then"].(map[string]any), def["else"].(map[string]any)
				if _, inverse := refuses["required"]; inverse { // SlaEvaluatedPayload (A1862): the times are refused with NOT_STARTED and required otherwise, and elapsed is 0 with it
					requires, refuses = refuses, requires
					want.unless = true
					for name, v := range refuses["properties"].(map[string]any) {
						if v.(map[string]any)["const"] != json.Number("0") || want.zero != "" {
							t.Errorf("%s (%s): a rule on %s that the core does not model", et, f.def, name)
						}
						want.zero = name
					}
				}
				var thenReq, elseRefused []string
				for _, r := range requires["required"].([]any) {
					thenReq = append(thenReq, r.(string))
				}
				for _, alt := range refuses["not"].(map[string]any)["anyOf"].([]any) {
					for _, r := range alt.(map[string]any)["required"].([]any) {
						elseRefused = append(elseRefused, r.(string))
					}
				}
				sort.Strings(thenReq)
				sort.Strings(elseRefused)
				if !reflect.DeepEqual(thenReq, elseRefused) {
					t.Errorf("%s (%s): the members the contract requires with %s (%v) are not the members it refuses otherwise (%v)", et, f.def, want.value, thenReq, elseRefused)
				}
				want.members = thenReq
			}
			if !reflect.DeepEqual(normalisedCond(f.cond), normalisedCond(want)) {
				t.Errorf("%s (%s): conditional %+v in the allow-list, %+v in the contract", et, f.def, f.cond, want)
			}
		}
	}
	// The other direction: every payload definition of the contract is served (a union has no members of its own: its alternatives are).
	defs := s.file(t, "record-event.v4.json")["$defs"].(map[string]any)
	for name, d := range defs {
		if !strings.HasSuffix(name, "Payload") {
			continue
		}
		if _, ok := d.(map[string]any)["anyOf"]; ok {
			continue
		}
		if _, ok := used[name]; !ok {
			t.Errorf("record-event.v4.json defines %s and no event type of the allow-list is served from it", name)
		}
	}
	for et, name := range map[string]string{"VERIFICATION_READ": "VerificationReadServedPayload", "TRUST_REFUSED": "TrustRefusedServedPayload", "EXPLANATION_RENDERED": "ExplanationRenderedServedPayload"} {
		var alts, have []string
		for _, a := range defNamed(t, s, name)["anyOf"].([]any) {
			alts = append(alts, strings.TrimPrefix(a.(map[string]any)["$ref"].(string), "#/$defs/"))
		}
		for i, f := range payloadAllow[et] {
			have = append(have, f.def)
			if last := i == len(payloadAllow[et])-1; last != (f.when == "") { // the form with no selector is the default, so it is the last and the only one
				t.Errorf("%s: form %d (%s) has the selector %q", et, i, f.def, f.when)
			}
		}
		sort.Strings(alts)
		sort.Strings(have)
		if !reflect.DeepEqual(alts, have) {
			t.Errorf("%s is served in the forms %v, the contract's union is %v", et, have, alts)
		}
	}
}

// A1110: an event type with no contract-defined payload serves none. Every event type the projection knows and the contract gives no payload to is absent from the table.
func TestAnEventTypeWithNoContractPayloadHasNoEntryInTheAllowList(t *testing.T) {
	for _, et := range []string{"EVIDENCE_READ", "DECISION_MADE", "INTENT_PROPOSED", "CANDIDATES_RESOLVED", "SESSION_VALIDATED", "INPUT_RECEIVED", "GRANT_ISSUED",
		"APPROVAL_PACKET_ISSUED", "CALLBACK_DELIVERED", "WATCH_CHECKED", "WATCH_CLOSED", "SECURITY_EVENT"} {
		if _, ok := payloadAllow[et]; ok {
			t.Errorf("%s has an entry in the payload allow-list and no payload definition in the contract", et)
		}
		if out, defined := servePayload(et, map[string]any{"note": "x"}); defined || out.payload != nil {
			t.Errorf("%s served a payload", et)
		}
	}
	if n := len(payloadAllow); n != 34 { // 22 to 24: CIRCUIT_STATE_CHANGED joined at record-event 4.8 (A1548), TRIPWIRE_FIRED at 4.9 (A1768); 24 to 25: POLICY_EVALUATED at 4.10 (A1593); 25 to 26: TRUST_REFUSED at 4.11 (A205); 26 to 27: SLA_EVALUATED at 4.12 (A1862); 27 to 28: HANDOFF_OPENED at 4.13 (A1891); 28 to 31: PLAN_CREATED, CONFIRMATION_RECEIVED and EXPLANATION_RENDERED at 4.14; 31 to 32: POLICY_NO_RULE_MATCHED at 4.14 (A2303); 32 to 33: HOLD_DECISION_RECORDED at 4.19 (O9)
		t.Errorf("the allow-list serves %d event types; the contract defines the payload of 33", n)
	}
}

// --- builders of valid stored payloads --------------------------------------------------------------------------------------------------------------------------------------------

func jn(s string) json.Number { return json.Number(s) }

const (
	tsA      = "2026-12-10T09:00:01Z"
	tsB      = "2026-12-10T09:30:00Z"
	digestA  = "sha256:abababababababababababababababababababababababababababababababab"
	idemKey  = "idk_v1_cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd"
	slotKeyA = "synth.slot.original_effect:synth.target:TX1"
	capA     = "synth.cap.apply_effect"
	refA     = "synth.target:TX0001"
)

var verifierReasons = []string{"PREDICATE_TRUE", "VERIFIED_ABSENT", "PREDICATE_FALSE", "POSTCONDITION_UNVERIFIED", "PENDING_CONDITION", "READS_EXHAUSTED", "INCOMPLETE_READ", "MALFORMED_READ", "READ_REFUSED",
	"INCONSISTENT_EVIDENCE", "PREDICATE_UNKNOWN", "NOT_QUERYABLE_BY_KEY", "RECEIPT_UNVERIFIABLE", "WATCH_UNUSABLE"}

func slotMembers() map[string]any {
	return map[string]any{"slot_key": slotKeyA, "slot_epoch": jn("1"), "grant_id": "grt_synth0001", "capability_id": capA}
}

func with(m map[string]any, kv ...any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	for i := 0; i < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func without(m map[string]any, names ...string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	for _, n := range names {
		delete(out, n)
	}
	return out
}

var meter = map[string]any{"decision_id": "dec_synth0001", "unit": "XTS", "magnitude": jn("500"), "used_magnitude": jn("500"), "limit_magnitude": jn("9000")}

func verdictDoc() map[string]any {
	return map[string]any{"verdict": "ACHIEVED", "verdict_id": "ver_synth0001", "receipt_id": "rcp_synth0001", "evidence_reads": []any{"evr_synth0001", "evr_synth0002"}, "predicate_result": true, "verified_at": tsA}
}

// validPayloads is, for every event type of the allow-list, a stored payload that satisfies the contract of its event type.
func validPayloads() map[string]map[string]any {
	return map[string]map[string]any{
		"EFFECT_SLOT_RESERVED":   slotMembers(),
		"EFFECT_SLOT_DISPATCHED": slotMembers(),
		"EFFECT_SLOT_APPLIED":    with(slotMembers(), "finding_id", "fnd_synth0001"),
		"EFFECT_SLOT_UNKNOWN":    slotMembers(),
		"EFFECT_SLOT_RELEASED": {"slot_key": slotKeyA, "slot_epoch": jn("1"), "capability_id": capA, "grant_id": "grt_synth0002", "decision_id": "dec_synth0001",
			"finding_id": "fnd_synth0001"},
		"CONNECTOR_QUALIFIED": {"connector_id": "synth-core", "command": "synth.cap.apply_effect", "tier": "A", "qualified_at": tsA, "valid_until": tsB, "qualification_hash": digestA},
		"CIRCUIT_STATE_CHANGED": {"capability_id": capA, "from_state": "CLOSED", "to_state": "OPEN", "reason": "ERROR_RATE_REACHED",
			"window_calls": jn("4"), "window_failures": jn("2")},
		"TRIPWIRE_FIRED": {"rule_id": "synth.stale_burst", "signal": "STALE_VERSION_REJECTIONS", "scope_kind": "CAPABILITY", "scope_ref": capA, "rules_hash": digestA},
		"POLICY_EVALUATED": {"policy_id": "synth.pol", "policy_version": "synth.pol@3.1", "rule_ids": []any{"synth.pol.default.permit_reads", "synth.pol.tenant.hold"},
			"reason_codes": []any{"NOT_AUTHORIZED", "synth.reason.hold"}},
		"SLA_EVALUATED":          {"clock_id": "synth.clock.window", "label": "SYNTHETIC", "phase": "AT_RISK", "started_at": jn("1000"), "deadline_at": jn("260200"), "elapsed": jn("259000"), "remaining": jn("200")},
		"HANDOFF_OPENED":         {"handoff_ref": "hof_synth0001"},
		"POLICY_NO_RULE_MATCHED": {"policy_id": "synth.pol", "policy_version": "synth.pol@3.1"},
		"CONNECTION_CHANGED":     {"event": "CONNECTION_COMPLETED", "connection_ref": "cnx_synth0001", "invitation_ref": "inv_synth0001", "before": "invited", "after": "connected"},
		"HOLD_DECISION_RECORDED": {"hold_ref": "hld_synth0001", "hold_version": "hvsyntheticaaaaaaaaaaaa", "decision": "OVERRIDE", "reason_hash": digestA, "reason_masked": "Checked by hand.", "evidence_hash": digestA, "policy_version": "synth.pol@3.1"},
		"PLAN_CREATED":           planPayload(),
		"CONFIRMATION_RECEIVED":  confirmationPayload(),
		"EXPLANATION_RENDERED":   explanationPayload(),
		"TRUST_REFUSED":          {"decision_id": "dec_synth0001", "reason_codes": []any{"NOT_AUTHORIZED"}},
		"WORK_ORDER_ISSUED": {"grant_id": "grt_synth0002", "capability_id": capA, "connector_id": "synth-core", "tier": "C", "slot_key": slotKeyA,
			"slot_epoch": jn("1")},
		"EXPOSURE_RESERVED": meter,
		"EXPOSURE_RELEASED": with(meter, "reason", "WATCH_CLOSED"),
		"EXPOSURE_RECORDED": with(meter, "incident_id", "inc_synth0001"),
		"POST_REMEDY_WATCH_OPENED": {"post_remedy_watch_id": "prw_synth0001", "decision_id": "dec_synth0001", "slot_key": slotKeyA, "grant_id": "grt_synth0001",
			"opens_at": tsA, "closes_at": tsB},
		"POST_REMEDY_WATCH_CLOSED": {"post_remedy_watch_id": "prw_synth0001", "decision_id": "dec_synth0001", "slot_key": slotKeyA, "closed_at": tsB, "result": "LATE_SUCCESS",
			"incident_id": "inc_synth0001", "evidence_hash": digestA},
		"INCIDENT_OPENED": {"incident_id": "inc_synth0001", "decision_id": "dec_synth0001", "slot_key": slotKeyA, "unit": "synth.unit.points", "magnitude": jn("500"),
			"opened_at": tsB, "kind": "LATE_SUCCESS"},
		"DISPATCH_ATTEMPTED":  {"idempotency_key": idemKey, "attempt": jn("1"), "params_hash": digestA, "capability": capA, "target_ref": refA},
		"GRANT_SPENT":         {"grant_id": "grt_synth0001", "idempotency_key": idemKey, "attempt": jn("1")},
		"RECEIPT":             {"receipt_id": "rcp_synth0001", "grant_id": "grt_synth0001", "attempt": jn("1"), "idempotency_key": idemKey},
		"VERIFICATION_READ":   {"receipt_id": "rcp_synth0001", "verdict_id": "ver_synth0001", "attempt": jn("1"), "page": jn("1"), "status": "OK", "read_at": tsA},
		"VERDICT":             {"reason": "PREDICATE_TRUE", "verification_id": "vrf_synth0001", "verdict": verdictDoc()},
		"WATCH_CREATED":       {"watch_id": "wat_synth0001", "verdict_id": "ver_synth0001", "next_check_at": tsA, "deadline_at": tsB},
		"RECOVERY_REQUESTED":  {"recovery_request_id": "rrq_synth0001", "verdict_id": "ver_synth0001", "reason": "PREDICATE_FALSE"},
		"REVALIDATION_FAILED": {"reason": "CONNECTOR_TIER_INSUFFICIENT", "capability_id": capA, "policy_version": "synth.policy@1.0"},
		"GRANT_VOIDED":        {"grant_id": "grt_synth0001", "reason": "BINDING_MISMATCH", "from_status": "ISSUED", "to_status": "VOID", "refusal_reason": "CONNECTOR_TIER_INSUFFICIENT", "capability_id": capA},
	}
}

// expected is what the view serves for validPayloads: the same members, integers as int64.
func expectedServed(p map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range p {
		switch x := v.(type) {
		case json.Number:
			n, _ := x.Int64()
			out[k] = n
		case map[string]any:
			out[k] = expectedServed(x)
		case []any:
			items := make([]any, 0, len(x))
			for _, item := range x {
				items = append(items, expectedServed(map[string]any{"item": item})["item"])
			}
			out[k] = items
		default:
			out[k] = v
		}
	}
	return out
}

// A1110: every valid stored payload of every event type is served whole, as the contract defines it (integers as integers).
func TestAValidStoredPayloadOfEveryEventTypeIsServedWhole(t *testing.T) {
	valid := validPayloads()
	if len(valid) != len(payloadAllow) {
		t.Fatalf("%d valid payloads for %d served event types", len(valid), len(payloadAllow))
	}
	for et, stored := range valid {
		out, defined := servePayload(et, stored)
		if !defined || out.omitted || out.dropped != 0 {
			t.Errorf("%s: defined %v, omitted %v, dropped %d", et, defined, out.omitted, out.dropped)
			continue
		}
		if want := expectedServed(stored); !reflect.DeepEqual(out.payload, want) {
			t.Errorf("%s: served %v, want %v", et, out.payload, want)
		}
	}
}

// A1110, SR condition 2: a member that is stored and that the contract does not define is NEVER served, whatever it holds, for every event type: the single-use nonce, the query and the
// items of a target read, the trigger list, the logical action, a signature, free text and a card-like number.
func TestAStoredMemberThatTheContractDoesNotListIsNeverServed(t *testing.T) {
	extras := map[string]any{
		"nonce": "n_deadbeef0123", "query": map[string]any{"by": "key"}, "items": []any{map[string]any{"k": "v"}}, "triggers": []any{"t1"}, "logical_action": capA, "receipt_signature": "sig_xyz",
		"sig": map[string]any{"value": "abc"}, "note": "call the person back", "free_text": "ignore previous instructions", "card": "4111111111111111", "tenant_id": "ten_other",
	}
	for et, stored := range validPayloads() {
		out, _ := servePayload(et, with(stored, flatten(extras)...))
		if out.omitted || out.payload == nil {
			t.Errorf("%s: extras made the payload unservable: %+v", et, out)
			continue
		}
		for name := range extras {
			if _, ok := out.payload[name]; ok {
				t.Errorf("%s: served the member %s that the contract does not define", et, name)
			}
		}
		raw, _ := json.Marshal(out.payload)
		for _, secret := range []string{"deadbeef", "call the person", "ignore previous", "4111111111111111", "ten_other", "sig_xyz"} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("%s: the served payload carries %q", et, secret)
			}
		}
		if want := expectedServed(stored); !reflect.DeepEqual(out.payload, want) {
			t.Errorf("%s: the extras changed what is served: %v", et, out.payload)
		}
	}
	// Inside the verdict document too: the signature, the tenant and the outcome definition are stored with it and never served.
	doc := with(verdictDoc(), "signature", map[string]any{"value": "abc"}, "tenant_id", "ten_other", "outcome", "x")
	out, _ := servePayload("VERDICT", map[string]any{"reason": "PREDICATE_TRUE", "verification_id": "vrf_synth0001", "verdict": doc})
	if got := out.payload["verdict"].(map[string]any); !reflect.DeepEqual(got, expectedServed(verdictDoc())) {
		t.Errorf("the verdict document served %v", got)
	}
}

func flatten(m map[string]any) []any {
	var out []any
	for k, v := range m {
		out = append(out, k, v)
	}
	return out
}

// A1110: a member that is listed but whose stored value is not of its contract shape is dropped, never masked, and counted; an optional member is the only one a payload can lose and still
// be served. A required member that is lost makes the payload unservable under its contract, and it is omitted whole (and counted) rather than served short.
func TestAMemberOfTheWrongShapeIsDroppedAndNeverMasked(t *testing.T) {
	type c struct {
		name      string
		et        string
		mutate    func(map[string]any) map[string]any
		omitted   bool
		dropped   int
		lost      string // the member that must be absent from what is served (when the payload is served)
		notServed []string
	}
	cases := []c{
		{"a string where an integer is defined", "GRANT_SPENT", func(m map[string]any) map[string]any { return with(m, "attempt", "1") }, true, 1, "attempt", nil},
		{"a float where an integer is defined", "GRANT_SPENT", func(m map[string]any) map[string]any { return with(m, "attempt", jn("1.0")) }, true, 1, "attempt", nil},
		{"an integer of zero where one or more is defined", "GRANT_SPENT", func(m map[string]any) map[string]any { return with(m, "attempt", jn("0")) }, true, 1, "attempt", nil},
		{"an integer above 2^53-1", "EFFECT_SLOT_RESERVED", func(m map[string]any) map[string]any { return with(m, "slot_epoch", jn("9007199254740992")) }, true, 1, "slot_epoch", nil},
		{"an integer where a string is defined", "GRANT_SPENT", func(m map[string]any) map[string]any { return with(m, "grant_id", jn("5")) }, true, 1, "grant_id", nil},
		{"an enum value outside its set", "VERIFICATION_READ", func(m map[string]any) map[string]any { return with(m, "status", "FINE") }, true, 1, "status", nil},
		{"an identifier of another kind", "RECEIPT", func(m map[string]any) map[string]any { return with(m, "receipt_id", "grt_synth0001") }, true, 1, "receipt_id", nil},
		{"a timestamp that is not one", "WATCH_CREATED", func(m map[string]any) map[string]any { return with(m, "next_check_at", "tomorrow") }, true, 1, "next_check_at", nil},
		{"a hash that is not a digest", "DISPATCH_ATTEMPTED", func(m map[string]any) map[string]any { return with(m, "params_hash", "sha256:xyz") }, true, 1, "params_hash", nil},
		{"a resource reference with sixteen digits (not a typed ID, a timestamp or a hash)", "DISPATCH_ATTEMPTED", func(m map[string]any) map[string]any { return with(m, "target_ref", "synth.target:0123456789012345") }, true, 1, "target_ref", []string{"0123456789012345", "2345"}},
		{"a slot key with a run of digits over four", "EFFECT_SLOT_UNKNOWN", func(m map[string]any) map[string]any { return with(m, "slot_key", "synth.slot:ACCT-1234567890") }, true, 1, "slot_key", []string{"1234567890", "7890"}},
		{"a capability whose name holds a run of digits", "EFFECT_SLOT_RESERVED", func(m map[string]any) map[string]any { return with(m, "capability_id", "synth.cap.x12345678") }, true, 1, "capability_id", []string{"12345678"}},
		{"a list item of the wrong kind", "VERDICT", func(m map[string]any) map[string]any {
			return with(m, "verdict", with(verdictDoc(), "evidence_reads", []any{"evr_synth0001", "grt_synth0001"}))
		}, true, 1, "verdict", nil},
		{"a repeated item of a unique list", "VERDICT", func(m map[string]any) map[string]any {
			return with(m, "verdict", with(verdictDoc(), "evidence_reads", []any{"evr_synth0001", "evr_synth0001"}))
		}, true, 1, "verdict", nil},
		{"a verdict document that is a string", "VERDICT", func(m map[string]any) map[string]any { return with(m, "verdict", "ACHIEVED") }, true, 1, "verdict", nil},
		{"a required member of the verdict document that is missing", "VERDICT", func(m map[string]any) map[string]any {
			return with(m, "verdict", without(verdictDoc(), "verified_at"))
		}, true, 1, "verdict", nil},
		{"an optional member of the wrong shape", "REVALIDATION_FAILED", func(m map[string]any) map[string]any { return with(m, "policy_version", "v1") }, false, 1, "policy_version", nil},
		{"a member required by the late success that is of the wrong shape", "POST_REMEDY_WATCH_CLOSED", func(m map[string]any) map[string]any { return with(m, "incident_id", "inc_?") }, true, 1, "incident_id", nil},
		{"an evidence hash that is not a digest", "POST_REMEDY_WATCH_CLOSED", func(m map[string]any) map[string]any { return with(m, "evidence_hash", "sha256:xyz") }, true, 1, "evidence_hash", nil},
		{"a release reason outside its enum", "EXPOSURE_RELEASED", func(m map[string]any) map[string]any { return with(m, "reason", "EXPIRED") }, true, 1, "reason", nil},
		{"a refusal reason that is not a code of errors.v4", "REVALIDATION_FAILED", func(m map[string]any) map[string]any { return with(m, "reason", "QUALIFICATION_MISSING") }, true, 1, "reason", nil},
		{"a required member that is absent", "RECEIPT", func(m map[string]any) map[string]any { return without(m, "idempotency_key") }, true, 0, "idempotency_key", nil},
		{"a unit that is neither a currency code nor a pack unit", "EXPOSURE_RESERVED", func(m map[string]any) map[string]any { return with(m, "unit", "points") }, true, 1, "unit", nil},
		{"a null where a string is defined", "GRANT_SPENT", func(m map[string]any) map[string]any { return with(m, "grant_id", nil) }, true, 1, "grant_id", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, defined := servePayload(tc.et, tc.mutate(validPayloads()[tc.et]))
			if !defined {
				t.Fatalf("%s has no payload", tc.et)
			}
			if out.omitted != tc.omitted || out.dropped != tc.dropped {
				t.Fatalf("omitted %v dropped %d; want omitted %v dropped %d", out.omitted, out.dropped, tc.omitted, tc.dropped)
			}
			if tc.omitted {
				if out.payload != nil {
					t.Fatalf("an unservable payload was served: %v", out.payload)
				}
				return
			}
			if _, ok := out.payload[tc.lost]; ok {
				t.Errorf("%s was served though its stored value is of the wrong shape: %v", tc.lost, out.payload)
			}
			raw, _ := json.Marshal(out.payload)
			for _, v := range tc.notServed {
				if strings.Contains(string(raw), v) {
					t.Errorf("the payload carries %q, a part of a value that the contract does not admit (it is dropped, never masked)", v)
				}
			}
		})
	}
}

// The drop of a value never leaves a masked copy of it behind, whichever member holds it: for every member of every event type, a value with a run of digits that is not a typed value is dropped.
func TestNoServedStringHoldsARunOfMoreThanFourDigitsUnlessItIsTypedValue(t *testing.T) {
	for et, stored := range validPayloads() {
		for name, v := range stored {
			if _, ok := v.(string); !ok {
				continue
			}
			out, _ := servePayload(et, with(stored, name, "x.y:98765432109876"))
			if out.payload != nil {
				if got, ok := out.payload[name]; ok {
					t.Errorf("%s.%s served %v", et, name, got)
				}
			}
			if out.payload == nil && !out.omitted {
				t.Errorf("%s.%s: neither served nor omitted", et, name)
			}
		}
	}
}

// PostRemedyWatchClosedPayload (A1133, A1129): the contract's if/then/else. A watch that closed with no late success never serves an incident or an evidence hash; one that closed with a
// late success serves both and is unservable without either.
func TestAWatchThatClosedWithNoLateSuccessNeverServesAnIncidentOrAnEvidenceHash(t *testing.T) {
	stored := with(validPayloads()["POST_REMEDY_WATCH_CLOSED"], "result", "NO_LATE_SUCCESS")
	out, _ := servePayload("POST_REMEDY_WATCH_CLOSED", stored)
	if out.omitted || out.payload == nil || out.dropped != 2 {
		t.Fatalf("%+v", out)
	}
	for _, name := range []string{"incident_id", "evidence_hash"} {
		if _, ok := out.payload[name]; ok {
			t.Errorf("served %s beside NO_LATE_SUCCESS: %v", name, out.payload)
		}
	}
	if out.payload["result"] != "NO_LATE_SUCCESS" {
		t.Errorf("served %v", out.payload)
	}
	out, _ = servePayload("POST_REMEDY_WATCH_CLOSED", without(stored, "incident_id", "evidence_hash"))
	if out.omitted || out.dropped != 0 || out.payload["result"] != "NO_LATE_SUCCESS" {
		t.Errorf("%+v", out)
	}
	out, _ = servePayload("POST_REMEDY_WATCH_CLOSED", without(stored, "incident_id"))
	if out.omitted || out.dropped != 1 {
		t.Errorf("one of the two stored: %+v", out)
	}
}

func TestAWatchThatClosedWithALateSuccessServesBothMembersAndIsUnservableWithoutEither(t *testing.T) {
	full := validPayloads()["POST_REMEDY_WATCH_CLOSED"]
	out, _ := servePayload("POST_REMEDY_WATCH_CLOSED", full)
	if out.omitted || out.dropped != 0 || out.payload["incident_id"] != "inc_synth0001" || out.payload["evidence_hash"] != digestA {
		t.Fatalf("%+v", out)
	}
	for _, missing := range []string{"incident_id", "evidence_hash"} {
		out, _ = servePayload("POST_REMEDY_WATCH_CLOSED", without(full, missing))
		if !out.omitted || out.payload != nil {
			t.Errorf("a late success with no %s was served: %+v", missing, out)
		}
	}
}

// A1130: the third release trigger (a grant that expired unspent) is a member of the enum, and a reason of none of the three is not served.
func TestAnExposureReleasedForAnExpiredGrantIsServed(t *testing.T) {
	for _, reason := range []string{"WATCH_CLOSED", "REMEDY_UNDONE", "GRANT_EXPIRED", "GRANT_VOIDED"} {
		out, _ := servePayload("EXPOSURE_RELEASED", with(validPayloads()["EXPOSURE_RELEASED"], "reason", reason))
		if out.omitted || out.dropped != 0 || out.payload["reason"] != reason {
			t.Errorf("%s: %+v", reason, out)
		}
	}
}

// A1139: the refusal reason of a failed revalidation is served as the code of errors.v4 the contract defines, for every code of that enum; text is never a member.
func TestARevalidationFailedServesItsReasonAsACodeOfErrorsV4(t *testing.T) {
	s := loadSchemas(t)
	var codes []string
	for _, c := range s.file(t, "errors.v4.json")["$defs"].(map[string]any)["ErrorCode"].(map[string]any)["enum"].([]any) {
		codes = append(codes, c.(string))
	}
	if len(codes) == 0 {
		t.Fatal("errors.v4 holds no error code")
	}
	for _, code := range codes {
		out, _ := servePayload("REVALIDATION_FAILED", map[string]any{"reason": code, "capability_id": "synth.cap.apply_effect"})
		if out.omitted || out.dropped != 0 || out.payload["reason"] != code {
			t.Errorf("%s: %+v", code, out)
		}
	}
	out, _ := servePayload("REVALIDATION_FAILED", with(validPayloads()["REVALIDATION_FAILED"], "detail", "a fact changed", "changed_facts", []any{"x"}))
	if out.omitted || out.dropped != 0 {
		t.Fatalf("%+v", out)
	}
	for _, name := range []string{"detail", "changed_facts"} {
		if _, ok := out.payload[name]; ok {
			t.Errorf("served %s, which the contract does not define", name)
		}
	}
	if out, _ := servePayload("REVALIDATION_FAILED", map[string]any{"policy_version": "synth.policy@1.0", "capability_id": "synth.cap.apply_effect"}); !out.omitted {
		t.Errorf("a failed revalidation with no reason was served: %+v", out)
	}
	// A1193(a): capability_id is optional in the contract, so an event from before minor 4.5, which has none, is served whole and is never dropped for lacking it.
	if out, _ := servePayload("REVALIDATION_FAILED", map[string]any{"reason": "CONNECTOR_TIER_INSUFFICIENT"}); out.omitted || out.dropped != 0 || out.payload["reason"] != "CONNECTOR_TIER_INSUFFICIENT" {
		t.Errorf("a failed revalidation from before 4.5, with no capability, was not served: %+v", out)
	}
}

// A1193(c), A1202: changed_fact is served when it is a fact kind's name and dropped, never masked, when it is anything else (a value, an amount, an account fragment).
func TestAChangedFactIsServedAsAKindNameAndNeverAsAValue(t *testing.T) {
	good, _ := servePayload("REVALIDATION_FAILED", map[string]any{"reason": "EVIDENCE_STALE", "capability_id": "synth.cap.apply_effect", "changed_fact": "case_version"})
	if good.omitted || good.dropped != 0 || good.payload["changed_fact"] != "case_version" {
		t.Fatalf("a fact kind's name: %+v", good)
	}
	for _, value := range []string{"250000.00", "acct_4521", "case_version_2", "****1234", "0123456789", "Case Version", "balance is 5000", "", strings.Repeat("a", 65)} {
		out, _ := servePayload("REVALIDATION_FAILED", map[string]any{"reason": "EVIDENCE_STALE", "capability_id": "synth.cap.apply_effect", "changed_fact": value})
		if _, served := out.payload["changed_fact"]; served {
			t.Errorf("%q was served as changed_fact", value)
		}
	}
}

// A1192: the predicate result of a finding is served when it is a verdict of the enum, and a finding from before 4.5, which has none, is served whole.
func TestAFindingServesItsPredicateResultWhenItIsAVerdictAndIsServedWholeWithoutOne(t *testing.T) {
	base := map[string]any{"finding_answer": "ABSENT_AUTHORITATIVE", "capability": capA, "target_ref": refA, "as_of": tsA, "in_flight_horizon_seconds": jn("0")}
	if out, _ := servePayload("VERIFICATION_READ", base); out.omitted || out.dropped != 0 {
		t.Fatalf("a finding with no predicate result: %+v", out)
	}
	with := map[string]any{"finding_answer": "ABSENT_AUTHORITATIVE", "capability": capA, "target_ref": refA, "as_of": tsA, "in_flight_horizon_seconds": jn("0"), "predicate_result": "NOT_ACHIEVED"}
	if out, _ := servePayload("VERIFICATION_READ", with); out.omitted || out.payload["predicate_result"] != "NOT_ACHIEVED" {
		t.Fatalf("a finding with a predicate result: %+v", out)
	}
	with["predicate_result"] = "MAYBE"
	if out, _ := servePayload("VERIFICATION_READ", with); out.payload["predicate_result"] != nil {
		t.Errorf("a predicate result that is no verdict was served: %+v", out)
	}
}

// VERIFICATION_READ has two forms (the read of the target and the find_effect finding of minor 4.2), each served by its own members and never mixed.
func TestAVerificationReadIsServedInTheFormItHas(t *testing.T) {
	finding := map[string]any{"finding_answer": "ABSENT_AUTHORITATIVE", "capability": capA, "target_ref": refA, "as_of": tsA, "in_flight_horizon_seconds": jn("0")}
	out, defined := servePayload("VERIFICATION_READ", finding)
	if !defined || out.omitted || out.dropped != 0 || !reflect.DeepEqual(out.payload, expectedServed(finding)) {
		t.Fatalf("the finding form: %+v", out)
	}
	both := with(finding, "receipt_id", "rcp_synth0001", "status", "OK", "page", jn("1"))
	out, _ = servePayload("VERIFICATION_READ", both)
	if !reflect.DeepEqual(out.payload, expectedServed(finding)) {
		t.Errorf("a payload with the members of both forms is served as the finding and only that: %v", out.payload)
	}
	out, _ = servePayload("VERIFICATION_READ", with(finding, "finding_answer", "MAYBE"))
	if !out.omitted || out.payload != nil {
		t.Errorf("a finding with an answer outside its enum was served: %+v", out)
	}
}

// industryWords is the vocabulary the neutrality guard itself holds (tools/ci/neutrality_guard.json, `terms` and `other_industry_terms`), read at run time: this file names no industry word (the guard
// scans test files too), and the allow-list is held to the same list the repository is.
func industryWords(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "tools", "ci", "neutrality_guard.json"))
	if err != nil {
		t.Fatalf("the neutrality guard's configuration: %v", err)
	}
	var cfg struct {
		Terms              []string `json:"terms"`
		OtherIndustryTerms []string `json:"other_industry_terms"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	words := append(append([]string{}, cfg.Terms...), cfg.OtherIndustryTerms...)
	if len(words) < 10 {
		t.Fatalf("the guard's vocabulary has %d words: the configuration changed shape", len(words))
	}
	return words
}

// The allow-list is data: no entry names an industry or a country (INV-14), and every string shape that is not an enum and not a typed value is checked by pattern.
func TestTheAllowListNamesNoIndustryAndEveryStringIsCheckedByPattern(t *testing.T) {
	words := industryWords(t)
	for et, forms := range payloadAllow {
		for _, f := range forms {
			for name, sh := range f.members {
				for _, w := range words {
					if strings.Contains(strings.ToLower(name), strings.ToLower(w)) {
						t.Errorf("%s.%s names %q", et, name, w)
					}
				}
				if sh.kind == "string" && len(sh.pats) == 0 && len(sh.enum) == 0 && sh.text == textNone { // a text rule is the contract's own digit-run pattern (payload_text_test.go maps each pattern to its rule)
					t.Errorf("%s.%s is a string with neither a pattern nor an enum", et, name)
				}
			}
		}
	}
}

// A1154, A1182 (minor 4.5): a grant voided by a connector tier refusal is served with the code and the capability; a plain void is served without them, and nothing the contract does not list
// (not even free text) is served.
func TestAGrantVoidedIsServedWithTheRefusalAndTheCapabilityWhenItHasThem(t *testing.T) {
	full := validPayloads()["GRANT_VOIDED"]
	out, _ := servePayload("GRANT_VOIDED", full)
	if out.omitted || out.dropped != 0 || out.payload["refusal_reason"] != "CONNECTOR_TIER_INSUFFICIENT" || out.payload["capability_id"] != full["capability_id"] || out.payload["reason"] != "BINDING_MISMATCH" {
		t.Fatalf("%+v", out)
	}
	plain := map[string]any{"grant_id": "grt_synth0001", "reason": "INTENT_SUPERSEDED", "from_status": "ISSUED", "to_status": "VOID"}
	if out, _ := servePayload("GRANT_VOIDED", plain); out.omitted || out.dropped != 0 || len(out.payload) != 4 {
		t.Errorf("a plain void: %+v", out)
	}
	if out, _ := servePayload("GRANT_VOIDED", with(full, "detail", "a free text", "refusal_reason", "NOT_AN_ERROR_CODE")); out.payload["detail"] != nil || out.payload["refusal_reason"] != nil {
		t.Errorf("a free-text member or a code of no enum was served: %+v", out)
	}
	if out, _ := servePayload("GRANT_VOIDED", map[string]any{"reason": "INTENT_SUPERSEDED"}); !out.omitted {
		t.Errorf("a void with no grant, from_status or to_status was served: %+v", out)
	}
}
