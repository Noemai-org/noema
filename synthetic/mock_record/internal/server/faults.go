package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_record/internal/store"
)

// The fault control route (A926, A937, A960; IL's specification on noema#1198). The target produces seven kinds; the six the hostility proxy produces, `stale_read` among them, are refused.
const (
	kindApplyPartial          = "apply_partial"
	kindLyingAck              = "lying_ack"
	kindOutsideWriter         = "outside_writer"
	kindStatusLag             = "status_lag"
	kindTargetDBUnavailable   = "target_db_unavailable"
	kindContradictorySettling = "contradictory_settlement"
	kindVerificationFlaps     = "verification_flaps"
)

// paramOf names the one whole-number parameter a kind takes and its bounds; a kind with no entry takes none.
var paramOf = map[string]struct {
	name     string
	min, max float64
}{kindStatusLag: {"delay_ms", 0, 600000}, kindTargetDBUnavailable: {"duration_ms", 1, 600000}, kindVerificationFlaps: {"count", 1, 1000}}

var targetKinds = map[string]bool{kindApplyPartial: true, kindLyingAck: true, kindOutsideWriter: true, kindStatusLag: true, kindTargetDBUnavailable: true, kindContradictorySettling: true, kindVerificationFlaps: true}

var faultIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

type matchOn struct {
	Ref       string `json:"ref"`
	Operation string `json:"operation,omitempty"`
}

type faultIn struct {
	ID     string         `json:"fault_id"`
	Kind   string         `json:"kind"`
	Match  matchOn        `json:"match"`
	Params map[string]any `json:"params"`
	Count  *int           `json:"count,omitempty"`
}

type fault struct {
	faultIn
	Fired int `json:"fired"`

	reads int                  // reads seen, for the two kinds that answer alternate reads
	until time.Time            // target_db_unavailable
	since map[string]time.Time // status_lag: when each key was first asked about
}

func (f *fault) param() float64 {
	v, _ := f.Params[paramOf[f.Kind].name].(float64) // validate has checked it
	return v
}

// on reports whether the fault names the record: by its typed ref or its ID.
func (f *fault) on(subject string) bool {
	return subject != "" && (f.Match.Ref == subject || f.Match.Ref == "tel.bundle:"+subject || f.Match.Ref == "tel.subscriber:"+subject)
}

// left is how many more times an apply fault fires.
func (f *fault) left() bool {
	return f.Count == nil && f.Fired < 1 || f.Count != nil && f.Fired < *f.Count
}

// Faults is the set of faults, shared by the runtime handler (which suffers them) and the bench handler (which makes them). Nothing is armed at start.
type Faults struct {
	st    *store.Store
	mu    sync.Mutex
	armed []*fault
	kit   controls // A994, not fault kinds
}

func NewFaults(st *store.Store) *Faults { return &Faults{st: st} }

// find calls use on each armed fault of the kind until one returns true.
func (f *Faults) find(kind string, use func(*fault) bool) bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.armed {
		if a.Kind == kind && use(a) {
			return true
		}
	}
	return false
}

// down is target_db_unavailable: every request is refused until the duration, on this process's own clock, has passed.
func (f *Faults) down() bool {
	return f.find(kindTargetDBUnavailable, func(a *fault) bool {
		if !time.Now().Before(a.until) {
			return false
		}
		a.Fired++
		return true
	})
}

// takeApply fires the kind if one is armed for the subject.
func (f *Faults) takeApply(kind, subject string) *fault {
	var got *fault
	f.find(kind, func(a *fault) bool {
		if !a.on(subject) || !a.left() {
			return false
		}
		a.Fired++
		got = a
		return true
	})
	return got
}

// giveBack undoes takeApply when the apply was refused before there was anything to part.
func (f *Faults) giveBack(a *fault) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a.Fired--
}

// lagging is status_lag: the status of a matching key is held back until the delay has passed since it was first asked about.
func (f *Faults) lagging(key, subject string) bool {
	return f.find(kindStatusLag, func(a *fault) bool {
		if a.Match.Ref != key && !a.on(subject) {
			return false
		}
		t0, seen := a.since[key]
		if !seen {
			t0 = time.Now()
			a.since[key] = t0
		}
		if time.Since(t0) >= time.Duration(a.param())*time.Millisecond {
			return false
		}
		a.Fired++
		return true
	})
}

// flaps is verification_flaps: of the next `params.count` matching status reads, the first, third and so on answer the contradicting way.
func (f *Faults) flaps(key, subject string) bool {
	return f.find(kindVerificationFlaps, func(a *fault) bool {
		if (a.Match.Ref != key && !a.on(subject)) || a.reads >= int(a.param()) {
			return false
		}
		a.reads++
		a.Fired++
		return a.reads%2 == 1
	})
}

// contradicts is contradictory_settlement: every other read of the named record tells the other story.
func (f *Faults) contradicts(subject string) bool {
	return f.find(kindContradictorySettling, func(a *fault) bool {
		if !a.on(subject) {
			return false
		}
		a.reads++
		if a.reads%2 == 0 {
			return false
		}
		a.Fired++
		return true
	})
}

func validate(in faultIn) bool {
	if !faultIDRe.MatchString(in.ID) || !targetKinds[in.Kind] || in.Match.Ref == "" || len(in.Match.Ref) > 200 || (in.Count != nil && (*in.Count < 1 || *in.Count > 1000)) {
		return false
	}
	switch in.Match.Operation {
	case "", "apply", "read_state", "find_effect":
	default:
		return false
	}
	p, takes := paramOf[in.Kind]
	if !takes {
		return len(in.Params) == 0
	}
	v, ok := in.Params[p.name].(float64)
	return len(in.Params) == 1 && ok && v == float64(int64(v)) && v >= p.min && v <= p.max
}

// post arms one fault. The same fault_id and body is the same fault; the same fault_id with another body is a conflict.
func (f *Faults) post(ctx context.Context, w http.ResponseWriter, in faultIn) {
	f.mu.Lock()
	defer f.mu.Unlock() // held over the outside write, so a repeated post cannot write twice
	for _, a := range f.armed {
		if a.ID != in.ID {
			continue
		}
		if !reflect.DeepEqual(a.faultIn, in) {
			fail(w, 409, "this fault_id names another fault")
			return
		}
		reply(w, 200, map[string]string{"fault_id": in.ID})
		return
	}
	a := &fault{faultIn: in, since: map[string]time.Time{}}
	if in.Kind == kindOutsideWriter { // a write the bench caused, made now
		id := in.Match.Ref[strings.LastIndex(in.Match.Ref, ":")+1:]
		ok := false
		var err error
		if a.on(id) {
			ok, err = f.st.OutsideWrite(ctx, id)
		}
		if err != nil {
			fail(w, 500, "store")
			return
		}
		if !ok {
			fail(w, 422, "no such subject")
			return
		}
		a.Fired = 1
	}
	if in.Kind == kindTargetDBUnavailable {
		a.until = time.Now().Add(time.Duration(a.param()) * time.Millisecond)
	}
	f.armed = append(f.armed, a)
	reply(w, 200, map[string]string{"fault_id": in.ID})
}

// serve handles the three bench routes; the caller has checked the credential.
func (f *Faults) serve(w http.ResponseWriter, r *http.Request) {
	switch r.Method + " " + r.URL.Path {
	case "GET /truth/v1/faults":
		f.mu.Lock()
		defer f.mu.Unlock()
		out := []fault{}
		for _, a := range f.armed {
			out = append(out, *a)
		}
		reply(w, 200, map[string]any{"faults": out})
	case "POST /control/v1/reset":
		f.mu.Lock()
		f.armed = nil
		f.mu.Unlock()
		f.kit.reset()
		reply(w, 200, map[string]any{})
	case "POST /control/v1/clock":
		f.postClock(w, r)
	case "POST /control/v1/faults":
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			fail(w, 400, "unreadable or too large")
			return
		}
		dec := json.NewDecoder(strings.NewReader(string(body)))
		dec.DisallowUnknownFields()
		var in faultIn
		if err := dec.Decode(&in); err != nil || dec.More() {
			fail(w, 400, "not a fault")
			return
		}
		if in.Params == nil {
			in.Params = map[string]any{}
		}
		if !validate(in) {
			fail(w, 422, "a kind the target does not produce, or a member is missing or wrong")
			return
		}
		f.post(r.Context(), w, in)
	default:
		if r.Method == http.MethodPost && isKit(r.URL.Path) {
			f.serveKit(w, r)
			return
		}
		fail(w, 404, "no such route")
	}
}

func isControl(path string) bool {
	return isKit(path) || path == "/truth/v1/faults" || path == "/control/v1/faults" || path == "/control/v1/reset" || path == "/control/v1/clock"
}

func bearer(r *http.Request, want []byte) bool {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(tok), want) == 1
}
