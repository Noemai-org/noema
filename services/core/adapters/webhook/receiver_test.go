package webhook

// CON-15 (INV-37, INV-38; AGENT-13, AGENT-21): answers the simulator never gives, from a small receiver of the test that signs whatever it is told to. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

const subject = "noema.handoff:hof_A1"

var at = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

// receiver answers every request with one signed body; reply may answer it another way.
type receiver struct {
	body   string
	reply  func(http.ResponseWriter, *http.Request) bool
	posted []byte
}

func setup(t *testing.T) (*receiver, *target) {
	t.Helper()
	r := &receiver{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodPost {
			r.posted, _ = io.ReadAll(req.Body)
		}
		if r.reply != nil && r.reply(w, req) {
			return
		}
		w.Header().Set(receiptHeader, sign("SYNTHETIC-receipt", at, []byte(r.body)))
		_, _ = w.Write([]byte(r.body))
	}))
	t.Cleanup(s.Close)
	host := strings.TrimPrefix(s.URL, "http://")
	base, err := address(s.URL, host, true)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := func(name string) string {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("SYNTHETIC-"+name), 0o600); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(dir, name)
	}
	cfg := Config{System: "desk", Account: "one", SigningSecretFile: file("signing"), ReceiptSecretFile: file("receipt"), StatusTokenFile: file("status"), Clock: clock.NewManual(at)}
	return r, &target{cfg: cfg, api: newClient(base, 5*time.Second, 4<<10, true), sent: map[string]*dispatch{}}
}

func write() connectorsdk.Write {
	p := map[string]json.RawMessage{}
	for name := range params {
		p[name] = json.RawMessage(`"x"`)
	}
	return connectorsdk.Write{Subject: subject, Key: keyPrefix + strings.Repeat("a", 64), Digest: digestPrefix + strings.Repeat("b", 64), ExpectedVersion: noDelivery, Params: p}
}

// A receipt is an acknowledgement only if its signature verifies and it binds our reference and the digest of the exact body.
func TestAReceiptBindsTheReferenceAndTheBody(t *testing.T) {
	w := write()
	ref := reference("hof_A1", w.Key, w.Digest)
	good := func(raw []byte) receipt { return receipt{"r1", "hof_A1", ref, digestOf(raw), "2026-12-24T09:00:00Z"} }
	for name, c := range map[string]struct {
		change func(*receipt)
		secret string
		want   bool
	}{"good": {func(*receipt) {}, "SYNTHETIC-receipt", true}, "another secret": {func(*receipt) {}, "SYNTHETIC-signing", false}, "another handoff": {func(r *receipt) { r.Reference = "hof_B2" }, "SYNTHETIC-receipt", false},
		"another delivery": {func(r *receipt) { r.DeliveryReference += "0" }, "SYNTHETIC-receipt", false}, "another body": {func(r *receipt) { r.BodySHA256 = digestOf(nil) }, "SYNTHETIC-receipt", false}} {
		r, target := setup(t)
		r.reply = func(rw http.ResponseWriter, _ *http.Request) bool {
			rc := good(r.posted)
			c.change(&rc)
			raw, _ := json.Marshal(map[string]receipt{"receipt": rc})
			rw.Header().Set(receiptHeader, sign(c.secret, at, raw))
			_, _ = rw.Write(raw)
			return true
		}
		if got := target.Write(context.Background(), w); got.Status != 200 || got.BodyUnusable == c.want || target.sent["hof_A1"].receipted != c.want {
			t.Errorf("%s: %+v, receipted %v", name, got, target.sent["hof_A1"].receipted)
		}
	}
}

func TestAStatusIsReadOnlyIfItIsAboutUsAndAgreesWithItself(t *testing.T) {
	w := write()
	ref := reference("hof_A1", w.Key, w.Digest)
	held := func(id, handoff, ref, body string) string {
		return fmt.Sprintf(`[{"receipt_id":%q,"reference":%q,"delivery_reference":%q,"body_sha256":%q,"received_at":"2026-12-24T09:00:00Z"}]`, id, handoff, ref, body)
	}
	say := func(system, tenant, handoff, state, deliveries, asOf string) string {
		return fmt.Sprintf(`{"system":%q,"tenant":%q,"reference":%q,"state":%q,"deliveries":%s,"as_of":%q}`, system, tenant, handoff, state, deliveries, asOf)
	}
	const now, mine = "2026-12-24T09:00:00Z", "sha256:mine"
	for name, c := range map[string]struct {
		body string
		ok   bool
	}{
		"held":                         {say("desk", "one", "hof_A1", "RECEIVED", held("r1", "hof_A1", ref, mine), now), true},
		"not held":                     {say("desk", "one", "hof_A1", "NOT_RECEIVED", "[]", now), true},
		"another system":               {say("other", "one", "hof_A1", "NOT_RECEIVED", "[]", now), false},
		"another account":              {say("desk", "two", "hof_A1", "NOT_RECEIVED", "[]", now), false},
		"another handoff":              {say("desk", "one", "hof_B2", "NOT_RECEIVED", "[]", now), false},
		"held and nothing listed":      {say("desk", "one", "hof_A1", "RECEIVED", "[]", now), false},
		"not held and one listed":      {say("desk", "one", "hof_A1", "NOT_RECEIVED", held("r1", "hof_A1", ref, mine), now), false},
		"an unknown state":             {say("desk", "one", "hof_A1", "PENDING", "[]", now), false},
		"no time":                      {say("desk", "one", "hof_A1", "NOT_RECEIVED", "[]", ""), false},
		"a receipt of another handoff": {say("desk", "one", "hof_A1", "RECEIVED", held("r1", "hof_B2", ref, mine), now), false},
		"a reference that is not ours": {say("desk", "one", "hof_A1", "RECEIVED", held("r1", "hof_A1", "x", mine), now), false},
		"a reference of another":       {say("desk", "one", "hof_A1", "RECEIVED", held("r1", "hof_A1", strings.Replace(ref, "hof_A1", "hof_B2", 1), mine), now), false},
		"another body than we sent":    {say("desk", "one", "hof_A1", "RECEIVED", held("r1", "hof_A1", ref, "sha256:other"), now), false},
		"held under another key":       {say("desk", "one", "hof_A1", "RECEIVED", held("r1", "hof_A1", reference("hof_A1", keyPrefix+strings.Repeat("c", 64), w.Digest), "sha256:other"), now), true},
		"a receipt id with prose":      {say("desk", "one", "hof_A1", "RECEIVED", held("a b", "hof_A1", ref, mine), now), false},
		"not JSON":                     {"received", false},
		"too long":                     {say("desk", "one", "hof_A1", "NOT_RECEIVED", "[]", now) + strings.Repeat(" ", 4<<10), false},
	} {
		r, target := setup(t)
		target.sent["hof_A1"] = &dispatch{key: w.Key, digest: w.Digest, bodyDigest: mine}
		r.body = c.body
		if _, err := target.Read(context.Background(), subject); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestNoRedirectIsFollowedAndNoErrorCarriesACredential(t *testing.T) {
	elsewhere := 0
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere++ }))
	defer other.Close()
	r, target := setup(t)
	r.reply = func(rw http.ResponseWriter, req *http.Request) bool {
		http.Redirect(rw, req, other.URL, http.StatusTemporaryRedirect)
		return true
	}
	_, err := target.Read(context.Background(), subject)
	wire := target.Write(context.Background(), write())
	if err == nil || wire.Status != http.StatusTemporaryRedirect || connectorsdk.ClassifyWire(wire).Class != connectorsdk.WireUnknown || elsewhere != 0 {
		t.Errorf("read %v, write %+v, %d requests elsewhere", err, wire, elsewhere)
	}
	r.reply = func(http.ResponseWriter, *http.Request) bool { panic(http.ErrAbortHandler) }
	_, err = target.Read(context.Background(), subject)
	if err == nil || strings.Contains(err.Error(), "SYNTHETIC-") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("the error of a lost read: %v", err)
	}
}

func TestTheThreeCredentialsAreDifferentWords(t *testing.T) {
	r, target := setup(t)
	r.body = `{"system":"desk","tenant":"one"}`
	if id, err := target.Identity(context.Background()); err != nil || id != (connectorsdk.Identity{System: "desk", Tenant: "one"}) {
		t.Fatalf("%+v %v", id, err)
	}
	if err := os.WriteFile(target.cfg.SigningSecretFile, []byte("SYNTHETIC-receipt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Identity(context.Background()); err == nil {
		t.Error("the signing secret and the receipt secret are the same word, and Bind would succeed")
	}
}

// The status is read again for the proof: a delivery that shows up between the two reads is not absent.
func TestAbsenceIsNotProvenAgainstAStatusThatHoldsADelivery(t *testing.T) {
	w := write()
	r, target := setup(t)
	target.sent["hof_A1"] = &dispatch{key: w.Key, digest: w.Digest, signedAt: at}
	p := prover{target, Absence{ReplayWindow: time.Minute, SoleSender: true}}
	list := map[string]string{"NOT_RECEIVED": "[]", "RECEIVED": `[{"receipt_id":"r1"}]`}
	for state, want := range map[string]bool{"RECEIVED": false, "NOT_RECEIVED": true} {
		r.body = fmt.Sprintf(`{"system":"desk","tenant":"one","reference":"hof_A1","state":%q,"deliveries":%s,"as_of":"2026-12-24T09:01:01Z"}`, state, list[state])
		if _, proven := p.Absent(context.Background(), subject, w.Key); proven != want {
			t.Errorf("%s: proven %v", state, proven)
		}
	}
}

// EL's P2 on noema#1707 (AGENT-07, INV-07): the time of the receiver's signature is whole seconds, digits only. A signature whose time is anything else is not the receiver's statement, even when its MAC is right.
func TestAReceiverSignatureWhoseTimeIsNotWholeSecondsIsNotAccepted(t *testing.T) {
	const secret = "SYNTHETIC-receipt-secret"
	content := []byte(`{"state":"NOT_RECEIVED"}`)
	header := func(ts string) http.Header {
		h := http.Header{}
		h.Set(receiptHeader, "t="+ts+",v1="+fmt.Sprintf("%x", mac(secret, ts, content)))
		return h
	}
	if !signedBy(secret, header("1782291600"), content) {
		t.Fatal("a signature with a time of whole seconds was refused")
	}
	for _, bad := range []string{"", "abc", "-1", "+1782291600", "1782291600.5", " 1782291600", "0x1782291600", "99999999999999999999999"} {
		if signedBy(secret, header(bad), content) {
			t.Errorf("a signature with the time %q was accepted", bad)
		}
	}
}
