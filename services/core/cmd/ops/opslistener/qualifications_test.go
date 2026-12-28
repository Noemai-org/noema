package opslistener_test

// EXE-15 (REQ-OPS-006, REQ-SEC-004, REQ-SEC-006; INV-12, INV-34, AGENT-10; A1024, A1046; SYNTHETIC): the route that signs and stores a connector qualification record. The operator names the
// tenant in the path and sends the record WITHOUT a signature: the signature is the ops process's own act, made after the evidence check, so a body that carries `sig`, or any member the
// contract does not have, is refused and nothing is called. Identity is the verified certificate's name only. The answers are a closed set that names nothing.

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type qualCall struct {
	tenant string
	rec    contracts.ConnectorQualificationRecordV1
	caller controlplane.Caller
}

type fakeQualifications struct {
	mu    sync.Mutex
	calls []qualCall
	err   error
}

func (f *fakeQualifications) Provision(_ context.Context, tenant string, r contracts.ConnectorQualificationRecordV1, c controlplane.Caller) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, qualCall{tenant, r, c})
	return f.err
}

func (f *fakeQualifications) got() []qualCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]qualCall(nil), f.calls...)
}

const qualPath = "/v1/ops/tenants/" + tenant + "/connector-qualifications"

// qualBody is a SYNTHETIC unsigned record in the contract's own member names.
const qualBody = `{"schema_version":"1.0","connector_id":"x-conn","command":"x.cmd","tier":"A","qualified_at":"2026-12-05T08:00:00Z","valid_until":"2026-12-05T10:00:00Z",` +
	`"absence_conditions":{"in_flight_horizon_seconds":30,"retry_horizon_seconds":3600,"dedup_window_seconds":86400,"read_your_writes":false,"lag_bound_seconds":120},` +
	`"missing_guarantees":[],"kit_run_sha256":"sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"}`

func TestAnOperatorProvisionsAnUnsignedRecordAsTheCertificateName(t *testing.T) { // REQ-OPS-006, INV-12, A1024
	w := newWorld(t)
	w.start()
	code, body, err := w.do(w.client(w.operator), http.MethodPost, qualPath, qualBody)
	if err != nil || code != http.StatusOK || body != `{"qualification":"provisioned"}` {
		t.Fatalf("status %d, %q, err %v", code, body, err)
	}
	calls := w.qual.got()
	if len(calls) != 1 || calls[0].tenant != tenant || calls[0].caller != (controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: operator}) {
		t.Fatalf("calls %+v", calls)
	}
	r := calls[0].rec
	lag := int64(120)
	if r.ConnectorId != "x-conn" || r.Command != "x.cmd" || r.Tier != contracts.ConnectorQualificationRecordV1TierA || r.QualifiedAt != "2026-12-05T08:00:00Z" || r.ValidUntil != "2026-12-05T10:00:00Z" ||
		r.SchemaVersion != "1.0" || r.AbsenceConditions.LagBoundSeconds == nil || *r.AbsenceConditions.LagBoundSeconds != lag || r.AbsenceConditions.DedupWindowSeconds != 86400 ||
		len(r.MissingGuarantees) != 0 || !strings.HasPrefix(string(r.KitRunSha256), "sha256:") || r.Sig != (contracts.CommonV1Sig{}) || r.Attestations != nil {
		t.Fatalf("record %+v", r)
	}
}

func TestAnAttestationInTheBodyReachesTheProvisioner(t *testing.T) { // A1020, A1041
	w := newWorld(t)
	w.start()
	body := strings.Replace(strings.Replace(qualBody, `"schema_version":"1.0"`, `"schema_version":"1.1"`, 1), `"tier":"A"`, `"tier":"B"`, 1)
	body = strings.Replace(body, `"missing_guarantees":[]`, `"missing_guarantees":["NO_PER_ORIGINAL_RULE"]`, 1)
	body = strings.TrimSuffix(body, "}") + `,"attestations":[{"stands_for":"NO_PER_ORIGINAL_RULE","attested_by":"usr_synthA","attested_at":"2026-12-05T08:00:00Z","expires_at":"2026-12-05T09:00:00Z"}]}`
	if code, b, err := w.do(w.client(w.operator), http.MethodPost, qualPath, body); err != nil || code != http.StatusOK {
		t.Fatalf("status %d, %q, err %v", code, b, err)
	}
	calls := w.qual.got()
	if len(calls) != 1 || calls[0].rec.Attestations == nil || len(*calls[0].rec.Attestations) != 1 || (*calls[0].rec.Attestations)[0].ExpiresAt != "2026-12-05T09:00:00Z" {
		t.Fatalf("calls %+v", calls)
	}
}

func TestARecordBodyThatIsNotExactlyAnUnsignedRecordCallsNothing(t *testing.T) { // INV-34, AGENT-10, A1024
	for name, body := range map[string]string{
		"no body":                        "",
		"a signature supplied":           strings.TrimSuffix(qualBody, "}") + `,"sig":{"key_id":"qualification.hmac.1","value":"00"}}`,
		"a member the contract lacks":    strings.TrimSuffix(qualBody, "}") + `,"approved_by":"usr_x"}`,
		"a principal in the body":        strings.TrimSuffix(qualBody, "}") + `,"principal":"usr_x"}`,
		"not json":                       `tier A`,
		"a json array":                   `[` + qualBody + `]`,
		"two records":                    qualBody + qualBody,
		"a record and trailing text":     qualBody + ` x`,
		"a tier that is not A, B or C":   strings.Replace(qualBody, `"tier":"A"`, `"tier":"D"`, 1),
		"a missing member":               strings.Replace(qualBody, `"command":"x.cmd",`, ``, 1),
		"a null member":                  strings.Replace(qualBody, `"command":"x.cmd"`, `"command":null`, 1),
		"a guarantee the contract lacks": strings.Replace(qualBody, `"missing_guarantees":[]`, `"missing_guarantees":["NO_SUCH"]`, 1),
		"a huge body":                    strings.TrimSuffix(qualBody, "}") + `,"connector_note":"` + strings.Repeat("a", 20000) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.start()
			code, b, err := w.do(w.client(w.operator), http.MethodPost, qualPath, body)
			if err != nil || code != http.StatusBadRequest || b != `{"error":"bad_request"}` || len(w.qual.got()) != 0 {
				t.Fatalf("status %d, %q, calls %d, err %v; want 400 and no call", code, b, len(w.qual.got()), err)
			}
		})
	}
}

func TestAQualificationRouteWithATenantOutsideTheGrammarCallsNothing(t *testing.T) { // REQ-SEC-004
	w := newWorld(t)
	w.start()
	for _, tn := range []string{"ten_", "TEN_aa", "ten_a%20b", "ten_a.b", "aa"} {
		code, _, err := w.do(w.client(w.operator), http.MethodPost, "/v1/ops/tenants/"+tn+"/connector-qualifications", qualBody)
		if err != nil || code == http.StatusOK {
			t.Errorf("%s: status %d, err %v", tn, code, err)
		}
	}
	if n := len(w.qual.got()); n != 0 {
		t.Fatalf("%d calls", n)
	}
}

func TestTheQualificationRouteMapsTheProvisionersAnswers(t *testing.T) { // AGENT-13: a closed set that names nothing
	for name, c := range map[string]struct {
		err  error
		want int
		body string
	}{
		"no login for the tenant":     {opslistener.ErrQualificationNoTenant, http.StatusNotFound, `{"error":"not_found"}`},
		"the evidence does not allow": {opslistener.ErrQualificationRefused, http.StatusUnprocessableEntity, `{"error":"refused"}`},
		"the record already exists":   {opslistener.ErrQualificationExists, http.StatusConflict, `{"error":"exists"}`},
		"a forbidden caller":          {controlplane.ErrForbidden, http.StatusForbidden, `{"error":"forbidden"}`},
		"no identity":                 {controlplane.ErrCaller, http.StatusUnauthorized, `{"error":"not_authenticated"}`},
		"anything else":               {errors.New("db at 10.0.0.1 password=hunter2"), http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		w := newWorld(t)
		w.qual.err = c.err
		w.start()
		if code, body, err := w.do(w.client(w.operator), http.MethodPost, qualPath, qualBody); err != nil || code != c.want || body != c.body {
			t.Errorf("%s: status %d, %q, err %v; want %d %q", name, code, body, err, c.want, c.body)
		}
	}
}

func TestTheQualificationRouteNeedsAVerifiedCertificateAndPost(t *testing.T) { // REQ-SEC-006, INV-12
	w := newWorld(t)
	w.start()
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: w.srvPool, Time: func() time.Time { return synthNow }}}}
	if code, _, err := w.do(c, http.MethodPost, qualPath, qualBody); err == nil && code == http.StatusOK {
		t.Fatal("a request with no certificate was served")
	}
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		if code, _, err := w.do(w.client(w.operator), m, qualPath, qualBody); err != nil || code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status %d, err %v", m, code, err)
		}
	}
	if n := len(w.qual.got()); n != 0 {
		t.Fatalf("%d calls", n)
	}
}
