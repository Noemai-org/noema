// Package bench is the control and truth listener of mock_channel, on its own port with its own credential (A1885, A959). A connector never has either. SYNTHETIC.
package bench

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/auth"
	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/world"
)

const maxBody = 64 << 10

// maxAdvance is the longest step of the clock: 400 days, so that a year's horizon can be probed.
const maxAdvance = 400 * 24 * 3600

// New is the handler. channel is the one channel a foreign message is put in.
func New(w *world.World, credential, channel string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /control/v1/faults", func(rw http.ResponseWriter, r *http.Request) {
		var f world.Fault
		if !read(rw, r, &f) {
			return
		}
		if err := w.Arm(f); err != nil {
			answer(rw, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		answer(rw, http.StatusCreated, map[string]any{"fault_id": f.ID})
	})
	mux.HandleFunc("POST /control/v1/reset", func(rw http.ResponseWriter, _ *http.Request) {
		w.Reset()
		answer(rw, http.StatusOK, map[string]any{"reset": true})
	})
	mux.HandleFunc("POST /control/v1/release", func(rw http.ResponseWriter, _ *http.Request) {
		w.Release()
		answer(rw, http.StatusOK, map[string]any{"released": true})
	})
	mux.HandleFunc("POST /control/v1/clock", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Seconds int64 `json:"advance_seconds"`
		}
		if !read(rw, r, &in) {
			return
		}
		if in.Seconds < 0 || in.Seconds > maxAdvance {
			answer(rw, http.StatusBadRequest, map[string]any{"error": "advance_seconds is out of range"})
			return
		}
		now, err := w.Advance(time.Duration(in.Seconds) * time.Second)
		if err != nil {
			answer(rw, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		answer(rw, http.StatusOK, map[string]any{"now": now})
	})
	// Another author's message in the channel: a person, or an app that copies our metadata.
	mux.HandleFunc("POST /control/v1/messages", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			User     string          `json:"user"`
			BotID    string          `json:"bot_id"`
			Text     string          `json:"text"`
			Metadata json.RawMessage `json:"metadata"`
		}
		if !read(rw, r, &in) {
			return
		}
		if in.Text == "" || (in.User == "" && in.BotID == "") {
			answer(rw, http.StatusBadRequest, map[string]any{"error": "an author and a text are required"})
			return
		}
		a, err := w.Append(world.Arrival{Face: world.FaceChat, Channel: channel, User: in.User, BotID: in.BotID, Text: in.Text, Metadata: in.Metadata}, 0)
		if err != nil {
			answer(rw, http.StatusInternalServerError, map[string]any{"error": "the log could not be written"})
			return
		}
		answer(rw, http.StatusCreated, map[string]any{"ts": a.TS})
	})
	mux.HandleFunc("GET /truth/v1/log", func(rw http.ResponseWriter, _ *http.Request) {
		answer(rw, http.StatusOK, map[string]any{"synthetic": true, "now": w.Now(), "in_flight": w.Held(), "arrivals": w.Log()})
	})
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !auth.Same(auth.Bearer(r), credential) {
			answer(rw, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		mux.ServeHTTP(rw, r)
	})
}

// read decodes a closed body. It has answered when it returns false.
func read(rw http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		answer(rw, http.StatusBadRequest, map[string]any{"error": "the body is not the documented shape"})
		return false
	}
	return true
}

func answer(rw http.ResponseWriter, status int, v map[string]any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(v)
}
