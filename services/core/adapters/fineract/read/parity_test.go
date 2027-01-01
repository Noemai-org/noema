package read

import (
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/adapters/targetread"
)

// ENV-26 (A913): one fixture, two read paths, the same port values. testdata/parity.json is written by benchmark/fixtures (the stand-in payload and the
// target seed of one fixture) and its Python test fails if the code no longer derives it. This is equality of the facts the ports give, not yet of verdicts.

type parityPosting struct {
	ExternalID *string `json:"external_id"`
	Command    string  `json:"command"`
	Amount     int64   `json:"amount_minor"`
	Note       string  `json:"note"`
	Undo       bool    `json:"undo"`
}

type parityDoc struct {
	Standin struct {
		Principals map[string]any             `json:"principals"`
		Candidates map[string]json.RawMessage `json:"candidates"`
		Ledger     map[string]map[string]any  `json:"ledger_entries"`
	} `json:"standin"`
	Target struct {
		Customer map[string]map[string]any `json:"customer"`
		Accounts []struct {
			Ref      string          `json:"account_ref"`
			Currency string          `json:"currency"`
			Postings []parityPosting `json:"postings"`
		} `json:"accounts"`
	} `json:"target"`
}

// served is what synthetic/standin sends for a loaded candidate list: a counterparty that is null re-encodes as "", newest first, then by reference.
func served(raw json.RawMessage) []map[string]any {
	items := []map[string]any{}
	_ = json.Unmarshal(raw, &items)
	for _, item := range items {
		if item["counterparty"] == nil {
			item["counterparty"] = ""
		}
	}
	at := func(i int) time.Time {
		when, _ := time.Parse(time.RFC3339, items[i]["occurred_at"].(string))
		return when
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !at(i).Equal(at(j)) {
			return at(i).After(at(j))
		}
		return items[i]["transaction_ref"].(string) < items[j]["transaction_ref"].(string)
	})
	return items
}

func standinServer(t *testing.T, doc parityDoc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(r.Header.Get("X-Principal-Assertion"), ".")
		who, _ := base64.RawURLEncoding.DecodeString(parts[1])
		out := map[string]any{"data_source": "stand-in", "synthetic": true, "tenant_id": "ten_aa"}
		if r.URL.Path == "/standin/v1/transactions" {
			out["items"], out["complete"] = served(doc.Standin.Candidates[string(who)]), true
		} else {
			ref, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/standin/v1/transactions/"), "/")
			for k, v := range doc.Standin.Ledger[ref] {
				out[k] = v
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// targetFake holds the seed as the account system would after the loader ran it.
func targetFake(doc parityDoc) *fakeBook {
	f := &fakeBook{principals: map[string][]string{}, external: map[int64]string{}, rows: map[int64][]string{}}
	for id, p := range doc.Target.Customer {
		for _, ref := range p["account_refs"].([]any) {
			f.principals[id] = append(f.principals[id], ref.(string))
		}
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exponent())), nil)
	for i, account := range doc.Target.Accounts {
		id := int64(i + 1)
		f.external[id] = account.Ref
		for n, p := range account.Postings {
			external := ""
			if p.ExternalID != nil {
				external = *p.ExternalID
			}
			f.rows[id] = append(f.rows[id], row(n+1, external, p.Command, new(big.Rat).SetFrac(big.NewInt(p.Amount), scale).FloatString(6), p.Note, p.Undo))
		}
	}
	return f
}

func TestTheTwoReadPathsGiveTheSameCandidatesAndLedgerForOneFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "parity.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc parityDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	// The stand-in serves a transaction reference without its resource kind (A1248); this adapter prefixes it. The facts are equal once the kind is taken off.
	const kind = "fin.transaction:"
	fake := targetFake(doc)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	for name, content := range map[string]string{"token": "read-token", "password": "read-password", "standin-token": "t", "standin-key": "k"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]int64{}
	for id, ref := range fake.external {
		ids[ref] = id
	}
	target, err := NewAccounts(AccountsConfig{Tenant: "ten_aa", RefPrefix: kind, DataSource: "test-book",
		Identity: targetread.Source{BaseURL: srv.URL, TokenFile: filepath.Join(dir, "token"), SyntheticHeader: "X-Test-Synthetic", DataSource: "test-identity"},
		Core:     CoreBank{BaseURL: srv.URL, Tenant: "bank_a", User: "reader", PasswordFile: filepath.Join(dir, "password")}, Accounts: ids, HTTP: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	standin, err := synthetic_tushe.NewStandinClient(synthetic_tushe.StandinOptions{BaseURL: standinServer(t, doc).URL, TokenFile: filepath.Join(dir, "standin-token"),
		PrincipalKeyFile: filepath.Join(dir, "standin-key"), Now: func() time.Time { return time.Unix(1_790_000_000, 0) }})
	if err != nil {
		t.Fatal(err)
	}
	compared, suffixes := 0, 0
	for principal := range doc.Standin.Principals {
		who := finread.Scope{TenantID: "ten_aa", PrincipalID: principal}
		q := finread.TransactionQuery{Limit: finread.MaxCandidatePage}
		a, err1 := standin.FindCandidates(deadline(t), who, q)
		b, err2 := target.FindCandidates(deadline(t), who, q)
		for i := range b.Items {
			b.Items[i].TransactionRef = strings.TrimPrefix(b.Items[i].TransactionRef, kind)
		}
		for i := range a.Items { // AMB-03: the one thing only the stand-in states; the account system's posting has no account of the other party, so the target leaves it out
			if i < len(b.Items) && b.Items[i].CounterpartySuffix != "" {
				t.Fatalf("%s: the target states an account suffix nobody gave it", principal)
			}
			if a.Items[i].CounterpartySuffix != "" {
				suffixes++
				a.Items[i].CounterpartySuffix = ""
			}
		}
		if err1 != nil || err2 != nil || a.Complete != b.Complete || !reflect.DeepEqual(a.Items, b.Items) {
			t.Fatalf("%s candidates:\nstand-in %+v %v\ntarget   %+v %v", principal, a, err1, b, err2)
		}
		for _, c := range a.Items {
			x, err1 := standin.LedgerEntries(deadline(t), who, c.TransactionRef)
			y, err2 := target.LedgerEntries(deadline(t), who, kind+c.TransactionRef)
			for i := range y.Entries {
				y.Entries[i].TransactionRef = strings.TrimPrefix(y.Entries[i].TransactionRef, kind)
			}
			if err1 != nil || err2 != nil || x.Unavailable != y.Unavailable || !reflect.DeepEqual(x.Entries, y.Entries) {
				t.Fatalf("%s ledger:\nstand-in %+v %v\ntarget   %+v %v", c.TransactionRef, x, err1, y, err2)
			}
			compared++
		}
	}
	if suffixes != 2 {
		t.Errorf("the stand-in states %d account suffixes; want one for each of the 2 transactions with a payee", suffixes)
	}
	if compared < 4 {
		t.Fatalf("only %d transactions compared", compared)
	}
}
