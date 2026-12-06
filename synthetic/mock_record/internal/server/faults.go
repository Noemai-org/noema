package server

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_record/internal/store"
)

// The seven kinds the target produces (A926, A937). The six the hostility proxy produces, `stale_read` among them, are refused by the control route.
const (
	kindApplyPartial          = "apply_partial"
	kindLyingAck              = "lying_ack"
	kindOutsideWriter         = "outside_writer"
	kindStatusLag             = "status_lag"
	kindTargetDBUnavailable   = "target_db_unavailable"
	kindContradictorySettling = "contradictory_settlement"
	kindVerificationFlaps     = "verification_flaps"
)

var targetKinds = map[string]bool{kindApplyPartial: true, kindLyingAck: true, kindOutsideWriter: true, kindStatusLag: true, kindTargetDBUnavailable: true, kindContradictorySettling: true, kindVerificationFlaps: true}

type fault struct {
	Kind   string         `json:"kind"`
	Params map[string]any `json:"params"`
}

// Faults is the set of armed faults, shared by the runtime handler (which suffers them) and the bench handler (which arms them). Nothing is armed at start.
type Faults struct {
	st       *store.Store
	mu       sync.Mutex
	armed    []fault
	reads    int
	finds    int
	lagStart map[string]time.Time
}

func NewFaults(st *store.Store) *Faults { return &Faults{st: st, lagStart: map[string]time.Time{}} }

func (f *Faults) has(kind string) (fault, bool) {
	if f == nil {
		return fault{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.armed {
		if a.Kind == kind {
			return a, true
		}
	}
	return fault{}, false
}

// tick counts one read_state (kind "read") or find_effect ("find") and says whether this call is an odd one.
func (f *Faults) odd(counter *int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	*counter++
	return *counter%2 == 1
}

// lagging reports whether the answer for the key is still held back: the delay runs from the first time the key is asked about while the fault is armed.
func (f *Faults) lagging(key string, delayMS int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	t0, ok := f.lagStart[key]
	if !ok {
		t0 = time.Now()
		f.lagStart[key] = t0
	}
	return time.Since(t0) < time.Duration(delayMS)*time.Millisecond
}

func validate(in fault) bool {
	switch in.Kind {
	case kindStatusLag:
		d, ok := in.Params["delay_ms"].(float64)
		return len(in.Params) == 1 && ok && d == float64(int64(d)) && d >= 0 && d <= 600000
	case kindOutsideWriter:
		s, ok := in.Params["subject"].(string)
		return len(in.Params) == 1 && ok && nameOK(s)
	default:
		return targetKinds[in.Kind] && len(in.Params) == 0
	}
}

func nameOK(s string) bool { return len(s) >= 1 && len(s) <= 64 && !strings.ContainsAny(s, "/:? ") }

// control serves /truth/v1/faults on the bench listener: PUT replaces the armed set with the plan's faults, GET lists, DELETE clears. A plan with any other kind is refused whole.
func (f *Faults) control(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		reply(w, 200, map[string]any{"faults": f.list()})
	case http.MethodDelete:
		f.set(nil)
		reply(w, 200, map[string]any{"faults": []fault{}})
	case http.MethodPut:
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			fail(w, 400, "unreadable or too large")
			return
		}
		dec := json.NewDecoder(strings.NewReader(string(body)))
		dec.DisallowUnknownFields()
		var plan struct {
			Faults []fault `json:"faults"`
		}
		if err := dec.Decode(&plan); err != nil || dec.More() {
			fail(w, 400, "not a plan")
			return
		}
		for i := range plan.Faults {
			if plan.Faults[i].Params == nil {
				plan.Faults[i].Params = map[string]any{}
			}
			if !validate(plan.Faults[i]) {
				fail(w, 422, "a kind the target does not produce, or its params are wrong")
				return
			}
		}
		for _, in := range plan.Faults {
			if in.Kind != kindOutsideWriter {
				continue
			}
			ok, err := f.st.OutsideWrite(r.Context(), in.Params["subject"].(string))
			if err != nil {
				fail(w, 500, "store")
				return
			}
			if !ok {
				fail(w, 422, "no such subject")
				return
			}
		}
		f.set(plan.Faults)
		reply(w, 200, map[string]any{"faults": f.list()})
	default:
		fail(w, 404, "no such route")
	}
}

func (f *Faults) list() []fault {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fault{}, f.armed...)
}

func (f *Faults) set(in []fault) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.armed, f.reads, f.finds, f.lagStart = in, 0, 0, map[string]time.Time{}
}

func bearer(r *http.Request, want []byte) bool {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(tok), want) == 1
}
