package chat

// CON-14 (A1877): the channel face answers as the documentation of the three methods says, and each failure is armed from outside. SYNTHETIC.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/world"
)

var cfg = Config{Team: "TSYNTH", Channel: "CSYNTH", NotJoined: "COTHER", Poster: App{"SYNTHETIC-post", "UPOST", "BPOST"}, Reader: App{"SYNTHETIC-read", "UREAD", "BREAD"}}

type rig struct {
	t *testing.T
	s *httptest.Server
	w *world.World
}

func newRig(t *testing.T) *rig {
	t.Helper()
	w := world.New(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC), nil)
	s := httptest.NewServer(New(cfg, w))
	t.Cleanup(s.Close)
	return &rig{t, s, w}
}

type reply struct {
	status   int
	header   http.Header
	OK       bool             `json:"ok"`
	Error    string           `json:"error"`
	TS       string           `json:"ts"`
	Warning  string           `json:"warning"`
	Team     string           `json:"team_id"`
	Bot      string           `json:"bot_id"`
	HasMore  bool             `json:"has_more"`
	Limited  bool             `json:"is_limited"`
	Messages []map[string]any `json:"messages"`
	Meta     struct {
		Next string `json:"next_cursor"`
	} `json:"response_metadata"`
}

func (r *rig) do(method, path, token, body string) (reply, error) {
	r.t.Helper()
	req, _ := http.NewRequest(method, r.s.URL+"/api/"+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer res.Body.Close()
	out := reply{status: res.StatusCode, header: res.Header}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		r.t.Fatal(err)
	}
	return out, nil
}

func (r *rig) must(method, path, token, body string) reply {
	r.t.Helper()
	out, err := r.do(method, path, token, body)
	if err != nil {
		r.t.Fatal(err)
	}
	return out
}

func text(s string) string {
	return fmt.Sprintf(`{"channel":"CSYNTH","text":%q,"metadata":{"event_type":"synthetic_event","event_payload":{"ref":%q}}}`, s, s)
}

func (r *rig) history(q url.Values) reply {
	r.t.Helper()
	q.Set("channel", "CSYNTH")
	return r.must("GET", "conversations.history?"+q.Encode(), cfg.Reader.Token, "")
}

func (r *rig) arm(kind string, params map[string]string) {
	r.t.Helper()
	if err := r.w.Arm(world.Fault{ID: "f", Kind: kind, Face: world.FaceChat, Count: 1, Params: params}); err != nil {
		r.t.Fatal(err)
	}
}

func TestARefusalIsA200WithAnErrorCodeAndStoresNothing(t *testing.T) {
	r := newRig(t)
	for name, c := range map[string]struct{ method, path, token, body, code string }{
		"no token":              {"POST", "chat.postMessage", "", text("a"), "not_authed"},
		"a token nobody has":    {"POST", "chat.postMessage", "SYNTHETIC-other", text("a"), "invalid_auth"},
		"the reader posts":      {"POST", "chat.postMessage", cfg.Reader.Token, text("a"), "missing_scope"},
		"the poster reads":      {"GET", "conversations.history?channel=CSYNTH", cfg.Poster.Token, "", "missing_scope"},
		"an unknown channel":    {"POST", "chat.postMessage", cfg.Poster.Token, strings.Replace(text("a"), "CSYNTH", "CNONE", 1), "channel_not_found"},
		"a channel not joined":  {"POST", "chat.postMessage", cfg.Poster.Token, strings.Replace(text("a"), "CSYNTH", "COTHER", 1), "not_in_channel"},
		"no text":               {"POST", "chat.postMessage", cfg.Poster.Token, text(""), "no_text"},
		"not json":              {"POST", "chat.postMessage", cfg.Poster.Token, "{", "invalid_json"},
		"a cursor of its own":   {"GET", "conversations.history?channel=CSYNTH&cursor=zz", cfg.Reader.Token, "", "invalid_cursor"},
		"a limit of nothing":    {"GET", "conversations.history?channel=CSYNTH&limit=0", cfg.Reader.Token, "", "invalid_limit"},
		"a method not in scope": {"GET", "users.list", cfg.Reader.Token, "", "unknown_method"},
	} {
		got := r.must(c.method, c.path, c.token, c.body)
		if got.status != 200 || got.OK || got.Error != c.code || len(r.w.Log()) != 0 {
			t.Errorf("%s: %+v, %d stored", name, got, len(r.w.Log()))
		}
	}
}

func TestAuthTestNamesTheAppOfTheToken(t *testing.T) {
	r := newRig(t)
	post, read := r.must("POST", "auth.test", cfg.Poster.Token, ""), r.must("GET", "auth.test", cfg.Reader.Token, "")
	if !post.OK || post.Bot != "BPOST" || post.Team != "TSYNTH" || !read.OK || read.Bot != "BREAD" {
		t.Fatalf("%+v %+v", post, read)
	}
}

func TestMetadataIsShownOnlyWhenAskedForAndTheSameTextTwiceIsTwoMessages(t *testing.T) {
	r := newRig(t)
	a, b := r.must("POST", "chat.postMessage", cfg.Poster.Token, text("same")), r.must("POST", "chat.postMessage", cfg.Poster.Token, text("same"))
	if !a.OK || !b.OK || a.TS == b.TS || a.TS == "" {
		t.Fatalf("%+v %+v", a, b)
	}
	plain, full := r.history(url.Values{}), r.history(url.Values{"include_all_metadata": {"true"}})
	if len(plain.Messages) != 2 || plain.Messages[0]["metadata"] != nil || full.Messages[0]["metadata"] == nil {
		t.Fatalf("%v %v", plain.Messages, full.Messages)
	}
	if full.Messages[0]["ts"] != b.TS || full.Messages[0]["bot_id"] != "BPOST" || full.Messages[0]["user"] != "UPOST" {
		t.Fatalf("newest first, with its author: %v", full.Messages[0])
	}
}

func TestMetadataWithABadEventTypeIsDroppedWithAWarningAndTheMessageStays(t *testing.T) {
	r := newRig(t)
	got := r.must("POST", "chat.postMessage", cfg.Poster.Token, strings.Replace(text("a"), "synthetic_event", "synthetic.event", 1))
	if h := r.history(url.Values{"include_all_metadata": {"true"}}); !got.OK || got.Warning != "invalid_metadata_schema" || len(h.Messages) != 1 || h.Messages[0]["metadata"] != nil {
		t.Fatalf("%+v %v", got, h.Messages)
	}
}

func TestHistoryIsPagedByCursorWithoutLossOrRepeat(t *testing.T) {
	r := newRig(t)
	for i := range 5 {
		r.must("POST", "chat.postMessage", cfg.Poster.Token, text(fmt.Sprint(i)))
	}
	var seen []string
	q := url.Values{"limit": {"2"}}
	for page := 1; ; page++ {
		h := r.history(q)
		for _, m := range h.Messages {
			seen = append(seen, m["text"].(string))
		}
		if h.HasMore != (page < 3) || (h.Meta.Next != "") != h.HasMore {
			t.Fatalf("page %d: %+v", page, h)
		}
		if !h.HasMore {
			break
		}
		q.Set("cursor", h.Meta.Next)
	}
	if strings.Join(seen, "") != "43210" {
		t.Fatalf("%v", seen)
	}
}

func TestHistoryIsBoundedByOldestAndLatest(t *testing.T) {
	r := newRig(t)
	a := r.must("POST", "chat.postMessage", cfg.Poster.Token, text("a"))
	b := r.must("POST", "chat.postMessage", cfg.Poster.Token, text("b"))
	for name, c := range map[string]struct {
		q    url.Values
		want int
	}{"oldest is excluded": {url.Values{"oldest": {a.TS}}, 1}, "oldest inclusive": {url.Values{"oldest": {a.TS}, "inclusive": {"true"}}, 2}, "latest is excluded": {url.Values{"latest": {b.TS}}, 1},
		"latest inclusive": {url.Values{"latest": {b.TS}, "inclusive": {"1"}}, 2}} {
		if got := len(r.history(c.q).Messages); got != c.want {
			t.Errorf("%s: %d messages, want %d", name, got, c.want)
		}
	}
}

func TestEachFaultOfAWriteDoesWhatItSays(t *testing.T) {
	for kind, c := range map[string]struct {
		params        map[string]string
		stored, shown int
		ok, drops     bool
		code          string
	}{
		"lying_ack": {nil, 0, 0, true, false, ""}, "commit_then_drop": {nil, 1, 1, false, true, ""}, "duplicate_delivery": {nil, 2, 2, true, false, ""},
		"status_lag": {map[string]string{"lag_seconds": "30"}, 1, 0, true, false, ""}, "write_error": {map[string]string{"code": "internal_error"}, 0, 0, false, false, "internal_error"},
		"error_after_commit": {map[string]string{"code": "fatal_error"}, 1, 1, false, false, "fatal_error"}, "rate_limited": {map[string]string{"retry_after_seconds": "7"}, 0, 0, false, false, "ratelimited"},
		"metadata_dropped": {nil, 1, 1, true, false, ""}, "hold": {map[string]string{"max_ms": "1"}, 1, 1, true, false, ""},
	} {
		r := newRig(t)
		r.arm(kind, c.params)
		got, err := r.do("POST", "chat.postMessage", cfg.Poster.Token, text("a"))
		if (err != nil) != c.drops || got.OK != c.ok || got.Error != c.code {
			t.Errorf("%s: %+v %v", kind, got, err)
		}
		if n, m := len(r.w.Log()), len(r.history(url.Values{}).Messages); n != c.stored || m != c.shown {
			t.Errorf("%s: %d stored and %d shown, want %d and %d", kind, n, m, c.stored, c.shown)
		}
		if kind == "rate_limited" && (got.status != 429 || got.header.Get("Retry-After") != "7") {
			t.Errorf("a rate limit is a 429 with Retry-After: %d %v", got.status, got.header)
		}
	}
}

func TestEachFaultOfAReadDoesWhatItSays(t *testing.T) {
	r := newRig(t)
	r.must("POST", "chat.postMessage", cfg.Poster.Token, text("a"))
	r.arm("lost_page", nil)
	if h := r.history(url.Values{}); !h.HasMore || h.Meta.Next != "" {
		t.Errorf("a lost page: %+v", h)
	}
	r.arm("history_limited", nil)
	if h := r.history(url.Values{}); !h.OK || !h.Limited || len(h.Messages) != 0 {
		t.Errorf("a limited history: %+v", h)
	}
	r.arm("read_error", map[string]string{"code": "internal_error"})
	if h := r.history(url.Values{}); h.OK || h.Error != "internal_error" {
		t.Errorf("a read error: %+v", h)
	}
	r.arm("read_rate_limited", map[string]string{"retry_after_seconds": "3"})
	if h := r.history(url.Values{}); h.status != 429 {
		t.Errorf("a limited read: %+v", h)
	}
}
