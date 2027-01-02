package targetread

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
)

// ENV-26 (REQ-ENV-009, REQ-ENV-012, INV-07, INV-12, AGENT-25). The fake answers exactly as the record services of noema#1199 do.

type fakeTarget struct {
	status    int
	body      string
	synthetic bool
	asked     []string
}

func (f *fakeTarget) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.asked = append(f.asked, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
	w.Header().Set("Content-Type", "application/json")
	if f.synthetic {
		w.Header().Set("X-Test-Synthetic", "true")
	}
	w.WriteHeader(f.status)
	_, _ = w.Write([]byte(f.body))
}

type owner struct {
	owns bool
	err  error
}

func (o *owner) Owns(context.Context, finread.Scope, string) (bool, error) { return o.owns, o.err }

func state(facts string) string {
	return `{"schema_version":"1.0","operation":"read_state","kind":"response","state":` + facts + `,"version_token":"v1","corrections":[],"as_of":"2026-10-01T09:41:00Z"}`
}

func switchFacts(status, final, raw string) string {
	return `{"amount_minor":125000,"currency":"NGN","status":"` + status + `","final":` + final + `,"status_effective_at":"2026-10-01T09:40:00Z","switch_ref":"sw_3001","raw_code":"` + raw +
		`","raw_code_label":"SYNTHETIC","destination_ack":true,"received_at":"2026-10-01T09:40:00Z"}`
}

const destinationFacts = `{"amount_minor":125000,"currency":"NGN","status":"RECEIVED","final":true,"status_effective_at":"2026-10-01T09:40:00Z","credit_state":"CREDITED","settlement_state":"REVERSAL_PENDING","effective_at":"2026-10-01T09:40:30Z"}`

func rail(t *testing.T) (*fakeTarget, *owner, *Rail) {
	t.Helper()
	f, o := &fakeTarget{status: 200, synthetic: true}, &owner{owns: true}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("read-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := Source{BaseURL: srv.URL, TokenFile: token, SyntheticHeader: "X-Test-Synthetic", DataSource: "test-source"}
	r, err := NewRail(Config{Tenant: "ten_aa", SubjectKind: "x.transfer", RefPrefix: "x.tx:", Switch: source, Destination: source, Owner: o, HTTP: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	return f, o, r
}

var scope = finread.Scope{TenantID: "ten_aa", PrincipalID: "prn_0001"}

func deadline(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func failure(err error) finread.ReadFailure {
	var re *finread.ReadError
	if errors.As(err, &re) {
		return re.Failure
	}
	return ""
}

func TestEachSwitchStatusMapsToTheCoresWordAndKeepsTheSourcesFinalFlag(t *testing.T) {
	for status, want := range map[string]struct {
		final    string
		raw      string
		semantic finread.SwitchSemanticStatus
	}{
		"SETTLED":   {"true", "SYN-00", finread.SwitchAccepted},
		"FAILED":    {"true", "SYN-05", finread.SwitchRejected},
		"TIMED_OUT": {"false", "SYN-91", finread.SwitchTimedOut},
		"PENDING":   {"false", "SYN-09", finread.SwitchPending},
	} {
		f, _, r := rail(t)
		f.body = state(switchFacts(status, want.final, want.raw))
		got, err := r.SwitchStatus(deadline(t), scope, "x.tx:TX-3001")
		if err != nil {
			t.Fatalf("%s: %v", status, err)
		}
		rec := got.Record
		if got.Unavailable || rec.SemanticStatus != want.semantic || rec.IsTerminal != (want.final == "true") || rec.RawCode != want.raw || rec.TransactionRef != "x.tx:TX-3001" ||
			rec.SwitchRef != "sw_3001" || !rec.DestinationAck || rec.ReceivedAt != "2026-10-01T09:40:00Z" || rec.Validate() != nil || got.Provenance.Validate() != nil || rec.RawPayloadHash != got.Provenance.RawHash {
			t.Errorf("%s: %+v %+v", status, rec, got.Provenance)
		}
		if f.asked[0] != "GET /v1/records/x.transfer:TX-3001?tenant_id=ten_aa Bearer read-token" {
			t.Errorf("asked %q", f.asked[0])
		}
	}
}

func TestTheDestinationReadCarriesCreditAndSettlementAsTwoFacts(t *testing.T) {
	f, _, r := rail(t)
	f.body = state(destinationFacts)
	got, err := r.DestinationStatus(deadline(t), scope, "x.tx:TX-3001")
	if err != nil {
		t.Fatal(err)
	}
	want := finread.DestinationStatus{TransactionRef: "x.tx:TX-3001", CreditState: finread.CreditCredited, SettlementState: finread.SettlementReversalPending,
		EffectiveAt: "2026-10-01T09:40:30Z", ObservedAt: "2026-10-01T09:41:00Z"}
	if got.Status != want || got.Unavailable || got.Provenance.DataSource != "test-source" || got.Provenance.Validate() != nil {
		t.Fatalf("%+v", got)
	}
}

func TestNothingIsSentForWhatThePrincipalDoesNotOwn(t *testing.T) {
	cases := map[string]struct {
		scope finread.Scope
		ref   string
		owns  bool
		err   error
		want  finread.ReadFailure
	}{
		"another principal's transfer": {scope, "x.tx:TX-3002", false, nil, finread.ReadNotFound},
		"ownership unreadable":         {scope, "x.tx:TX-3001", true, errors.New("down"), finread.ReadUnavailable},
		"another tenant":               {finread.Scope{TenantID: "ten_bb", PrincipalID: "prn_0001"}, "x.tx:TX-3001", true, nil, finread.ReadUnauthorized},
		"no principal":                 {finread.Scope{TenantID: "ten_aa"}, "x.tx:TX-3001", true, nil, finread.ReadInvalid},
		"a reference that is a path":   {scope, "x.tx:../truth", true, nil, finread.ReadInvalid},
		"a reference with a colon":     {scope, "a:b", true, nil, finread.ReadInvalid},
		"a second colon":               {scope, "x.tx:a:b", true, nil, finread.ReadInvalid},
		"another kind of reference":    {scope, "x.case:TX-3001", true, nil, finread.ReadInvalid},
		"a bare id":                    {scope, "TX-3001", true, nil, finread.ReadInvalid},
	}
	for name, c := range cases {
		f, o, r := rail(t)
		o.owns, o.err = c.owns, c.err
		_, e1 := r.SwitchStatus(deadline(t), c.scope, c.ref)
		_, e2 := r.DestinationStatus(deadline(t), c.scope, c.ref)
		if failure(e1) != c.want || failure(e2) != c.want || len(f.asked) != 0 {
			t.Errorf("%s: %v / %v, asked %v", name, e1, e2, f.asked)
		}
	}
	f, _, r := rail(t)
	if _, err := r.SwitchStatus(context.Background(), scope, "x.tx:TX-3001"); failure(err) != finread.ReadInvalid || len(f.asked) != 0 {
		t.Errorf("without a deadline: %v", err)
	}
}

func TestAFailureIsUnavailableAndAnAnswerThatCannotBeReadIsMalformed(t *testing.T) {
	good := state(switchFacts("SETTLED", "true", "SYN-00"))
	for name, c := range map[string]struct {
		status    int
		body      string
		synthetic bool
		want      finread.ReadFailure
	}{
		"408":                    {408, `{}`, true, finread.ReadUnavailable},
		"429":                    {429, `{}`, true, finread.ReadUnavailable},
		"500":                    {500, `{}`, true, finread.ReadUnavailable},
		"503":                    {503, good, true, finread.ReadUnavailable},
		"a redirect":             {302, `{}`, true, finread.ReadUnavailable},
		"404":                    {404, `{}`, true, finread.ReadNotFound},
		"401":                    {401, `{}`, true, finread.ReadUnauthorized},
		"403":                    {403, `{}`, true, finread.ReadUnauthorized},
		"400":                    {400, `{}`, true, finread.ReadInvalid},
		"not labelled synthetic": {200, good, false, finread.ReadMalformed},
		"not json":               {200, `settled`, true, finread.ReadMalformed},
		"another operation":      {200, strings.Replace(good, `"read_state"`, `"find_effect"`, 1), true, finread.ReadMalformed},
		"an unknown status":      {200, state(switchFacts("SUCCESS", "true", "SYN-00")), true, finread.ReadMalformed},
		"no final flag":          {200, state(strings.Replace(switchFacts("SETTLED", "true", "SYN-00"), `"final":true,`, "", 1)), true, finread.ReadMalformed},
		"no raw code":            {200, state(switchFacts("SETTLED", "true", "")), true, finread.ReadMalformed},
		"an empty state":         {200, state(`{}`), true, finread.ReadMalformed},
	} {
		f, _, r := rail(t)
		f.status, f.body, f.synthetic = c.status, c.body, c.synthetic
		got, err := r.SwitchStatus(deadline(t), scope, "x.tx:TX-3001")
		if failure(err) != c.want || got.Record.SemanticStatus != "" {
			t.Errorf("%s: %v %+v, want %s", name, err, got.Record, c.want)
		}
	}
	f, _, r := rail(t)
	f.body = state(strings.Replace(destinationFacts, `"settlement_state":"REVERSAL_PENDING",`, "", 1))
	if _, err := r.DestinationStatus(deadline(t), scope, "x.tx:TX-3001"); failure(err) != finread.ReadMalformed {
		t.Errorf("a destination without a settlement state: %v", err)
	}
}

func TestARailWithoutAnOwnershipCheckIsRefused(t *testing.T) {
	_, _, _ = rail(t) // the full configuration is accepted
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("t"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := Source{BaseURL: "http://127.0.0.1:1", TokenFile: token, SyntheticHeader: "X-Test-Synthetic", DataSource: "test-source"}
	if _, err := NewRail(Config{Tenant: "ten_aa", SubjectKind: "x.transfer", RefPrefix: "x.tx:", Switch: source, Destination: source}); err == nil {
		t.Fatal("a rail with no Owner reads for anyone")
	}
}
