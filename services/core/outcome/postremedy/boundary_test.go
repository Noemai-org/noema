package postremedy_test

// OUT-06 slice 3 (SoT 51, A1113, A1115; INV-38, INV-11, INV-14, INV-21, AGENT-16; REQ-AGT-005): what the package may not do, read from its source. And the patterns it checks itself equal the contract's.

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
)

func sources(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources: %v", err)
	}
	out := map[string]string{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[f] = string(b)
	}
	return out
}

// SoT 51, INV-38: Outcome's package imports no Trust, Execution, adapter, provider, workflow or orchestrator code and no model: the hand-off to Trust is the Record and nothing else.
func TestThePackageImportsNoOtherPowerAdapterProviderOrWorkflow(t *testing.T) {
	fs := token.NewFileSet()
	for f := range sources(t) {
		af, err := parser.ParseFile(fs, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range af.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			for _, banned := range []string{"/trust", "/execution", "/adapters", "/orchestrator", "temporal", "/providers", "/model", "/evidence", "/internal/testpg", "/internal/recordsig", "/outcome/effectfinding", "/outcome/effectverify", "/outcome/verifier", "/outcome/store"} {
				if strings.Contains(p, banned) {
					t.Errorf("%s imports %s: this package reaches Trust, Execution, a workflow or a provider only through the Record (SoT 51, INV-38)", f, p)
				}
			}
		}
	}
}

// A1115, REQ-AUD-001: the tables have no direct write path. No statement in the package inserts into, updates, deletes from or truncates a table; the three database functions of migration 0064 are the only
// writers, and each is called. No grant of another power is named, and the package never reads the clock itself.
func TestTheTablesAreWrittenOnlyThroughTheMigrationsFunctions(t *testing.T) {
	write := regexp.MustCompile(`(?i)\b(insert\s+into|update\s+[a-z_.]+\s+set|delete\s+from|truncate\s+(table\s+)?[a-z_]+)\b`)
	var all string
	for f, src := range sources(t) {
		all += src
		if loc := write.FindString(src); loc != "" {
			t.Errorf("%s holds a table write (%q): only post_remedy_watch_open, incident_open and post_remedy_watch_close write", f, loc)
		}
		for _, banned := range []string{"trust_rw", "execution_rw", "time.Now(", "rand.", "panic("} {
			if strings.Contains(src, banned) {
				t.Errorf("%s names %q", f, banned)
			}
		}
	}
	for _, fn := range []string{"post_remedy_watch_open(", "incident_open(", "post_remedy_watch_close(", "post_remedy_watch_read("} {
		if !strings.Contains(all, fn) {
			t.Errorf("the package never calls %s", fn)
		}
	}
}

// INV-14, AGENT-16: no industry noun, no country term, no pack id and no currency literal in the package's code; no default window.
func TestThePackageIsNeutralAndHoldsNoDefaultWindow(t *testing.T) {
	// the terms are written in pieces so that this file names none of them whole
	terms := []string{"led" + "ger", "deb" + "it", "cred" + "it", "pay" + "ment", "ref" + "und", "benefic" + "iary", "custo" + "mer", "lo" + "an", "ba" + "nk", "fine" + "ract", "vel" + "lum",
		"ng" + "n", "us" + "d", "e" + "ur", "gb" + "p", "nai" + "ra", "nige" + "ria"}
	banned := regexp.MustCompile(`(?i)\b(` + strings.Join(terms, "|") + `)\b|\bfin\.|\bex\.`)
	for f, src := range sources(t) {
		for n, line := range strings.Split(src, "\n") {
			if m := banned.FindString(line); m != "" {
				t.Errorf("%s:%d names %q: no industry, country, pack or currency term in core (INV-14)", f, n+1, m)
			}
		}
	}
}

// The patterns the writer checks are the contract's (the generated types check closed objects, not the strings in them).
func TestThePatternsAreTheContracts(t *testing.T) {
	read := func(name string) map[string]json.RawMessage {
		b, err := os.ReadFile("../../../../contracts/schemas/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Defs map[string]json.RawMessage `json:"$defs"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
		return doc.Defs
	}
	pattern := func(raw json.RawMessage) string {
		var d struct {
			Pattern string `json:"pattern"`
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		return d.Pattern
	}
	c1, c2, rec, money := read("common.v1"), read("common.v2"), read("record-event.v4"), read("money.v2")
	want := map[string]string{
		"TenantId": pattern(c1["TenantId"]), "CorrelationId": pattern(c1["CorrelationId"]), "DecisionId": pattern(c1["DecisionId"]), "GrantId": pattern(c1["GrantId"]),
		"PostRemedyWatchId": pattern(rec["PostRemedyWatchId"]), "IncidentId": pattern(rec["IncidentId"]), "SlotKey": pattern(c2["SlotKey"]),
		"PackId": pattern(c1["PackId"]), "ResourceRef": pattern(c1["ResourceRef"]),
		"ExposureUnit": "^(" + strings.TrimSuffix(strings.TrimPrefix(pattern(money["CurrencyCode"]), "^"), "$") + "|" + strings.TrimSuffix(strings.TrimPrefix(pattern(money["PackUnit"]), "^"), "$") + ")$",
	}
	got := postremedy.Patterns()
	if len(got) != len(want) {
		t.Errorf("the writer checks %d patterns, the test knows %d: %v", len(got), len(want), got)
	}
	for name, w := range want {
		if w == "" || got[name] != w {
			t.Errorf("pattern of %s is %q, the contract's is %q", name, got[name], w)
		}
		if _, err := regexp.Compile(got[name]); err != nil {
			t.Errorf("pattern of %s: %v", name, err)
		}
	}
}

// A1136 (D8), A1114: the schema version of every event this package writes is the minor the contract's table gives its type, looked up when the event is written, and no literal minor stands in the
// code. The three events are those of record-event.v4 minor 4.4 and the first read is the finding of minor 4.5 (it holds the predicate result, A1192), as the table says.
func TestTheSchemaVersionIsTheContractsTableAndNoLiteral(t *testing.T) {
	for eventType, want := range map[string]string{postremedy.EventWatchOpened: "4.4", postremedy.EventWatchClosed: "4.4", postremedy.EventIncidentOpened: "4.4", postremedy.EventRead: "4.5"} {
		if got, ok := contracts.EventMinor(eventType); !ok || got != want {
			t.Errorf("the table gives %s the minor %q (%v), the test expects %q", eventType, got, ok, want)
		}
	}
	literal := regexp.MustCompile(`"4\.[0-9]"`)
	var all string
	for f, src := range sources(t) {
		all += src
		if m := literal.FindString(src); m != "" {
			t.Errorf("%s holds the literal version %s: take it from contracts.EventMinor (A1136)", f, m)
		}
	}
	if !strings.Contains(all, "contracts.EventMinor(") {
		t.Error("the package never reads contracts.EventMinor")
	}
	if postremedy.Emitter != "core-outcome" || postremedy.EventWatchOpened != "POST_REMEDY_WATCH_OPENED" || postremedy.EventWatchClosed != "POST_REMEDY_WATCH_CLOSED" || postremedy.EventIncidentOpened != "INCIDENT_OPENED" {
		t.Errorf("event names or emitter wrong: %s %s %s %s", postremedy.Emitter, postremedy.EventWatchOpened, postremedy.EventWatchClosed, postremedy.EventIncidentOpened)
	}
}

// A1134: a real effect is never refused from the Record, so the package asks Trust's reservation nothing: no reservation is read, and the typed error that said "not reserved" is gone.
func TestThePackageNeverReadsTrustsReservation(t *testing.T) {
	for f, src := range sources(t) {
		for _, banned := range []string{"ErrNotReserved", "EXPOSURE_RESERVED", "reservedFor", "core-trust", "emitterTrust"} {
			if strings.Contains(src, banned) {
				t.Errorf("%s names %q: the incident records the full realised magnitude and needs no reservation (A1134)", f, banned)
			}
		}
	}
}
