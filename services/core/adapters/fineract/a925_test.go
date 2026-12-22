package fineract

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// A885 (SR on #1209): while Fineract is tier C no Noema runtime profile mounts a write credential, so the adapter must run without one.
func TestAReadOnlyConfigurationNeedsNoWriteCredentialAndSendsNothing(t *testing.T) {
	f, _, cfg := setup(t)
	cfg.Write = Credential{}
	cfg.ReadOnly = true
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("a read-only configuration was refused: %v", err)
	}
	got := apply(t, c, request(cmdDeposit, key1, version(t, c, account), money()))
	if got.Result != "REFUSED" || got.Code != "READ_ONLY" {
		t.Fatalf("a read-only adapter applied or gave another answer: %+v", got)
	}
	if len(f.writes) != 0 {
		t.Fatalf("a read-only adapter sent a write: %v", f.writes)
	}
	if len(f.reads) == 0 {
		t.Fatal("the read credential was not used to read the version")
	}
}

func TestAReadOnlyConfigurationThatHoldsAWriteCredentialIsRefused(t *testing.T) {
	_, _, cfg := setup(t)
	cfg.ReadOnly = true // the write credential from setup is still set
	if _, err := New(cfg); err == nil {
		t.Fatal("a read-only configuration that names a write credential was accepted")
	}
}

// SR on #1209, finding 3: describe states what the live run showed, not more. Run 47583361788: a key is scoped by action and entity and a
// different payload under a used key is not refused; no dedup window is declared; atomic apply was not observed.
func TestDescribeClaimsOnlyWhatTheLiveRunShowed(t *testing.T) {
	_, c, _ := setup(t)
	d := c.Describe()
	if len(d.Commands) == 0 {
		t.Fatal("no command described")
	}
	for _, cmd := range d.Commands {
		if cmd.Atomic || cmd.DedupScope != "NONE" || cmd.DedupWindowSeconds != 0 || cmd.PerOriginalRule != "NONE" {
			t.Errorf("%s over-claims: %+v", cmd.Command, cmd)
		}
	}
	if d.StatusRead.Consistency != "READ_YOUR_WRITES" {
		t.Errorf("the status read was observed to hold read-your-writes: %+v", d.StatusRead)
	}
}

type route struct {
	Operation  string `json:"operation"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	Query      string `json:"query"`
	Permission string `json:"permission"`
	Class      string `json:"class"`
}

var numeric = regexp.MustCompile(`/[0-9]+`)

// A925: the Fineract connector mapping is committed (routes.json). Every request the adapter makes is one of its routes, and every route is made.
func TestTheCommittedMappingIsExactlyWhatTheAdapterSends(t *testing.T) {
	raw, err := os.ReadFile("routes.json")
	if err != nil {
		t.Fatalf("no committed mapping: %v", err)
	}
	var doc struct {
		Routes []route `json:"routes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Routes) == 0 {
		t.Fatalf("the mapping does not parse: %v", err)
	}
	want := map[string]bool{}
	for _, r := range doc.Routes {
		if r.Class != "read" && r.Class != "write" {
			t.Errorf("route %s has no class", r.Operation)
		}
		if strings.Contains(r.Path, "release") || strings.Contains(r.Query, "release") {
			t.Errorf("the mapping names a release (A878): %+v", r)
		}
		want[r.Method+" "+r.Path+"?"+r.Query] = false
	}
	f, c, _ := setup(t)
	ctx := context.Background()
	for _, subject := range []string{account, "x.contact:5"} {
		_, _ = c.ReadState(ctx, contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: "ten_aa", SubjectRef: contracts.CommonV1ResourceRef(subject)})
	}
	apply(t, c, request(cmdDeposit, key1, version(t, c, account), money()))
	apply(t, c, request(cmdHold, key2, version(t, c, account), money()))
	apply(t, c, request(cmdContact, key1, version(t, c, "x.contact:5"), map[string]any{"subject_ref": "x.contact:5", "mobile_no": "+2348000000001"}))
	apply(t, c, request(cmdUndo, contracts.CommonV1IdempotencyKeyId("idk_v1_"+strings.Repeat("ab", 32)), version(t, c, account), map[string]any{"subject_ref": account, "transaction_id": 101}))
	for _, p := range f.paths {
		method, rest, _ := strings.Cut(p, " ")
		path, query, _ := strings.Cut(strings.TrimPrefix(rest, "/api"), "?")
		id := numeric.ReplaceAllString(path, "/{id}")
		id = strings.Replace(id, "/transactions/{id}", "/transactions/{transaction_id}", 1)
		k := method + " " + id + "?" + query
		if _, ok := want[k]; !ok {
			t.Errorf("the adapter sent %s, which the mapping does not list", k)
			continue
		}
		want[k] = true
	}
	var unused []string
	for k, used := range want {
		if !used {
			unused = append(unused, k)
		}
	}
	sort.Strings(unused)
	if len(unused) > 0 {
		t.Errorf("mapping routes the adapter never sent: %v", unused)
	}
}
