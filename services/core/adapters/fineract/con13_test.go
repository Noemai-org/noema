package fineract

// CON-13 (REQ-CAP-007, REQ-EXE-010; INV-07, AGENT-08): two findings of the conformance suite (services/core/platform/connectorsdk/conformance). SYNTHETIC.

import (
	"net/http"
	"testing"
)

func TestARequestOfAnotherContractVersionIsRefusedAndNothingIsSent(t *testing.T) {
	f, c, _ := setup(t)
	r := request(cmdDeposit, key1, version(t, c, account), money())
	r.SchemaVersion = "2.0"
	if got := apply(t, c, r); got.Result != "REFUSED" || len(f.writes) != 0 {
		t.Fatalf("%+v %v", got, f.writes)
	}
	r.SchemaVersion = "1.7" // a later minor of the same contract is the same contract
	if got := apply(t, c, r); got.Result != "APPLIED" {
		t.Fatalf("%+v", got)
	}
}

func TestAWriteWhoseConnectionIsLostIsSentOnceNotResentByTheTransport(t *testing.T) {
	f, c, _ := setup(t)
	v := version(t, c, account) // the read leaves a connection the write will reuse
	f.answer = func(w http.ResponseWriter) bool {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_ = conn.Close() // the answer is lost: the client cannot tell whether the write committed
		}
		return true
	}
	got := apply(t, c, request(cmdDeposit, key1, v, money()))
	f.mu.Lock() // the double's handler goroutine may still be recording the request
	sent := len(f.writes)
	f.mu.Unlock()
	if got.Result != "TRANSPORT_UNKNOWN" || sent != 1 {
		t.Fatalf("%+v: %d write requests for one apply (the Go transport resends a request that carries an Idempotency-Key header)", got, sent)
	}
}
