package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// The qualification kit's controls (A994): bench listener and bench credential only, and not fault kinds. They are not listed with the faults.
//
// A hold is bounded by maxHold so a held apply still finishes inside RequestDeadline, and the in-flight horizon the target declares stays true.
const maxHold = RequestDeadline - time.Second

type hold struct {
	ref     string
	d       time.Duration
	taken   bool
	release chan struct{}
}

type controls struct {
	mu     sync.Mutex
	holds  []*hold
	midway []string // refs whose next apply fails part way and rolls back
}

func names(ref, subject string) bool {
	return (&fault{faultIn: faultIn{Match: matchOn{Ref: ref}}}).on(subject)
}

// waitFor returns the wait of the next unused hold on the subject, or nil.
func (c *controls) waitFor(subject string) func(context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, h := range c.holds {
		if !h.taken && names(h.ref, subject) {
			h.taken = true
			return func(ctx context.Context) {
				select {
				case <-h.release:
				case <-time.After(h.d):
				case <-ctx.Done(): // the request ended, or the clock dropped the dispatch (A1031)
				}
				c.drop(h)
			}
		}
	}
	return nil
}

// drop forgets a hold that has ended, so release does not count it.
func (c *controls) drop(ended *hold) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holds = slices.DeleteFunc(c.holds, func(h *hold) bool { return h == ended })
}

// takeMidway reports, once for each request, whether the subject's next apply is to fail part way.
func (c *controls) takeMidway(subject string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, ref := range c.midway {
		if names(ref, subject) {
			c.midway = append(c.midway[:i], c.midway[i+1:]...)
			return true
		}
	}
	return false
}

// release lets every held apply go on and drops every hold; it returns how many applies were being held.
func (c *controls) releaseAll() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, h := range c.holds {
		if h.taken {
			select {
			case <-h.release:
				continue
			default:
				n++
			}
		}
		close(h.release)
	}
	c.holds = nil
	return n
}

func (c *controls) reset() {
	c.releaseAll()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.midway = nil
}

type controlIn struct {
	Ref        string `json:"ref"`
	DurationMS *int   `json:"duration_ms"`
}

// serveKit handles the four kit routes; the caller has checked the credential and the method.
func (f *Faults) serveKit(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		fail(w, 400, "unreadable or too large")
		return
	}
	var in controlIn
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.More() {
		fail(w, 400, "not a control request")
		return
	}
	hasRef := in.Ref != "" && len(in.Ref) <= 200
	switch r.URL.Path {
	case "/control/v1/subjects":
		if in != (controlIn{}) {
			fail(w, 422, "takes no member")
			return
		}
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			fail(w, 500, "random")
			return
		}
		id := "BND-K" + hex.EncodeToString(b)
		if err := f.st.NewBundle(r.Context(), id); err != nil {
			fail(w, 500, "store")
			return
		}
		reply(w, 200, map[string]string{"ref": "tel.bundle:" + id, "version_token": "v1"})
	case "/control/v1/hold":
		d := maxHold
		if in.DurationMS != nil {
			d = time.Duration(*in.DurationMS) * time.Millisecond
		}
		if !hasRef || d < time.Millisecond || d > maxHold {
			fail(w, 422, "needs ref, and duration_ms from 1 to 4000")
			return
		}
		f.kit.mu.Lock()
		f.kit.holds = append(f.kit.holds, &hold{ref: in.Ref, d: d, release: make(chan struct{})})
		f.kit.mu.Unlock()
		reply(w, 200, map[string]any{})
	case "/control/v1/release":
		if in != (controlIn{}) {
			fail(w, 422, "takes no member")
			return
		}
		reply(w, 200, map[string]int{"released": f.kit.releaseAll()})
	case "/control/v1/fail-midway":
		if !hasRef || in.DurationMS != nil {
			fail(w, 422, "needs ref only")
			return
		}
		f.kit.mu.Lock()
		f.kit.midway = append(f.kit.midway, in.Ref)
		f.kit.mu.Unlock()
		reply(w, 200, map[string]any{})
	}
}

func isKit(path string) bool {
	return path == "/control/v1/subjects" || path == "/control/v1/hold" || path == "/control/v1/release" || path == "/control/v1/fail-midway"
}
