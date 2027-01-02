package sigverify_test

// SEC-24 step 2 (A2016; REQ-SEC-005; SoT §47.4; INV-03): the size of the largest object each signed kind may be, read from /contracts, and the rule that follows: a signed kind whose contract allows an object
// larger than a key service's message limit signs a fixed-size SHA-256 digest form under its own label. The bound is computed from the schema (maxLength, maxItems, maxProperties, a pattern's
// longest match); a member the schema leaves open makes the kind UNBOUNDED, which is above every limit. No object is measured, so no fixture's size decides the answer. SYNTHETIC: no key is used.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp/syntax"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sigverify"
)

// keyServiceMessageLimit is the message limit of the provider the design note recommends (4096 bytes; the provider's documentation; a Founder-chosen provider may differ, and the setting that the
// managed signer enforces is required, with no default). It is the yardstick of this test, not a setting.
const keyServiceMessageLimit = 4096

const unbounded = -1

type schemaSet map[string]map[string]any

func loadSchemas(t *testing.T) schemaSet {
	t.Helper()
	files, err := filepath.Glob("../../../../contracts/schemas/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no contract schemas found: %v", err)
	}
	out := schemaSet{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var d map[string]any
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		out[filepath.Base(f)] = d
	}
	return out
}

func add(a, b int) int {
	if a == unbounded || b == unbounded {
		return unbounded
	}
	return a + b
}

func mul(n, a int) int {
	if a == unbounded {
		return unbounded
	}
	return n * a
}

func maxOf(a, b int) int {
	if a == unbounded || b == unbounded {
		return unbounded
	}
	if a > b {
		return a
	}
	return b
}

func (s schemaSet) resolve(ref, cur string) (map[string]any, string) {
	file, frag, _ := strings.Cut(ref, "#")
	name := cur
	if file != "" {
		name = file[strings.LastIndex(file, "/")+1:]
	}
	node := any(s[name])
	for _, p := range strings.Split(frag, "/") {
		if p == "" {
			continue
		}
		node = node.(map[string]any)[p]
	}
	return node.(map[string]any), name
}

// patternBound is the longest string the pattern matches, in characters, and the most bytes one character of it takes in canonical JSON.
func patternBound(p string) (chars, perChar int) {
	re, err := syntax.Parse(p, syntax.Perl)
	if err != nil {
		// Go's regexp has no look-ahead: a leading negative look-ahead only narrows what the rest matches, so the rest bounds it.
		if i := strings.Index(p, "(?!"); i >= 0 {
			depth, j := 0, i
			for ; j < len(p); j++ {
				if p[j] == '(' {
					depth++
				}
				if p[j] == ')' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			return patternBound(p[:i] + p[j+1:])
		}
		return unbounded, 6
	}
	return longest(re.Simplify()), perCharBytes(re)
}

func longest(re *syntax.Regexp) int {
	switch re.Op {
	case syntax.OpStar, syntax.OpPlus:
		return unbounded
	case syntax.OpRepeat:
		if re.Max < 0 {
			return unbounded
		}
		return mul(re.Max, longest(re.Sub[0]))
	case syntax.OpQuest:
		return longest(re.Sub[0])
	case syntax.OpConcat:
		n := 0
		for _, s := range re.Sub {
			n = add(n, longest(s))
		}
		return n
	case syntax.OpAlternate:
		n := 0
		for _, s := range re.Sub {
			n = maxOf(n, longest(s))
		}
		return n
	case syntax.OpCapture:
		return longest(re.Sub[0])
	case syntax.OpLiteral:
		return len(re.Rune)
	case syntax.OpCharClass, syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return 1
	}
	return 0
}

// perCharBytes is 1 when every character the pattern can match is printable ASCII that JSON does not escape, and 6 (a \u00XX escape: the worst case) otherwise.
func perCharBytes(re *syntax.Regexp) int {
	switch re.Op {
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		return 6
	case syntax.OpLiteral:
		for _, r := range re.Rune {
			if r < 0x21 || r > 0x7e || r == '"' || r == '\\' {
				return 6
			}
		}
	case syntax.OpCharClass:
		for i := 0; i+1 < len(re.Rune); i += 2 {
			if re.Rune[i] < 0x21 || re.Rune[i+1] > 0x7e || (re.Rune[i] <= '"' && '"' <= re.Rune[i+1]) || (re.Rune[i] <= '\\' && '\\' <= re.Rune[i+1]) {
				return 6
			}
		}
	}
	worst := 1
	for _, s := range re.Sub {
		if b := perCharBytes(s); b > worst {
			worst = b
		}
	}
	return worst
}

// size is the most bytes a value of the schema can take in canonical JSON, or unbounded.
func (s schemaSet) size(n map[string]any, cur string) int {
	if ref, ok := n["$ref"].(string); ok {
		t, name := s.resolve(ref, cur)
		return s.size(t, name)
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		if alts, ok := n[k].([]any); ok {
			m := 0
			for _, a := range alts {
				m = maxOf(m, s.size(a.(map[string]any), cur))
			}
			return m
		}
	}
	if c, ok := n["const"]; ok {
		b, _ := json.Marshal(c)
		return len(b)
	}
	if e, ok := n["enum"].([]any); ok {
		m := 0
		for _, v := range e {
			b, _ := json.Marshal(v)
			m = maxOf(m, len(b))
		}
		return m
	}
	typ := n["type"]
	if list, ok := typ.([]any); ok {
		m := 0
		for _, t := range list {
			c := map[string]any{}
			for k, v := range n {
				c[k] = v
			}
			c["type"] = t
			m = maxOf(m, s.size(c, cur))
		}
		return m
	}
	switch typ {
	case "string":
		if ml, ok := n["maxLength"].(float64); ok {
			return int(ml)*6 + 2
		}
		if p, ok := n["pattern"].(string); ok {
			if chars, per := patternBound(p); chars != unbounded {
				return chars*per + 2
			}
		}
		if n["format"] == "date-time" {
			return 40
		}
		return unbounded
	case "integer", "number":
		return 22
	case "boolean":
		return 5
	case "null":
		return 4
	case "array":
		mi, ok := n["maxItems"].(float64)
		if !ok {
			return unbounded
		}
		item, _ := n["items"].(map[string]any)
		return add(2, mul(int(mi), add(s.size(item, cur), 1)))
	}
	if props, ok := n["properties"].(map[string]any); ok || typ == "object" {
		total := 2
		for k, v := range props {
			total = add(total, add(len(k)+4, s.size(v.(map[string]any), cur)))
		}
		if ap, isObj := n["additionalProperties"].(map[string]any); isObj || n["additionalProperties"] == nil || n["additionalProperties"] == true {
			mp, bounded := n["maxProperties"].(float64)
			if !bounded || !isObj {
				return unbounded
			}
			key := 66
			if pn, ok := n["propertyNames"].(map[string]any); ok {
				key = s.size(pn, cur)
			}
			total = add(total, mul(int(mp), add(add(key, s.size(ap, cur)), 2)))
		}
		return total
	}
	return unbounded
}

// recordEventBody is the members of a Record event that its signature covers (record/chain.Body): the envelope without the payload, which the body carries as payload_hash.
var recordEventBody = []string{"schema_version", "tenant_id", "correlation_id", "event_id", "seq", "prev_hash", "written_by", "actor", "event_type", "object_ref", "payload_hash", "at", "kind", "reason"}

// signedSize is the bound of the bytes a signature covers for the kind of a schema: the whole document for a grant, a confirmation request, a Decision Record, a receipt and a verdict, and the envelope
// members of record/chain.Body for a Record event (the payload is signed as its hash).
func (s schemaSet) signedSize(name string) int {
	root := s[name]
	if !strings.HasPrefix(name, "record-event.") {
		return s.size(root, name)
	}
	node, cur := root, name
	if ref, ok := root["$ref"].(string); ok {
		node, cur = s.resolve(ref, name)
	}
	props, _ := node["properties"].(map[string]any)
	total := 2
	for _, f := range recordEventBody {
		if p, ok := props[f].(map[string]any); ok {
			if f == "schema_version" {
				// The pattern is "<major>.<minor digits>" and leaves the minor's length open. The signed value is a constant the writer holds (record/chain/version.go); it is counted at its shortest form here
				// (a quote, N, a dot, one digit, a quote) and reported as open by TestARecordEventsOnlyOpenMemberIsTheMinorOfItsVersion.
				total = add(total, len(f)+4+5)
				continue
			}
			total = add(total, add(len(f)+4, s.size(p, cur)))
		}
	}
	return total
}

// signedKinds maps each signed contract to the sigverify kind that verifies it, and to the digest-form kind that carries the fixed-size form of it (A2016). A Record event of major 3 to 6 has no digest form
// because its contract bounds it below the limit.
var signedKinds = []struct {
	schema string
	kind   sigverify.Kind
	digest sigverify.Kind
}{
	{"decision-grant.v1.json", sigverify.GrantV1, sigverify.GrantV1Digest},
	{"decision-grant.v2.json", sigverify.GrantV2, sigverify.GrantV2Digest},
	{"confirmation-request.v1.json", sigverify.ConfirmationRequestV1, sigverify.ConfirmationRequestV1Digest},
	{"decision-record.v2.json", sigverify.DecisionRecordV2, sigverify.DecisionRecordV2Digest},
	{"decision-record.v3.json", sigverify.DecisionRecordV3, sigverify.DecisionRecordV3Digest},
	{"execution-receipt.v1.json", sigverify.ReceiptV1, sigverify.ReceiptV1Digest},
	{"outcome-verdict.v1.json", sigverify.OutcomeVerdictV1, sigverify.OutcomeVerdictV1Digest},
	// record-event.v1 and v2 are not listed: the chain writes only 3.0, 4.n and 6.n (record/chain/version.go typesOf) and refuses a body of any other version, so nothing new is signed under them. Their
	// `reason` member is an unbounded string, and old rows still verify under RecordEventV1 as they always did.
	{"record-event.v3.json", sigverify.RecordEventV1, ""},
	{"record-event.v4.json", sigverify.RecordEventV1, ""},
	{"record-event.v5.json", sigverify.RecordEventV1, ""},
	{"record-event.v6.json", sigverify.RecordEventV6, ""},
}

// A2016: every signed kind whose contract allows an object over the message limit has a digest form that signs a fixed-size message; a kind with a digest form is one the contract can make too large; and
// a kind with none is bounded below the limit by its contract. The table is logged, and it is the evidence the PR reports.
func TestEverySignedKindThatCanExceedTheMessageLimitHasADigestForm(t *testing.T) {
	s := loadSchemas(t)
	var table []string
	for _, k := range signedKinds {
		b := s.signedSize(k.schema)
		desc := fmt.Sprint(b)
		if b == unbounded {
			desc = "UNBOUNDED"
		}
		table = append(table, fmt.Sprintf("%-32s largest %-10s digest form: %q", k.schema, desc, k.digest))
		over := b == unbounded || b > keyServiceMessageLimit
		switch {
		case over && k.digest == "":
			t.Errorf("%s can exceed %d bytes (%s) and has no digest form", k.schema, keyServiceMessageLimit, desc)
		case !over && k.digest != "":
			t.Errorf("%s is bounded at %d bytes yet has a digest form: remove it or explain it", k.schema, b)
		}
		if k.digest != "" {
			full, errF := sigverify.SigningMessage(k.kind, make([]byte, 1<<20))
			dig, errD := sigverify.SigningMessage(k.digest, make([]byte, 1<<20))
			if errF != nil || errD != nil {
				t.Fatalf("%s: %v %v", k.schema, errF, errD)
			}
			if len(dig) > 128 || len(dig) >= len(full) {
				t.Errorf("%s: the digest form's message is %d bytes for a 1 MiB body (the full form's is %d); want a fixed size under 128", k.schema, len(dig), len(full))
			}
		}
	}
	t.Logf("largest object each signed kind can be, from /contracts (worst case, canonical JSON bytes; limit %d):\n%s", keyServiceMessageLimit, strings.Join(table, "\n"))
}

// The one member of a Record event's signed body that its contract leaves open is the minor of schema_version ("<major>.<digits>"). Every other member is bounded, so the rest of the body leaves this much
// room for the digits before the 4096-byte limit; the managed signer refuses any message over the limit it is configured with (a typed error, never a hash or a split), so a body that outgrew it is refused
// and nothing is signed. The version is a constant the writer holds ("3.0", "4.n", "6.n"), never read from a request.
func TestARecordEventsOnlyOpenMemberIsTheMinorOfItsVersion(t *testing.T) {
	s := loadSchemas(t)
	for _, name := range []string{"record-event.v3.json", "record-event.v4.json", "record-event.v5.json", "record-event.v6.json"} {
		b := s.signedSize(name)
		if b == unbounded {
			t.Fatalf("%s: a member other than the minor of schema_version is open", name)
		}
		t.Logf("%s: the signed body is at most %d bytes with a one-digit minor; room for %d more digits of the minor before %d", name, b, keyServiceMessageLimit-b, keyServiceMessageLimit)
		if b >= keyServiceMessageLimit {
			t.Errorf("%s: the body alone can reach %d bytes", name, b)
		}
	}
}
