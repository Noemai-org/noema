package read

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/targetread"
)

// ENV-26 (REQ-ENV-009, REQ-ENV-012; A913, A989; INV-07, INV-12, AGENT-25). The fakes answer in the shapes proven live: the identity service of noema#1199 and
// Apache Fineract's savings account with its transactions (the members the qualified connector of noema#1209 reads, and `note`, probed in noema#1377).

// exponent is the currency's number of decimal places, from the one table that holds it (contracts/currencies.json, M1).
var exponent = sync.OnceValue(func() int {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "contracts", "currencies.json"))
	if err != nil {
		panic(err)
	}
	var table struct {
		Currencies map[string]struct {
			Exponent *int `json:"exponent"`
		} `json:"currencies"`
	}
	if err := json.Unmarshal(raw, &table); err != nil || table.Currencies["NGN"].Exponent == nil {
		panic("the currency table has no exponent for the fake's currency")
	}
	return *table.Currencies["NGN"].Exponent
})

type fakeBook struct {
	principals map[string][]string // principal -> account refs
	rows       map[int64][]string  // savings id -> transaction rows, as JSON
	external   map[int64]string    // savings id -> the account's externalId
	status     int                 // when set, every account read answers it
	unlabelled bool
	asked      []string
}

func (f *fakeBook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.asked = append(f.asked, r.Method+" "+r.URL.RequestURI())
	if id, ok := strings.CutPrefix(r.URL.Path, "/v1/principals/"); ok {
		refs, known := f.principals[id]
		if !f.unlabelled {
			w.Header().Set("X-Test-Synthetic", "true")
		}
		if !known || r.Header.Get("Authorization") != "Bearer read-token" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"principal": map[string]any{"principal_id": id, "account_refs": refs, "roles": []string{"customer"}, "beneficiaries": []any{}}})
		return
	}
	user, password, _ := r.BasicAuth()
	if user != "reader" || password != "read-password" || r.Header.Get("Fineract-Platform-TenantId") != "bank_a" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/v1/savingsaccounts/"), 10, 64)
	external, found := f.external[id]
	if !found || r.URL.RawQuery != "associations=transactions" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _ = w.Write([]byte(`{"id":` + strconv.FormatInt(id, 10) + `,"externalId":"` + external + `","currency":{"code":"NGN","decimalPlaces":` + strconv.Itoa(exponent()) + `},"transactions":[` + strings.Join(f.rows[id], ",") + `]}`))
}

func row(id int, external, kind, amount, note string, reversed bool) string {
	b, _ := json.Marshal(map[string]any{"id": id, "externalId": external, "reversed": reversed, "date": []int{2026, 10, 1}, "amount": json.Number(amount), "note": note,
		"transactionType": map[string]bool{kind: true}})
	return string(b)
}

func note(at, counterparty string) string {
	return `{"v":"tx-note.v1","synthetic":true,"at":"` + at + `","counterparty":"` + counterparty + `"}`
}

const openingNote = `{"v":"tx-note.v1","synthetic":true,"opening":true}`

func book(t *testing.T) (*fakeBook, *Accounts) {
	t.Helper()
	f := &fakeBook{
		principals: map[string][]string{"prn_0001": {"acc_1"}, "prn_0002": {"acc_2"}},
		external:   map[int64]string{11: "acc_1", 22: "acc_2"},
		rows: map[int64][]string{
			11: {
				row(1, "open-1", "deposit", "100000.000000", openingNote, false),
				row(2, "TX100", "withdrawal", "5000.500000", note("2026-10-01T07:10:00+01:00", "ben_0001"), false),
				row(3, "TX200", "deposit", "70.000000", note("2026-10-01T09:00:00+01:00", ""), false),
				row(4, "", "amountHold", "10.000000", "", false),
			},
			22: {row(5, "TX900", "withdrawal", "5000.500000", note("2026-10-01T07:00:00+01:00", "ben_0009"), false)},
		},
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	for name, content := range map[string]string{"token": "read-token\n", "password": "read-password\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, err := NewAccounts(AccountsConfig{
		Tenant: "ten_aa", RefPrefix: "x.tx:", DataSource: "test-book",
		Identity: targetread.Source{BaseURL: srv.URL, TokenFile: filepath.Join(dir, "token"), SyntheticHeader: "X-Test-Synthetic", DataSource: "test-identity"},
		Core:     CoreBank{BaseURL: srv.URL, Tenant: "bank_a", User: "reader", PasswordFile: filepath.Join(dir, "password")},
		Accounts: map[string]int64{"acc_1": 11, "acc_2": 22}, HTTP: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, a
}

func find(t *testing.T, a *Accounts, q adapters.TransactionQuery) (adapters.CandidatePage, error) {
	if q.Limit == 0 {
		q.Limit = 10
	}
	return a.FindCandidates(deadline(t), scope, q)
}

func refs(p adapters.CandidatePage) string {
	var out []string
	for _, c := range p.Items {
		out = append(out, c.TransactionRef)
	}
	return strings.Join(out, " ")
}

func TestCandidatesAreThePrincipalsPostingsWithTheTimeAndCounterpartyOfTheNote(t *testing.T) {
	_, a := book(t)
	got, err := find(t, a, adapters.TransactionQuery{})
	if err != nil {
		t.Fatal(err)
	}
	want := adapters.Candidate{TransactionRef: "x.tx:TX100", AccountRef: "acc_1", Direction: adapters.DirectionOutgoing, AmountMinor: 500050, Currency: "NGN",
		Counterparty: "ben_0001", OccurredAt: "2026-10-01T07:10:00+01:00"}
	if refs(got) != "x.tx:TX200 x.tx:TX100" || got.Items[1] != want || got.Items[0].Direction != adapters.DirectionIncoming || got.Items[0].Counterparty != "" || !got.Complete ||
		got.Provenance.Validate() != nil || got.Provenance.DataSource != "test-book" {
		t.Fatalf("%+v", got)
	}
	for name, c := range map[string]struct {
		q    adapters.TransactionQuery
		want string
	}{
		"from":         {adapters.TransactionQuery{From: "2026-10-01T08:00:00+01:00"}, "x.tx:TX200"},
		"to":           {adapters.TransactionQuery{To: "2026-10-01T08:00:00+01:00"}, "x.tx:TX100"},
		"amount range": {adapters.TransactionQuery{AmountMinMinor: 500050, AmountMaxMinor: 500050}, "x.tx:TX100"},
		"counterparty": {adapters.TransactionQuery{Counterparty: "ben_0001"}, "x.tx:TX100"},
		"own account":  {adapters.TransactionQuery{AccountRef: "acc_1"}, "x.tx:TX200 x.tx:TX100"},
	} {
		p, err := find(t, a, c.q)
		if err != nil || refs(p) != c.want {
			t.Errorf("%s: %q %v, want %q", name, refs(p), err, c.want)
		}
	}
	if _, err := find(t, a, adapters.TransactionQuery{Limit: 1}); failure(err) != adapters.ReadMalformed {
		t.Errorf("more rows than the limit are never cut: %v", err)
	}
	if _, err := find(t, a, adapters.TransactionQuery{Cursor: "x"}); failure(err) != adapters.ReadInvalid {
		t.Errorf("a cursor: %v", err)
	}
}

func TestNothingOfAnotherPrincipalIsReadOrOwned(t *testing.T) {
	f, a := book(t)
	if _, err := find(t, a, adapters.TransactionQuery{AccountRef: "acc_2"}); failure(err) != adapters.ReadNotFound {
		t.Errorf("another principal's account looks absent: %v", err)
	}
	if _, err := a.LedgerEntries(deadline(t), scope, "x.tx:TX900"); failure(err) != adapters.ReadNotFound {
		t.Errorf("another principal's transaction looks absent: %v", err)
	}
	for ref, want := range map[string]bool{"x.tx:TX100": true, "x.tx:TX900": false, "x.tx:TX404": false} {
		if owns, err := a.Owns(deadline(t), scope, ref); err != nil || owns != want {
			t.Errorf("%s: %v %v", ref, owns, err)
		}
	}
	for _, asked := range f.asked {
		if strings.Contains(asked, "/savingsaccounts/22") {
			t.Errorf("another principal's account was read: %s", asked)
		}
	}
	f.asked = nil
	stranger := adapters.Scope{TenantID: "ten_aa", PrincipalID: "prn_0404"}
	if _, err := a.FindCandidates(deadline(t), stranger, adapters.TransactionQuery{Limit: 10}); failure(err) != adapters.ReadUnauthorized {
		t.Errorf("an unknown principal: %v", err)
	}
	other := adapters.Scope{TenantID: "ten_bb", PrincipalID: "prn_0001"}
	if _, err := a.FindCandidates(deadline(t), other, adapters.TransactionQuery{Limit: 10}); failure(err) != adapters.ReadUnauthorized {
		t.Errorf("another tenant: %v", err)
	}
	f.external[11] = "acc_2" // the account map points at someone else's account
	if got, err := find(t, a, adapters.TransactionQuery{}); failure(err) != adapters.ReadMalformed || len(got.Items) != 0 {
		t.Errorf("an account that is not the one asked for: %v %+v", err, got)
	}
}

func TestAPostingWhoseNoteCannotBeReadIsUnknownNeverGuessed(t *testing.T) {
	good := note("2026-10-01T07:10:00+01:00", "ben_0001")
	for name, bad := range map[string]string{
		"missing":             "",
		"free text":           "SYNTHETIC transfer",
		"no time":             `{"v":"tx-note.v1","synthetic":true,"counterparty":"ben_0001"}`,
		"no counterparty":     `{"v":"tx-note.v1","synthetic":true,"at":"2026-10-01T07:10:00+01:00"}`,
		"a day, not a time":   note("2026-10-01", "ben_0001"),
		"another version":     strings.Replace(good, "tx-note.v1", "tx-note.v2", 1),
		"not labelled":        strings.Replace(good, `"synthetic":true,`, "", 1),
		"an extra member":     strings.Replace(good, "}", `,"x":1}`, 1),
		"a member twice":      strings.Replace(good, "}", `,"counterparty":"ben_0002"}`, 1),
		"something after it":  good + "{}",
		"opening with a time": `{"v":"tx-note.v1","synthetic":true,"opening":true,"at":"2026-10-01T07:10:00+01:00"}`,
	} {
		f, a := book(t)
		f.rows[11][1] = row(2, "TX100", "withdrawal", "5000.500000", bad, false)
		got, err := find(t, a, adapters.TransactionQuery{})
		if err != nil || refs(got) != "x.tx:TX200" || got.Complete || got.ProvesAbsence() {
			t.Errorf("%s: candidates %q complete=%v %v", name, refs(got), got.Complete, err)
		}
		ledger, err := a.LedgerEntries(deadline(t), scope, "x.tx:TX100")
		if err != nil || !ledger.Unavailable || len(ledger.Entries) != 0 {
			t.Errorf("%s: ledger %+v %v", name, ledger, err)
		}
	}
	for name, odd := range map[string]string{
		"an unknown row type":     row(9, "TX300", "interestPosting", "1.000000", good, false),
		"a posting without an id": row(9, "", "deposit", "1.000000", good, false),
		"a part of a minor unit":  row(9, "TX300", "deposit", "1.005000", good, false),
	} {
		f, a := book(t)
		f.rows[11] = append(f.rows[11], odd)
		if got, err := find(t, a, adapters.TransactionQuery{}); err != nil || got.Complete || refs(got) != "x.tx:TX200 x.tx:TX100" {
			t.Errorf("%s: %q complete=%v %v", name, refs(got), got.Complete, err)
		}
	}
}

func TestTheLedgerReadGivesThePostingAndAReversalOnlyWhenItsTimeIsKnown(t *testing.T) {
	f, a := book(t)
	got, err := a.LedgerEntries(deadline(t), scope, "x.tx:TX100")
	if err != nil {
		t.Fatal(err)
	}
	posted := adapters.LedgerEntry{EntryID: "le_TX100_1", AccountRef: "acc_1", TransactionRef: "x.tx:TX100", EntryType: adapters.EntryDebit, AmountMinor: 500050, Currency: "NGN",
		PostingStatus: adapters.PostingPosted, PostedAt: "2026-10-01T07:10:00+01:00", Version: 1}
	if got.Unavailable || len(got.Entries) != 1 || got.Entries[0] != posted || got.Provenance.Validate() != nil {
		t.Fatalf("%+v", got)
	}
	withReversal := strings.Replace(note("2026-10-01T07:10:00+01:00", "ben_0001"), "}", `,"reversed_at":"2026-10-01T07:11:00+01:00"}`, 1)
	f.rows[11][1] = row(2, "TX100", "withdrawal", "5000.500000", withReversal, true)
	got, err = a.LedgerEntries(deadline(t), scope, "x.tx:TX100")
	original, reversal := posted, posted
	original.PostingStatus, original.Version = adapters.PostingReversed, 2
	reversal.EntryID, reversal.EntryType, reversal.PostedAt = "le_TX100_2", adapters.EntryReversal, "2026-10-01T07:11:00+01:00"
	if err != nil || len(got.Entries) != 2 || got.Entries[0] != original || got.Entries[1] != reversal {
		t.Fatalf("reversed: %+v %v", got, err)
	}
	f.rows[11][1] = row(2, "TX100", "withdrawal", "5000.500000", note("2026-10-01T07:10:00+01:00", "ben_0001"), true)
	if got, err = a.LedgerEntries(deadline(t), scope, "x.tx:TX100"); err != nil || !got.Unavailable || len(got.Entries) != 0 {
		t.Fatalf("a reversal with no known time is unknown: %+v %v", got, err)
	}
}

func TestAFailedAccountReadIsUnavailable(t *testing.T) {
	for _, status := range []int{408, 429, 500, 503, 302} {
		f, a := book(t)
		f.status = status
		_, e1 := find(t, a, adapters.TransactionQuery{})
		_, e2 := a.LedgerEntries(deadline(t), scope, "x.tx:TX100")
		_, e3 := a.Owns(deadline(t), scope, "x.tx:TX100")
		if failure(e1) != adapters.ReadUnavailable || failure(e2) != adapters.ReadUnavailable || failure(e3) != adapters.ReadUnavailable {
			t.Errorf("%d: %v / %v / %v", status, e1, e2, e3)
		}
	}
	f, a := book(t)
	f.unlabelled = true
	if _, err := find(t, a, adapters.TransactionQuery{}); failure(err) != adapters.ReadMalformed {
		t.Errorf("identity not labelled synthetic: %v", err)
	}
}
