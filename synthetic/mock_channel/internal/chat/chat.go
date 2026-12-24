// Package chat is the channel face of mock_channel: Slack's documented behaviour of auth.test, chat.postMessage and conversations.history, for one channel (A1877). SYNTHETIC; it is a copy of what
// the documentation says, never evidence of what the real service does. The README lists what is copied, from which page, and what is not.
package chat

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/auth"
	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/world"
)

// Config is the one workspace, channel and pair of apps the face serves.
type Config struct {
	Team, Channel string
	NotJoined     string // a channel that exists and that the apps are not in
	Poster        App    // holds chat:write only
	Reader        App    // holds channels:history only
}

// App is one installed app: its credential and the identity auth.test gives for it.
type App struct{ Token, User, Bot string }

// The limits of the documented methods.
const (
	defaultLimit = 100
	maxLimit     = 999
	maxBody      = 64 << 10
)

var eventType = regexp.MustCompile(`\A[A-Za-z0-9_-]+\z`)

type face struct {
	cfg Config
	w   *world.World
}

// New is the handler of the methods below /api/.
func New(cfg Config, w *world.World) http.Handler {
	f := &face{cfg, w}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth.test", f.authTest)
	mux.HandleFunc("/api/chat.postMessage", f.post)
	mux.HandleFunc("/api/conversations.history", f.history)
	mux.HandleFunc("/api/", func(rw http.ResponseWriter, _ *http.Request) { refuse(rw, "unknown_method") })
	return mux
}

// say answers 200 whatever happened, as the documented methods do; ok says whether it worked.
func say(rw http.ResponseWriter, body map[string]any) {
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(rw).Encode(body)
}

func refuse(rw http.ResponseWriter, code string) { say(rw, map[string]any{"ok": false, "error": code}) }

func limited(rw http.ResponseWriter, after string) {
	rw.Header().Set("Retry-After", after)
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(rw).Encode(map[string]any{"ok": false, "error": "ratelimited"})
}

// app finds whose token a request carries. The second result is the error code when it carries none that works.
func (f *face) app(r *http.Request) (App, string) {
	token := auth.Bearer(r)
	switch {
	case token == "":
		return App{}, "not_authed"
	case auth.Same(token, f.cfg.Poster.Token):
		return f.cfg.Poster, ""
	case auth.Same(token, f.cfg.Reader.Token):
		return f.cfg.Reader, ""
	}
	return App{}, "invalid_auth"
}

func (f *face) authTest(rw http.ResponseWriter, r *http.Request) {
	a, code := f.app(r)
	if code != "" {
		refuse(rw, code)
		return
	}
	say(rw, map[string]any{"ok": true, "url": "https://synthetic.invalid/", "team": "SYNTHETIC", "user": "synthetic-app", "team_id": f.cfg.Team, "user_id": a.User, "bot_id": a.Bot})
}

// allowed checks the token's one scope and the channel.
func (f *face) allowed(r *http.Request, want App, channel string) string {
	a, code := f.app(r)
	switch {
	case code != "":
		return code
	case a != want:
		return "missing_scope"
	case f.cfg.NotJoined != "" && channel == f.cfg.NotJoined:
		return "not_in_channel"
	case channel != f.cfg.Channel:
		return "channel_not_found"
	}
	return ""
}

type message struct {
	Channel  string          `json:"channel"`
	Text     string          `json:"text"`
	Metadata json.RawMessage `json:"metadata"`
}

// usable reports whether metadata would be kept. The documentation: metadata with an invalid event_type is ignored with a warning, and the message is posted.
func usable(raw json.RawMessage) bool {
	var m struct {
		EventType    string         `json:"event_type"`
		EventPayload map[string]any `json:"event_payload"`
	}
	return json.Unmarshal(raw, &m) == nil && eventType.MatchString(m.EventType) && m.EventPayload != nil
}

func (f *face) post(rw http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody))
	var m message
	if r.Method != http.MethodPost || err != nil || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.Unmarshal(raw, &m) != nil {
		refuse(rw, "invalid_json")
		return
	}
	if code := f.allowed(r, f.cfg.Poster, m.Channel); code != "" {
		refuse(rw, code)
		return
	}
	if m.Text == "" {
		refuse(rw, "no_text")
		return
	}
	fault, _ := f.w.Take(world.FaceChat, "write", string(raw))
	copies, lag := 1, time.Duration(0)
	var warnings []string
	if len(m.Metadata) > 0 && !usable(m.Metadata) {
		m.Metadata, warnings = nil, []string{"invalid_metadata_schema"}
	}
	switch fault.Kind {
	case "hold":
		f.w.Hold(millis(fault.Params["max_ms"]))
	case "rate_limited":
		limited(rw, fault.Params["retry_after_seconds"])
		return
	case "write_error":
		refuse(rw, fault.Params["code"])
		return
	case "lying_ack": // a ts that no message has
		f.accepted(rw, m, strconv.FormatInt(f.w.Now().Unix(), 10)+".999999", nil)
		return
	case "duplicate_delivery":
		copies = 2
	case "status_lag":
		lag = seconds(fault.Params["lag_seconds"])
	case "metadata_dropped":
		m.Metadata, warnings = nil, []string{"invalid_metadata_schema"}
	}
	var first world.Arrival
	for i := range copies {
		a, err := f.w.Append(world.Arrival{Face: world.FaceChat, Channel: m.Channel, BotID: f.cfg.Poster.Bot, User: f.cfg.Poster.User, Text: m.Text, Metadata: m.Metadata}, lag)
		if err != nil {
			refuse(rw, "internal_error")
			return
		}
		if i == 0 {
			first = a
		}
	}
	switch fault.Kind {
	case "commit_then_drop":
		panic(http.ErrAbortHandler)
	case "error_after_commit":
		refuse(rw, fault.Params["code"])
		return
	}
	f.accepted(rw, m, first.TS, warnings)
}

func (f *face) accepted(rw http.ResponseWriter, m message, ts string, warnings []string) {
	out := map[string]any{"ok": true, "channel": m.Channel, "ts": ts, "message": map[string]any{"type": "message", "text": m.Text, "ts": ts, "bot_id": f.cfg.Poster.Bot, "user": f.cfg.Poster.User}}
	if len(warnings) > 0 {
		out["warning"] = strings.Join(warnings, ",")
		out["response_metadata"] = map[string]any{"warnings": warnings}
	}
	say(rw, out)
}

func (f *face) history(rw http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if code := f.allowed(r, f.cfg.Reader, q.Get("channel")); code != "" {
		refuse(rw, code)
		return
	}
	limit, before, code := page(q)
	if code != "" {
		refuse(rw, code)
		return
	}
	fault, _ := f.w.Take(world.FaceChat, "read", r.URL.RawQuery)
	switch fault.Kind {
	case "read_error":
		refuse(rw, fault.Params["code"])
		return
	case "read_rate_limited":
		limited(rw, fault.Params["retry_after_seconds"])
		return
	case "history_limited":
		say(rw, map[string]any{"ok": true, "messages": []any{}, "has_more": false, "is_limited": true})
		return
	}
	seen := f.w.Visible(world.FaceChat)
	slices.Reverse(seen) // newest first
	messages, more := []any{}, false
	last := ""
	for _, a := range seen {
		if a.Channel != f.cfg.Channel || (before != "" && a.TS >= before) || !after(a.TS, q) {
			continue
		}
		if len(messages) == limit {
			more = true
			break
		}
		messages, last = append(messages, shown(a, q.Get("include_all_metadata") == "true" || q.Get("include_all_metadata") == "1")), a.TS
	}
	out := map[string]any{"ok": true, "messages": messages, "has_more": more}
	if more {
		out["response_metadata"] = map[string]any{"next_cursor": base64.StdEncoding.EncodeToString([]byte("next_ts:" + last))}
	}
	if fault.Kind == "lost_page" {
		out["has_more"] = true
		delete(out, "response_metadata")
	}
	say(rw, out)
}

// page reads limit and cursor. The cursor names the last message of the page before.
func page(q url.Values) (limit int, before, code string) {
	limit = defaultLimit
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return 0, "", "invalid_limit"
		}
		limit = min(n, maxLimit)
	}
	if s := q.Get("cursor"); s != "" {
		raw, err := base64.StdEncoding.DecodeString(s)
		ts, ok := strings.CutPrefix(string(raw), "next_ts:")
		if err != nil || !ok {
			return 0, "", "invalid_cursor"
		}
		before = ts
	}
	return limit, before, ""
}

// after applies oldest and latest. A ts is fixed width, so text order is time order.
func after(ts string, q url.Values) bool {
	oldest, latest, inclusive := q.Get("oldest"), q.Get("latest"), q.Get("inclusive") == "true" || q.Get("inclusive") == "1"
	if oldest != "" && (ts < oldest || (ts == oldest && !inclusive)) {
		return false
	}
	return latest == "" || ts < latest || (ts == latest && inclusive)
}

func shown(a world.Arrival, metadata bool) map[string]any {
	m := map[string]any{"type": "message", "text": a.Text, "ts": a.TS}
	if a.BotID != "" {
		m["bot_id"] = a.BotID
	}
	if a.User != "" {
		m["user"] = a.User
	}
	if metadata && len(a.Metadata) > 0 {
		m["metadata"] = a.Metadata
	}
	return m
}

func millis(s string) time.Duration {
	n, _ := strconv.Atoi(s)
	return time.Duration(n) * time.Millisecond
}

func seconds(s string) time.Duration {
	n, _ := strconv.Atoi(s)
	return time.Duration(n) * time.Second
}
