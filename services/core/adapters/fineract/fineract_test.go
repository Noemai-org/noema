package fineract

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// A SYNTHETIC double of the HTTP shapes of Apache Fineract 1.16.1 that the adapter uses. It is a test double of a shape, not a failure mode (AGENT-12).
type fake struct {
	mu     sync.Mutex
	tx     map[string][]map[string]any // account id -> transactions
	next   int
	writes []string // "METHOD path?query user key"
	paths  []string // "METHOD path?query" of every request
	reads  []string // user of each read
	answer func(w http.ResponseWriter) bool
	mobile string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	user, _, _ := r.BasicAuth()
	f.paths = append(f.paths, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/"), "/")
	if r.Method == http.MethodGet {
		f.reads = append(f.reads, user)
		if parts[0] == "clients" {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 5, "mobileNo": f.mobile})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 12, "currency": map[string]any{"code": "NGN", "decimalPlaces": 2},
			"summary": map[string]any{"accountBalance": 100.5}, "savingsAmountOnHold": 0, "transactions": f.tx[parts[1]]})
		return
	}
	raw, _ := io.ReadAll(r.Body)
	f.writes = append(f.writes, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+user+" "+r.Header.Get("Idempotency-Key")+" "+string(raw))
	if f.answer != nil && f.answer(w) {
		return
	}
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	if parts[0] == "clients" {
		f.mobile, _ = body["mobileNo"].(string)
		_, _ = w.Write([]byte(`{"clientId":5}`))
		return
	}
	cmd := r.URL.Query().Get("command")
	if cmd == "undo" {
		for _, t := range f.tx[parts[1]] {
			if strconv.Itoa(t["id"].(int)) == parts[3] {
				t["reversed"] = true
			}
		}
		_, _ = w.Write([]byte(`{"resourceId":` + parts[3] + `}`))
		return
	}
	// The pinned source's rules (SavingsAccountTransactionDataValidator): a deposit needs a payment type; a hold needs a reason and takes no note.
	_, paid := body["paymentTypeId"]
	_, reason := body["reasonForBlock"]
	_, noted := body["note"]
	if (cmd == "deposit" && (!paid || reason)) || (cmd == "holdAmount" && (!reason || paid || noted)) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	f.next++
	f.tx[parts[1]] = append(f.tx[parts[1]], map[string]any{"id": f.next, "externalId": body["externalId"], "reversed": false, "date": []int{2026, 12, 5},
		"transactionType": map[string]any{"deposit": cmd == "deposit", "amountHold": cmd == "holdAmount"}})
	_, _ = w.Write([]byte(`{"resourceId":` + strconv.Itoa(f.next) + `}`))
}

const (
	cmdUndo    = "x.cmd.undo_posting"
	cmdHold    = "x.cmd.place_hold"
	cmdDeposit = "x.cmd.credit_back"
	cmdContact = "x.cmd.update_contact"
	key1       = contracts.CommonV1IdempotencyKeyId("idk_v1_" + "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	key2       = contracts.CommonV1IdempotencyKeyId("idk_v1_" + "ff112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	account    = "x.account:12"
)

func setup(t *testing.T) (*fake, *Connector, Config) {
	t.Helper()
	f := &fake{tx: map[string][]map[string]any{}, next: 100, mobile: "0800000001"}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	cred := func(name string) Credential {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("synthetic-"+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return Credential{User: name, PasswordFile: p}
	}
	cfg := Config{BaseURL: srv.URL + "/api", FineractTenant: "synthetic_tenant", Tenant: "ten_aa", Write: cred("writer"), Read: cred("reader"),
		Commands:    map[string]Op{cmdUndo: Undo, cmdHold: Hold, cmdDeposit: Deposit, cmdContact: ClientUpdate},
		SavingsKind: "x.account", ClientKind: "x.contact", PaymentTypeID: 1, Zone: time.UTC, Clock: clock.NewManual(time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)),
		HTTP: &http.Client{Timeout: time.Second}}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return f, c, cfg
}

func request(command string, key contracts.CommonV1IdempotencyKeyId, version string, params map[string]any) contracts.ActionConnectorV1ApplyRequest {
	p := map[string]contracts.ActionConnectorV1ApplyRequestParamsValue{}
	for k, v := range params {
		raw, _ := json.Marshal(v)
		p[k] = raw
	}
	subject, _ := params["subject_ref"].(string) // the grant's subject (A886) is the one the parameters name, unless a test says otherwise
	return contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: "ten_aa", SubjectRef: contracts.CommonV1ResourceRef(subject), Command: command, IdempotencyKey: key, ExpectedVersion: version, SlotKey: "slot-1", Params: p}
}

func money() map[string]any {
	return map[string]any{"subject_ref": account, "amount_minor": 1050, "currency": "NGN"}
}

func version(t *testing.T, c *Connector, subject string) string {
	t.Helper()
	got, err := c.ReadState(context.Background(), contracts.ActionConnectorV1ReadStateRequest{SchemaVersion: "1.0", Operation: "read_state", Kind: "request", TenantId: "ten_aa", SubjectRef: contracts.CommonV1ResourceRef(subject)})
	if err != nil {
		t.Fatal(err)
	}
	return got.VersionToken
}

type result struct {
	Result         string `json:"result"`
	Code           string `json:"code"`
	TransportClass string `json:"transport_class"`
}

// apply decodes the answer through the generated union, so an answer outside action-connector.v1 fails the test.
func apply(t *testing.T, c *Connector, r contracts.ActionConnectorV1ApplyRequest) result {
	t.Helper()
	raw := c.Apply(context.Background(), r)
	var checked contracts.ActionConnectorV1ApplyResponse
	if err := json.Unmarshal(raw, &checked); err != nil {
		t.Fatalf("not an apply response: %v %s", err, raw)
	}
	var out result
	_ = json.Unmarshal(raw, &out)
	return out
}

func find(t *testing.T, c *Connector, key contracts.CommonV1IdempotencyKeyId, subject string) string {
	t.Helper()
	raw := c.FindEffect(context.Background(), contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: "1.0", Operation: "find_effect", Kind: "request", TenantId: "ten_aa", SubjectRef: contracts.CommonV1ResourceRef(subject), IdempotencyKey: key})
	var checked contracts.ActionConnectorV1FindEffectResponse
	if err := json.Unmarshal(raw, &checked); err != nil {
		t.Fatalf("not a find_effect response: %v %s", err, raw)
	}
	var out result
	_ = json.Unmarshal(raw, &out)
	return out.Result
}

// A878, BD-08, INV-05: releasing a hold is prohibited; the adapter refuses any release command and sends nothing.
func TestTheAdapterRefusesAnyReleaseCommandAndSendsNothing(t *testing.T) {
	f, c, _ := setup(t)
	for _, command := range []string{"x.cmd.release_hold", "x.cmd.releaseamount", "x.cmd.hold_release"} {
		got := apply(t, c, request(command, key1, "v", map[string]any{"subject_ref": account, "transaction_id": 101}))
		if got.Result != "REFUSED" || got.Code != "PROHIBITED_CAPABILITY" {
			t.Fatalf("%s: %+v", command, got)
		}
	}
	if len(f.writes) != 0 || len(f.reads) != 0 {
		t.Fatalf("something was sent: %v %v", f.writes, f.reads)
	}
}

func TestADeploymentWithoutAPaymentTypeIsRefused(t *testing.T) {
	_, _, cfg := setup(t)
	cfg.PaymentTypeID = 0
	if _, err := New(cfg); err == nil {
		t.Fatal("accepted: every deposit would be refused by the target")
	}
}

// A878: there is no way to configure a release either, and the source holds no release request.
func TestNoConfigurationAndNoSourceCanReleaseAHold(t *testing.T) {
	_, _, cfg := setup(t)
	for name, commands := range map[string]map[string]Op{
		"a release command name":   {"x.cmd.release_hold": Undo},
		"a release operation":      {cmdUndo: Op("releaseAmount")},
		"an operation named other": {cmdUndo: Op("release")},
		"no command":               {},
	} {
		cfg.Commands = commands
		if _, err := New(cfg); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	files, _ := filepath.Glob("*.go")
	for _, p := range files {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(src)), "releaseamount\"") || strings.Contains(string(src), "command=release") {
			t.Errorf("%s holds a release request", p)
		}
	}
}

// INV-38, REQ-EXE-007: the write uses the write credential, reads use the read credential, and the key fits Fineract's 50 character column without losing a byte.
func TestADepositUsesTheWriteCredentialAndAKeyFineractCanHold(t *testing.T) {
	f, c, _ := setup(t)
	if got := apply(t, c, request(cmdDeposit, key1, version(t, c, account), money())); got.Result != "APPLIED" {
		t.Fatalf("%+v", got)
	}
	if len(f.writes) != 1 {
		t.Fatalf("%v", f.writes)
	}
	field := strings.SplitN(f.writes[0], " ", 5)
	if field[1] != "/api/v1/savingsaccounts/12/transactions?command=deposit" || field[2] != "writer" || len(field[3]) != 43 {
		t.Fatalf("%q", field)
	}
	for _, want := range []string{`"externalId":"` + string(key1) + `"`, `"transactionAmount":"10.50"`, `"transactionDate":"05 December 2026"`} {
		if !strings.Contains(field[4], want) {
			t.Errorf("body lacks %s: %s", want, field[4])
		}
	}
	for _, u := range f.reads {
		if u != "reader" {
			t.Fatalf("a read used %q", u)
		}
	}
	if headerKey(key1) == headerKey(key2) || headerKey(key1) != field[3] {
		t.Fatal("the header key is not a one to one image of the Noema key")
	}
}

func TestAStaleVersionIsAConflictAndNothingIsWritten(t *testing.T) {
	f, c, _ := setup(t)
	old := version(t, c, account)
	apply(t, c, request(cmdDeposit, key1, old, money()))
	if got := apply(t, c, request(cmdDeposit, key2, old, money())); got.Result != "VERSION_CONFLICT" || len(f.writes) != 1 {
		t.Fatalf("%+v %v", got, f.writes)
	}
}

func TestTheSameKeyAgainIsADuplicateAndWritesOnce(t *testing.T) {
	f, c, _ := setup(t)
	old := version(t, c, account)
	apply(t, c, request(cmdHold, key1, old, money()))
	if got := apply(t, c, request(cmdHold, key1, old, money())); got.Result != "DUPLICATE" || len(f.writes) != 1 || !strings.Contains(f.writes[0], "command=holdAmount") {
		t.Fatalf("%+v %v", got, f.writes)
	}
}

// INV-07: a timeout, a 5xx, "still processing" and an unreadable answer are unknown outcomes, never a success or a failure.
func TestAnUnclearAnswerIsUnknownAndARefusalIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		wait   time.Duration
		want   result
	}{
		"still processing":   {425, `{}`, 0, result{Result: "TRANSPORT_UNKNOWN", TransportClass: "SILENCE"}},
		"server error":       {500, `{}`, 0, result{Result: "TRANSPORT_UNKNOWN", TransportClass: "SERVER_ERROR"}},
		"conflict":           {409, `{}`, 0, result{Result: "TRANSPORT_UNKNOWN", TransportClass: "SERVER_ERROR"}},
		"unreadable success": {200, `<html>`, 0, result{Result: "TRANSPORT_UNKNOWN", TransportClass: "UNPARSEABLE"}},
		"success without id": {200, `{}`, 0, result{Result: "TRANSPORT_UNKNOWN", TransportClass: "UNPARSEABLE"}},
		"redirect":           {302, ``, 0, result{Result: "TRANSPORT_UNKNOWN", TransportClass: "UNPARSEABLE"}},
		"timeout":            {200, `{}`, 1500 * time.Millisecond, result{Result: "TRANSPORT_UNKNOWN", TransportClass: "TIMEOUT"}},
		"domain refusal":     {403, `{}`, 0, result{Result: "REFUSED", Code: "TARGET_REFUSED"}},
		"validation refusal": {400, `{}`, 0, result{Result: "REFUSED", Code: "TARGET_REFUSED"}},
	} {
		f, conn, _ := setup(t)
		v := version(t, conn, account)
		f.answer = func(w http.ResponseWriter) bool {
			time.Sleep(c.wait)
			if c.status == 302 {
				w.Header().Set("Location", "/elsewhere")
			}
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
			return true
		}
		if got := apply(t, conn, request(cmdDeposit, key1, v, money())); got != c.want {
			t.Errorf("%s: %+v want %+v", name, got, c.want)
		}
	}
}

// Fineract scopes a key by action and entity, not by account or body: a cached answer proves nothing about this subject.
func TestACachedAnswerWithNoEffectOnTheSubjectIsNeverASuccess(t *testing.T) {
	f, c, _ := setup(t)
	v := version(t, c, account)
	f.answer = func(w http.ResponseWriter) bool {
		w.Header().Set("x-served-from-cache", "true")
		_, _ = w.Write([]byte(`{"resourceId":7}`))
		return true
	}
	if got := apply(t, c, request(cmdDeposit, key1, v, money())); got.Result != "TRANSPORT_UNKNOWN" {
		t.Fatalf("%+v", got)
	}
}

// INV-37, A886: a FOUND comes only from Fineract's own record of the named subject, also after a restart; absence is never claimed authoritative.
func TestFindEffectLooksAtTheNamedSubjectAlsoAfterARestart(t *testing.T) {
	_, c, cfg := setup(t)
	if got := find(t, c, key1, account); got != "NOT_YET_KNOWN" {
		t.Fatal(got)
	}
	apply(t, c, request(cmdDeposit, key1, version(t, c, account), money()))
	again, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := find(t, again, key1, account); got != "FOUND" {
		t.Fatalf("after a restart: %s", got)
	}
	if got := find(t, again, key2, account); got != "NOT_YET_KNOWN" {
		t.Fatal(got)
	}
	if got := find(t, again, key1, "x.account:13"); got != "NOT_YET_KNOWN" {
		t.Fatalf("an effect of account 12 was reported for account 13: %s", got)
	}
}

// A886: an apply whose parameters map to a different subject than the grant's is refused and nothing is written.
func TestParametersThatMapToAnotherSubjectAreRefused(t *testing.T) {
	f, c, _ := setup(t)
	v := version(t, c, account)
	named := request(cmdDeposit, key1, v, money())
	named.SubjectRef = "x.account:13"
	elsewhere := request(cmdUndo, key2, v, map[string]any{"subject_ref": account, "transaction_id": 999})
	for name, r := range map[string]contracts.ActionConnectorV1ApplyRequest{"the parameters name another account": named, "the transaction is not on the subject": elsewhere} {
		if got := apply(t, c, r); got.Result != "REFUSED" || got.Code != "SUBJECT_MISMATCH" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if len(f.writes) != 0 {
		t.Fatalf("%v", f.writes)
	}
}

// A878, BD-08: undoing a hold releases it. That is refused whatever the command is called, and so is undoing anything that is not a posting.
func TestUndoingAHoldIsAReleaseAndIsRefused(t *testing.T) {
	f, c, _ := setup(t)
	apply(t, c, request(cmdHold, key1, version(t, c, account), money()))
	got := apply(t, c, request(cmdUndo, key2, version(t, c, account), map[string]any{"subject_ref": account, "transaction_id": 101}))
	if got.Result != "REFUSED" || got.Code != "PROHIBITED_CAPABILITY" || len(f.writes) != 1 {
		t.Fatalf("%+v %v", got, f.writes)
	}
}

// A885, AGENT-21: a success answer is a transport fact. Only the subject's own record shows the effect; Fineract answers 200 and writes nothing when a key is reused on another account.
func TestASuccessAnswerThatLeftNoEffectOnTheSubjectIsUnknown(t *testing.T) {
	for name, c := range map[string]struct {
		command string
		params  map[string]any
	}{
		"deposit": {cmdDeposit, money()},
		"hold":    {cmdHold, money()},
		"undo":    {cmdUndo, map[string]any{"subject_ref": account, "transaction_id": 7}},
		"contact": {cmdContact, map[string]any{"subject_ref": "x.contact:5", "mobile_no": "0800000002"}},
	} {
		f, conn, _ := setup(t)
		f.tx["12"] = []map[string]any{{"id": 7, "externalId": "", "reversed": false, "date": []int{2026, 12, 5}, "transactionType": map[string]any{"deposit": true}}}
		subject, _ := c.params["subject_ref"].(string)
		v := version(t, conn, subject)
		f.answer = func(w http.ResponseWriter) bool {
			_, _ = w.Write([]byte(`{"resourceId":7,"clientId":5}`))
			return true
		}
		if got := apply(t, conn, request(c.command, key1, v, c.params)); got.Result != "TRANSPORT_UNKNOWN" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A887: the host comes only from the configuration, so the configuration's address may carry nothing else.
func TestABaseAddressWithUserInformationOrAQueryIsRefused(t *testing.T) {
	_, _, cfg := setup(t)
	for _, base := range []string{"https://user@bank.invalid/api", "https://bank.invalid/api?x=1", "https://bank.invalid/api#f", "file:///etc", "bank.invalid/api", "https:///api"} {
		cfg.BaseURL = base
		if _, err := New(cfg); err == nil {
			t.Errorf("%s was accepted", base)
		}
	}
}

func TestUndoAndContactUpdateUseTheirOneRoute(t *testing.T) {
	f, c, _ := setup(t)
	apply(t, c, request(cmdDeposit, key1, version(t, c, account), money()))
	got := apply(t, c, request(cmdUndo, key2, version(t, c, account), map[string]any{"subject_ref": account, "transaction_id": 101}))
	if got.Result != "APPLIED" || !strings.HasPrefix(f.writes[1], "POST /api/v1/savingsaccounts/12/transactions/101?command=undo writer ") {
		t.Fatalf("%+v %v", got, f.writes)
	}
	got = apply(t, c, request(cmdContact, key1, version(t, c, "x.contact:5"), map[string]any{"subject_ref": "x.contact:5", "mobile_no": "0800000002"}))
	if got.Result != "APPLIED" || !strings.HasPrefix(f.writes[2], "PUT /api/v1/clients/5? writer ") || !strings.HasSuffix(f.writes[2], `{"mobileNo":"0800000002"}`) {
		t.Fatalf("%+v %v", got, f.writes)
	}
}

func TestARequestOutsideTheAdaptersBoundsIsRefusedBeforeAnythingIsSent(t *testing.T) {
	f, c, _ := setup(t)
	other := request(cmdDeposit, key1, "v", money())
	other.TenantId = "ten_bb"
	for name, r := range map[string]contracts.ActionConnectorV1ApplyRequest{
		"another tenant":      other,
		"an unknown command":  request("x.cmd.adjust_balance", key1, "v", money()),
		"an unknown param":    request(cmdDeposit, key1, "v", map[string]any{"subject_ref": account, "amount_minor": 1, "currency": "NGN", "date": "x"}),
		"a negative amount":   request(cmdDeposit, key1, "v", map[string]any{"subject_ref": account, "amount_minor": -1, "currency": "NGN"}),
		"a wrong subject":     request(cmdDeposit, key1, "v", map[string]any{"subject_ref": "x.contact:5", "amount_minor": 1, "currency": "NGN"}),
		"a path in the id":    request(cmdDeposit, key1, "v", map[string]any{"subject_ref": "x.account:12..", "amount_minor": 1, "currency": "NGN"}),
		"an empty contact":    request(cmdContact, key1, "v", map[string]any{"subject_ref": "x.contact:5"}),
		"a malformed key":     request(cmdDeposit, "idk_v1_zz", "v", money()),
		"no transaction id":   request(cmdUndo, key1, "v", map[string]any{"subject_ref": account}),
		"a string for amount": request(cmdDeposit, key1, "v", map[string]any{"subject_ref": account, "amount_minor": "1", "currency": "NGN"}),
	} {
		if got := apply(t, c, r); got.Result != "REFUSED" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	v := version(t, c, account)
	if got := apply(t, c, request(cmdDeposit, key1, v, map[string]any{"subject_ref": account, "amount_minor": 1, "currency": "USD"})); got.Result != "REFUSED" || got.Code != "CURRENCY_MISMATCH" {
		t.Errorf("%+v", got)
	}
	if len(f.writes) != 0 {
		t.Fatalf("%v", f.writes)
	}
}

// REQ-CAP-007: describe states only what holds; what Fineract cannot give is stated as missing.
func TestDescribeIsContractValidAndClaimsNoPerOriginalRule(t *testing.T) {
	_, c, _ := setup(t)
	d := c.Describe()
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var back contracts.ActionConnectorV1DescribeResponse
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if len(d.Commands) != 4 {
		t.Fatalf("%s", raw)
	}
	for _, k := range d.Commands {
		if string(k.PerOriginalRule) != "NONE" || k.DedupWindowSeconds != 0 {
			t.Errorf("%s", raw)
		}
	}
	for _, w := range d.OtherWriters {
		if w.Fenced {
			t.Errorf("%s", raw)
		}
	}
}
