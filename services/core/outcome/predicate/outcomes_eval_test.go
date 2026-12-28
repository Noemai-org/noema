package predicate_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	ip "github.com/Noemai-org/noema/services/core/internal/predicate"
	op "github.com/Noemai-org/noema/services/core/outcome/predicate"
)

// OUT-02, REQ-VER-002: every outcome definition of the fintech pack does not only type-check, it evaluates: true when the target holds the
// postcondition, false when it holds something else, and the order of the rows never matters. All data is SYNTHETIC.

type evalCase struct {
	name string
	env  ip.Env
	want bool
}

func row(kv ...any) ip.Row {
	r := ip.Row{}
	for i := 0; i < len(kv); i += 2 {
		r[kv[i].(string)] = kv[i+1].(ip.Value)
	}
	return r
}

func TestEveryFintechOutcomeEvaluatesOnTheDataItNames(t *testing.T) {
	shipped, err := op.LoadPack(fintech(t))
	if err != nil {
		t.Fatal(err)
	}
	subject, intent := ip.Ref("tx_1"), ip.Ref("int_1")
	caseRow := func(id, status, queue, tx, by string) ip.Row {
		return row("id", ip.Ref(id), "status", ip.Enum(status), "owner_queue", ip.Ref(queue), "subject", ip.Ref(tx), "created_by_intent", ip.Ref(by), "epoch", ip.Int(1))
	}
	tables := map[string][]evalCase{
		// case exists by key, status set, count equals
		"fin.outcome.exception.case_opened": {
			{"one open case made by this intent", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "OPEN", "Q", "tx_1", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, true},
			{"a routed case also counts as open", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "ROUTED", "Q", "tx_1", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, true},
			{"no case at all", ip.Env{Entities: map[string][]ip.Row{"case": {}}, Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, false},
			{"a closed case does not count", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "CLOSED", "Q", "tx_1", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, false},
			{"two cases by this intent are a duplicate", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "OPEN", "Q", "tx_1", "int_1"), caseRow("c2", "OPEN", "Q", "tx_1", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, false},
			{"a case of another transaction", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "OPEN", "Q", "tx_2", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, false},
			// EL review at 8b37cc1, finding 1: the created_by_intent clause. Another intent's case on the same transaction is not this intent's duplicate,
			// and is not this intent's case either.
			{"this intent's case and another intent's on the same transaction", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "OPEN", "Q", "tx_1", "int_1"), caseRow("c2", "OPEN", "Q", "tx_1", "int_2")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, true},
			// The exists clause names the transaction: this intent's case there is closed, and another transaction's case is open.
			{"this transaction's case is closed and another transaction's is open", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "CLOSED", "Q", "tx_1", "int_1"), caseRow("c2", "OPEN", "Q", "tx_2", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, false},
			{"only another intent's case on the transaction", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c2", "OPEN", "Q", "tx_1", "int_2")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "intent_id": intent}}, false},
		},
		// owner queue equals
		// A1316 (changes an assertion): the route predicate also reads the subject, so the case that is in the planned queue must be this subject's.
		"fin.outcome.exception.case_routed": {
			{"the case is in the planned queue", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "ROUTED", "QUEUE_A", "tx_1", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "case_id": ip.Ref("c1"), "planned_queue": ip.Ref("QUEUE_A")}}, true},
			{"the case is in another queue", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "ROUTED", "FRAUD", "tx_1", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "case_id": ip.Ref("c1"), "planned_queue": ip.Ref("QUEUE_A")}}, false},
			{"another case is in the planned queue", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c2", "ROUTED", "QUEUE_A", "tx_1", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "case_id": ip.Ref("c1"), "planned_queue": ip.Ref("QUEUE_A")}}, false},
			{"the case is of another subject", ip.Env{Entities: map[string][]ip.Row{"case": {caseRow("c1", "ROUTED", "QUEUE_A", "tx_2", "int_1")}},
				Variables: map[string]ip.Value{"subject_resource": subject, "case_id": ip.Ref("c1"), "planned_queue": ip.Ref("QUEUE_A")}}, false},
		},
		// attachment hash equals
		"fin.outcome.exception.evidence_recorded": {
			{"the attachment carries the planned hash", ip.Env{Entities: map[string][]ip.Row{"attachment": {row("case", ip.Ref("c1"), "payload_hash", ip.Str("sha256:aa"))}},
				Variables: map[string]ip.Value{"case_id": ip.Ref("c1"), "planned_payload_hash": ip.Str("sha256:aa")}}, true},
			{"the attachment carries another hash", ip.Env{Entities: map[string][]ip.Row{"attachment": {row("case", ip.Ref("c1"), "payload_hash", ip.Str("sha256:bb"))}},
				Variables: map[string]ip.Value{"case_id": ip.Ref("c1"), "planned_payload_hash": ip.Str("sha256:aa")}}, false},
			{"no attachment", ip.Env{Entities: map[string][]ip.Row{"attachment": {}}, Variables: map[string]ip.Value{"case_id": ip.Ref("c1"), "planned_payload_hash": ip.Str("sha256:aa")}}, false},
			// EL review finding 3: the attachment.case clause. The planned hash on another case's attachment is not this case's evidence.
			{"the planned hash is on another case's attachment", ip.Env{Entities: map[string][]ip.Row{"attachment": {row("case", ip.Ref("c2"), "payload_hash", ip.Str("sha256:aa"))}},
				Variables: map[string]ip.Value{"case_id": ip.Ref("c1"), "planned_payload_hash": ip.Str("sha256:aa")}}, false},
		},
		// count equals
		"fin.outcome.exception.complaint_logged": {
			{"exactly one complaint reference in this epoch", ip.Env{Entities: map[string][]ip.Row{"complaint_ref": {row("subject", subject, "epoch", ip.Int(3))}},
				Variables: map[string]ip.Value{"subject_resource": subject, "logical_resolution_epoch": ip.Int(3)}}, true},
			{"none", ip.Env{Entities: map[string][]ip.Row{"complaint_ref": {}}, Variables: map[string]ip.Value{"subject_resource": subject, "logical_resolution_epoch": ip.Int(3)}}, false},
			{"two in the epoch", ip.Env{Entities: map[string][]ip.Row{"complaint_ref": {row("subject", subject, "epoch", ip.Int(3)), row("subject", subject, "epoch", ip.Int(3))}},
				Variables: map[string]ip.Value{"subject_resource": subject, "logical_resolution_epoch": ip.Int(3)}}, false},
			{"one, but in another epoch", ip.Env{Entities: map[string][]ip.Row{"complaint_ref": {row("subject", subject, "epoch", ip.Int(2))}},
				Variables: map[string]ip.Value{"subject_resource": subject, "logical_resolution_epoch": ip.Int(3)}}, false},
			// EL review finding 2: the subject clause. A complaint reference for another subject in the right epoch is not this subject's.
			{"one in the right epoch, for another subject", ip.Env{Entities: map[string][]ip.Row{"complaint_ref": {row("subject", ip.Ref("tx_2"), "epoch", ip.Int(3))}},
				Variables: map[string]ip.Value{"subject_resource": subject, "logical_resolution_epoch": ip.Int(3)}}, false},
			{"this subject's one and another subject's in the same epoch", ip.Env{Entities: map[string][]ip.Row{"complaint_ref": {row("subject", subject, "epoch", ip.Int(3)), row("subject", ip.Ref("tx_2"), "epoch", ip.Int(3))}},
				Variables: map[string]ip.Value{"subject_resource": subject, "logical_resolution_epoch": ip.Int(3)}}, true},
		},
		// status set
		"fin.outcome.exception.status_explained": {
			{"re-derived equals used and is a confirmed class", ip.Env{Variables: map[string]ip.Value{"classification_rederived": ip.Enum("SUCCESS_CONFIRMED"), "classification_used": ip.Enum("SUCCESS_CONFIRMED")}}, true},
			{"re-derived differs from the one used", ip.Env{Variables: map[string]ip.Value{"classification_rederived": ip.Enum("SUCCESS_CONFIRMED"), "classification_used": ip.Enum("REVERSED_CONFIRMED")}}, false},
			{"REVERSED_CONFIRMED on both sides is a confirmed class", ip.Env{Variables: map[string]ip.Value{"classification_rederived": ip.Enum("REVERSED_CONFIRMED"), "classification_used": ip.Enum("REVERSED_CONFIRMED")}}, true},
			{"REJECTED_CONFIRMED on both sides is a confirmed class", ip.Env{Variables: map[string]ip.Value{"classification_rederived": ip.Enum("REJECTED_CONFIRMED"), "classification_used": ip.Enum("REJECTED_CONFIRMED")}}, true},
			{"both equal but not a confirmed class", ip.Env{Variables: map[string]ip.Value{"classification_rederived": ip.Enum("SETTLEMENT_PENDING"), "classification_used": ip.Enum("SETTLEMENT_PENDING")}}, false},
		},
	}
	// the outcomes of the governed-write path (GW1, A1320) are data: testdata/governed_outcomes.json holds their cases, so that this file names no pack word
	for id, cases := range fileCases(t, "testdata/governed_outcomes.json") {
		if _, dup := tables[id]; dup {
			t.Fatalf("%s has cases twice", id)
		}
		tables[id] = cases
	}
	// the frozen SYNTHETIC work-item pack still has the outcomes of a case system (A2309): counts and joins of two entities stay proved on it
	raw, err := os.ReadFile("../../../../packs/fixtures/workitems/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	workItems, err := op.LoadPack(raw)
	if err != nil {
		t.Fatal(err)
	}
	requireEveryOutcomeEvaluates(t, workItems, tables)
	maps.DeleteFunc(tables, func(id string, _ []evalCase) bool { _, ok := shipped.Definitions[id]; return !ok })
	requireEveryOutcomeEvaluates(t, shipped, tables)
}

// REQ-VER-002: the order of the rows never changes the result, for every outcome that counts and filters over several rows, in both orders and with the deciding row first and last.
// (An unbound variable is UNKNOWN in the verifier, which checks the binding before it evaluates; equality with a null in the language itself is false, so that rule is not asserted here.)
func TestRowOrderDoesNotChangeAnOutcomesResult(t *testing.T) {
	pack, err := op.LoadPack(fintech(t))
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[bool]int{}
	for id, cases := range fileCases(t, "testdata/governed_outcomes.json") {
		prog, err := op.Compile(pack.Definitions[id].SuccessPredicate, pack.Scope)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			reversed := map[string][]ip.Row{}
			several := false
			for entity, rows := range c.env.Entities {
				reversed[entity] = slices.Clone(rows)
				slices.Reverse(reversed[entity])
				several = several || len(rows) > 1
			}
			if !several {
				continue
			}
			wanted[c.want]++
			fwd, errF := prog.EvalBool(c.env)
			rev, errR := prog.EvalBool(ip.Env{Entities: reversed, Variables: c.env.Variables})
			if errF != nil || errR != nil || fwd != c.want || rev != c.want {
				t.Errorf("%s / %s: %v, and %v with the rows reversed, want %v (%v, %v)", id, c.name, fwd, rev, c.want, errF, errR)
			}
		}
	}
	if wanted[true] == 0 || wanted[false] == 0 {
		t.Errorf("%v cases of several rows: both results are needed", wanted)
	}
}

// fileCases reads a file of evaluation cases (testdata/governed_outcomes.json, packs/tests/outcome_cases): per outcome, cases of entities (rows of members typed ref, enum or int) and the result wanted.
func fileCases(t *testing.T, path string) map[string][]evalCase {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Variables map[string]map[string]any `json:"variables"`
		Outcomes  map[string][]struct {
			Name     string                                 `json:"name"`
			Entities map[string][]map[string]map[string]any `json:"entities"`
			Want     bool                                   `json:"want"`
		} `json:"outcomes"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // an integer is read as an integer, never through a float
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	value := func(m map[string]any) ip.Value {
		switch {
		case m["ref"] != nil:
			return ip.Ref(m["ref"].(string))
		case m["enum"] != nil:
			return ip.Enum(m["enum"].(string))
		case m["int"] != nil:
			n, err := m["int"].(json.Number).Int64()
			if err != nil {
				t.Fatalf("an int that is not an integer: %v", m)
			}
			return ip.Int(n)
		}
		t.Fatalf("a value of no known type: %v", m)
		return ip.Value{}
	}
	vars := map[string]ip.Value{}
	for name, v := range doc.Variables {
		vars[name] = value(v)
	}
	out := map[string][]evalCase{}
	for id, cases := range doc.Outcomes {
		for _, c := range cases {
			env := ip.Env{Entities: map[string][]ip.Row{}, Variables: vars}
			for entity, rows := range c.Entities {
				env.Entities[entity] = []ip.Row{}
				for _, r := range rows {
					row := ip.Row{}
					for member, v := range r {
						row[member] = value(v)
					}
					env.Entities[entity] = append(env.Entities[entity], row)
				}
			}
			out[id] = append(out[id], evalCase{c.Name, env, c.Want})
		}
	}
	return out
}
