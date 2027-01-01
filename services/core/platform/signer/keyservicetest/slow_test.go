package keyservicetest

// SEC-24 (INV-07, INV-29; design note §4.4): a slow service never answers. The double's FaultSlow held a request and then returned from the handler, and net/http turns that into a 200 with an empty body
// that a client reads as an answer. A slow service that is released, or whose client has gone, must leave the client with no answer at all.

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAReleasedSlowRequestGetsNoAnswerAtAll(t *testing.T) {
	s := New(t, "slow", "<ref>")
	s.SetFault(FaultSlow)
	s.Release()
	body := `{"KeyId":"<ref>","Message":"bQ==","MessageType":"RAW","SigningAlgorithm":"ED25519_SHA_512"}`
	req, err := http.NewRequest(http.MethodPost, s.URL()+"/", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Amz-Target", "TrentService.Sign")
	done := make(chan error, 1)
	go func() {
		resp, err := s.Client().Do(req)
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			t.Errorf("a released slow request was answered: status %d, %d bytes", resp.StatusCode, len(b))
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("the client got an answer")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the released request was never ended")
	}
}
