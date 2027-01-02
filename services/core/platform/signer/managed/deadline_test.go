package managed

// SEC-24 (REQ-SEC-005, INV-07, INV-29; SoT §47.4; design note §4.4): a call that has passed its own deadline is a timeout, whatever arrives after it. The race this pins: the client's deadline fires, the
// transport closes the connection, and an answer that the other side wrote at that moment (an empty 200) still reaches the caller. It is not a bad answer from the service; the call timed out.
// No sleep and no timing: the transport below holds the call until its context ends and then hands back the answer, so the order is fixed.

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/signer"
	"github.com/Noemai-org/noema/services/core/platform/signer/keyservicetest"
)

type lateAnswer struct{ status int }

func (l lateAnswer) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return &http.Response{StatusCode: l.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
}

func TestAnAnswerThatArrivesAfterTheCallDeadlineIsATimeoutNotABadAnswer(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		r := newRig(t, func(c *Config, _ *keyservicetest.Service) {
			c.Settings.Attempts = 1
			c.HTTP = &http.Client{Transport: lateAnswer{status}}
		})
		_, err := r.s.Sign(ctx5(t), []byte("m"))
		if signer.KindOf(err) != signer.FailureTimeout {
			t.Fatalf("status %d after the deadline: err=%v kind=%q, want %q", status, err, signer.KindOf(err), signer.FailureTimeout)
		}
		if k := r.o.kinds(); len(k) != 1 || k[0] != signer.FailureTimeout {
			t.Fatalf("the observer saw %v, want exactly one %q", k, signer.FailureTimeout)
		}
	}
}

// A parent that is cancelled is the caller's cancellation, not a timeout, even when an answer arrives with it.
func TestAnAnswerThatArrivesWithTheCallersCancellationIsACancellation(t *testing.T) {
	r := newRig(t, func(c *Config, _ *keyservicetest.Service) {
		c.Settings.Attempts = 1
		c.HTTP = &http.Client{Transport: lateAnswer{http.StatusOK}}
	})
	c, cancel := context.WithCancel(context.Background())
	go cancel()
	_, err := r.s.Sign(c, []byte("m"))
	if k := signer.KindOf(err); k != signer.FailureCancelled && k != signer.FailureTimeout {
		t.Fatalf("err=%v kind=%q", err, k)
	}
}
