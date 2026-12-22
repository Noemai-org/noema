package proxy

import (
	"encoding/json"
	"net/http"
	"time"
)

// The attempt log (ENV-21, A903): one line per write the proxy forwarded, each retry its own line. It records attempts only. Effects are never counted from it: they are counted from the target's own state at the
// end of the run. It holds no header, body, path or key value. A line is added before the request is sent, so one still waiting reads "pending". SYNTHETIC.

const (
	noResponse = "no_response" // sent, and no answer came back: the target may or may not have acted
	pending    = "pending"
)

// AttemptEntry is one forwarded write.
type AttemptEntry struct {
	Seq               int    `json:"seq"`
	Target            string `json:"target"`
	Operation         string `json:"operation"`
	RouteClass        string `json:"route_class"`
	Method            string `json:"method"`
	IdempotencyKeySHA string `json:"idempotency_key_sha256,omitempty"`
	ResponseClass     string `json:"response_class"` // what the target answered, not what the caller was told: "2xx" to "5xx", "no_response" or "pending"
	SentAt            string `json:"sent_at"`
	DoneAt            string `json:"done_at,omitempty"`
}

// attempt records that c is about to be sent and returns the function that records the answer.
func (s *Server) attempt(c *call) func(string) {
	stamp := func() string {
		now, _ := s.clock.now()
		return now.Format(time.RFC3339Nano)
	}
	sent := stamp()
	l := s.reqlog
	l.mu.Lock()
	defer l.mu.Unlock()
	l.attemptTotal++
	if len(l.attempts) >= l.limit {
		return func(string) {}
	}
	at, generation := len(l.attempts), l.generation
	l.attempts = append(l.attempts, AttemptEntry{Seq: l.attemptTotal, Target: c.rt.Target, Operation: c.rt.Operation, RouteClass: c.rt.Class, Method: c.method,
		IdempotencyKeySHA: c.lw.e.IdempotencyKeySHA, ResponseClass: pending, SentAt: sent})
	return func(class string) {
		done := stamp()
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.generation == generation { // a reset in between forgot the line
			l.attempts[at].ResponseClass, l.attempts[at].DoneAt = class, done
		}
	}
}

// getAttempts serves GET /control/v1/attempts.
func (s *Server) getAttempts(w http.ResponseWriter, _ *http.Request) {
	l := s.reqlog
	l.mu.Lock()
	entries := append([]AttemptEntry{}, l.attempts...)
	generation, dropped := l.generation, l.attemptTotal-len(l.attempts)
	l.mu.Unlock()
	controlJSON(w, 200, map[string]any{"clock_source": "SYNTHETIC", "entries": entries, "dropped": dropped, "generation": generation})
}

// bodyKeyDigest is the digest of the top-level idempotency_key of a JSON body, or "".
func bodyKeyDigest(body []byte) string {
	var b struct {
		Key string `json:"idempotency_key"`
	}
	if json.Unmarshal(body, &b) != nil || b.Key == "" {
		return ""
	}
	return digest([]byte(b.Key))
}
