// Package world is the one state of mock_channel: a SYNTHETIC clock, the append-only log of what really arrived, and the faults the bench armed. Both faces (chat and hook) read and write it.
package world

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// The two faces.
const (
	FaceChat = "chat"
	FaceHook = "hook"
)

// Arrival is one line of the log: a message that a channel really holds, or a delivery a receiver really took. Nothing refused or lost is ever in it. VisibleAt is when a read can first show it.
type Arrival struct {
	Seq       int             `json:"seq"`
	Face      string          `json:"face"`
	At        time.Time       `json:"at"`
	VisibleAt time.Time       `json:"visible_at"`
	TS        string          `json:"ts,omitempty"`      // chat: the message id
	Channel   string          `json:"channel,omitempty"` // chat
	BotID     string          `json:"bot_id,omitempty"`  // chat
	User      string          `json:"user,omitempty"`    // chat
	Text      string          `json:"text,omitempty"`    // chat
	Metadata  json.RawMessage `json:"metadata,omitempty"`
	Reference string          `json:"reference,omitempty"` // hook: the reference the status is read by
	Delivery  string          `json:"delivery_reference,omitempty"`
	Body      string          `json:"body,omitempty"` // hook: the exact body
	BodyHash  string          `json:"body_sha256,omitempty"`
}

// World is the state. It is safe for concurrent use.
type World struct {
	mu      sync.Mutex
	now     time.Time
	log     []Arrival
	out     io.Writer
	faults  []*Fault
	release chan struct{}
	held    int
}

// New starts a world at an instant of the SYNTHETIC clock. Every arrival is written to out before it can be read; out may be nil in a test.
func New(start time.Time, out io.Writer) *World {
	return &World{now: start.UTC(), out: out, release: make(chan struct{})}
}

// Open reads an existing log file and appends to it from then on, so a restart keeps what arrived. The clock never starts before the last arrival.
func Open(start time.Time, path string) (*World, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	w := New(start, f)
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var a Arrival
		if err := json.Unmarshal(lines.Bytes(), &a); err != nil || a.Seq != len(w.log)+1 {
			return nil, errors.Join(fmt.Errorf("line %d of the log is not an arrival", len(w.log)+1), f.Close())
		}
		w.log = append(w.log, a)
		if a.At.After(w.now) {
			w.now = a.At
		}
	}
	return w, lines.Err()
}

// Now is the SYNTHETIC time. It moves only when the bench moves it.
func (w *World) Now() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

// Advance moves the clock forward.
func (w *World) Advance(d time.Duration) (time.Time, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if d < 0 {
		return w.now, errors.New("the clock does not go back")
	}
	w.now = w.now.Add(d)
	return w.now, nil
}

// Append adds an arrival and returns it with its sequence number, times and, for a chat message, its ts. A log that cannot be written keeps nothing.
func (w *World) Append(a Arrival, lag time.Duration) (Arrival, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	a.Seq, a.At, a.VisibleAt = len(w.log)+1, w.now, w.now.Add(lag)
	if a.Face == FaceChat {
		a.TS = fmt.Sprintf("%010d.%06d", w.now.Unix(), a.Seq)
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return Arrival{}, err
	}
	if w.out != nil {
		if _, err := w.out.Write(append(raw, '\n')); err != nil {
			return Arrival{}, err
		}
	}
	w.log = append(w.log, a)
	return a, nil
}

// Log is a copy of everything that arrived, visible or not.
func (w *World) Log() []Arrival {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.log)
}

// Visible is what a read of a face can see now, oldest first.
func (w *World) Visible(face string) []Arrival {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []Arrival
	for _, a := range w.log {
		if a.Face == face && !a.VisibleAt.After(w.now) {
			out = append(out, a)
		}
	}
	return out
}

// Fault is one failure the bench arms. Count is how many matching requests it applies to; 0 is until Reset. Match is a fragment the request must contain ("" matches any).
type Fault struct {
	ID     string            `json:"fault_id"`
	Kind   string            `json:"kind"`
	Face   string            `json:"face"`
	Match  string            `json:"match"`
	Count  int               `json:"count"`
	Params map[string]string `json:"params"`
}

type rule struct {
	op     string   // write or read
	faces  []string // where it exists
	params []string // required
}

var both = []string{FaceChat, FaceHook}

// kinds is every fault of the simulator. A fault is armed from outside, through the bench control, and is never a branch of a connector (AGENT-12).
var kinds = map[string]rule{
	"lying_ack":          {"write", both, nil},                              // a success answer, nothing stored
	"commit_then_drop":   {"write", both, nil},                              // stored, the connection is cut
	"duplicate_delivery": {"write", both, nil},                              // stored twice, answered once
	"status_lag":         {"write", both, []string{"lag_seconds"}},          // stored; a read shows it lag_seconds later on the SYNTHETIC clock
	"rate_limited":       {"write", both, []string{"retry_after_seconds"}},  // HTTP 429, nothing stored
	"write_error":        {"write", both, []string{"code"}},                 // chat: ok:false with the code; hook: the code as the HTTP status. Nothing stored
	"error_after_commit": {"write", both, []string{"code"}},                 // the same answer, and the message is stored
	"hold":               {"write", both, []string{"max_ms"}},               // kept in flight until the bench releases it (or max_ms), then handled as usual
	"metadata_dropped":   {"write", []string{FaceChat}, nil},                // stored without its metadata, with a warning
	"bad_receipt":        {"write", []string{FaceHook}, []string{"part"}},   // stored; the receipt has a wrong signature, reference or body digest
	"bare_ok":            {"write", []string{FaceHook}, []string{"stored"}}, // 200 with no receipt; stored is true or false
	"read_error":         {"read", both, []string{"code"}},                  // like write_error, for a read
	"read_rate_limited":  {"read", both, []string{"retry_after_seconds"}},   // HTTP 429 to a read
	"lost_page":          {"read", []string{FaceChat}, nil},                 // has_more is true and the cursor is missing
	"history_limited":    {"read", []string{FaceChat}, nil},                 // is_limited is true: older messages exist and are not shown
	"bad_status":         {"read", []string{FaceHook}, []string{"part"}},    // a status answer with a wrong signature or reference
}

// Arm checks a fault and adds it. An unknown kind, a missing parameter or a face that has no such fault is refused: nothing is silently skipped.
func (w *World) Arm(f Fault) error {
	r, known := kinds[f.Kind]
	switch {
	case f.ID == "" || !known:
		return errors.New("fault_id and a known kind are required")
	case !slices.Contains(r.faces, f.Face):
		return fmt.Errorf("the face %q has no fault %s", f.Face, f.Kind)
	case f.Count < 0:
		return errors.New("count is 0 or more")
	}
	for _, p := range r.params {
		if f.Params[p] == "" {
			return fmt.Errorf("%s needs the parameter %s", f.Kind, p)
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.faults = append(w.faults, &f)
	return nil
}

// Take returns the first armed fault that matches a request and counts it down.
func (w *World) Take(face, op, content string) (Fault, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i, f := range w.faults {
		if f.Face != face || kinds[f.Kind].op != op || !strings.Contains(content, f.Match) {
			continue
		}
		out := *f
		if f.Count > 0 {
			if f.Count--; f.Count == 0 {
				w.faults = slices.Delete(w.faults, i, i+1)
			}
		}
		return out, true
	}
	return Fault{}, false
}

// Reset removes every fault and lets every held request go. The log and the clock stay.
func (w *World) Reset() {
	w.mu.Lock()
	w.faults = nil
	w.mu.Unlock()
	w.Release()
}

// Release lets every held request go on.
func (w *World) Release() {
	w.mu.Lock()
	defer w.mu.Unlock()
	close(w.release)
	w.release = make(chan struct{})
}

// Hold blocks until Release, or until limit of real time has passed. A caller that gives up does not take its request back: it is in flight.
func (w *World) Hold(limit time.Duration) {
	w.mu.Lock()
	c := w.release
	w.held++
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.held--
		w.mu.Unlock()
	}()
	select {
	case <-c:
	case <-time.After(limit):
	}
}

// Held is how many requests are in flight at the hold.
func (w *World) Held() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.held
}
