package noticerelay_test

// OUT-04 (REQ-API-008; INV-19, INV-20; DEC-2026-10-16 E6): the pull client takes a page in the relay's form and within its bounds, or nothing. All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/noticerelay"
)

const token = "synthetic-token"

func one(seq int, id, body string) string {
	return fmt.Sprintf(`{"seq":%d,"id":%q,"timestamp":1,"received_at":"2026-12-09T08:00:00Z","body_sha256":"%x","body":%q}`, seq, id, sha256.Sum256([]byte(body)), base64.StdEncoding.EncodeToString([]byte(body)))
}

func page(ds ...string) string {
	return `{"deliveries":[` + strings.Join(ds, ",") + `],"next_after":0}`
}

func serve(t *testing.T, h http.HandlerFunc) *noticerelay.Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	c, err := noticerelay.New(noticerelay.Config{URL: s.URL, Token: token, Timeout: 500 * time.Millisecond, Page: 3, MaxBytes: 2000})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func says(text string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(text)) }
}

func TestOUT04APageIsAskedForWithTheTokenAndTakenAsItIs(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/deliveries" || r.URL.Query().Get("after") != "4" || r.URL.Query().Get("limit") != "2" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Errorf("asked %s %s", r.Method, r.URL)
		}
		_, _ = w.Write([]byte(page(one(5, "msg_a", `{"a":1}`), one(9, "msg_b", "x"))))
	})
	got, err := c.Pull(context.Background(), 4, 2)
	if err != nil || len(got) != 2 || got[0].Seq != 5 || got[0].ID != "msg_a" || string(got[0].Body) != `{"a":1}` || !strings.HasPrefix(got[0].Hash, "sha256:") || len(got[0].Hash) != 71 || got[1].Seq != 9 {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := serve(t, says(page())).Pull(context.Background(), 0, 3); err != nil || len(got) != 0 {
		t.Errorf("an empty page: %v, %v", got, err)
	}
}

func TestOUT04AnAnswerOutOfFormGivesNothing(t *testing.T) {
	good := one(5, "msg_a", "x")
	for name, text := range map[string]string{
		"not json": "x", "no list": `{}`, "more after it": page(good) + "{}", "a body that is not base64": strings.Replace(good, `"body":"`, `"body":"*`, 1),
		"another hash":       page(strings.Replace(good, `"body_sha256":"`, `"body_sha256":"0`, 1)),
		"a body swapped":     page(strings.Replace(good, base64.StdEncoding.EncodeToString([]byte("x")), base64.StdEncoding.EncodeToString([]byte("y")), 1)),
		"no id":              page(one(5, "", "x")),
		"not after the last": page(one(4, "msg_a", "x")),
		"out of order":       page(one(6, "msg_a", "x"), one(5, "msg_b", "x")),
		"twice":              page(good, good),
		"more than asked":    page(one(5, "a", "x"), one(6, "b", "x"), one(7, "c", "x")),
	} {
		if got, err := serve(t, says(text)).Pull(context.Background(), 4, 2); !errors.Is(err, noticerelay.ErrAnswer) || got != nil {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}

// The bound holds to the byte, and an answer without end is cut off.
func TestOUT04AnAnswerOverTheBoundIsNotRead(t *testing.T) {
	fit := page(one(5, "msg_a", "x"))
	at := fit + strings.Repeat(" ", 2000-len(fit))
	if _, err := serve(t, says(at)).Pull(context.Background(), 0, 2); err != nil {
		t.Errorf("at the bound: %v", err)
	}
	if got, err := serve(t, says(at+" ")).Pull(context.Background(), 0, 2); !errors.Is(err, noticerelay.ErrTooLarge) || got != nil {
		t.Errorf("one byte over: %v, %v", got, err)
	}
	endless := func(w http.ResponseWriter, r *http.Request) {
		for r.Context().Err() == nil {
			if _, err := w.Write(make([]byte, 1<<16)); err != nil {
				return
			}
		}
	}
	if _, err := serve(t, endless).Pull(context.Background(), 0, 2); !errors.Is(err, noticerelay.ErrTooLarge) {
		t.Errorf("without end: %v", err)
	}
}

func TestOUT04ARelayThatDoesNotAnswerIsNamedByItsClassAlone(t *testing.T) {
	stolen := false
	thief := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { stolen = true }))
	defer thief.Close()
	for name, tc := range map[string]struct {
		h    http.HandlerFunc
		want error
	}{
		"refused":   {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }, noticerelay.ErrRefused},
		"forbidden": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, noticerelay.ErrRefused},
		"broken":    {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }, noticerelay.ErrUnavailable},
		"elsewhere": {func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, thief.URL, http.StatusFound) }, noticerelay.ErrUnavailable},
		"silent":    {func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, noticerelay.ErrUnavailable},
	} {
		if got, err := serve(t, tc.h).Pull(context.Background(), 0, 1); !errors.Is(err, tc.want) || got != nil || strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), token) {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
	if stolen {
		t.Error("the client followed a redirect with its token")
	}
}

// AGENT-16: nothing has a default.
func TestOUT04EverySettingIsRequired(t *testing.T) {
	good := noticerelay.Config{URL: "http://relay.invalid", Token: token, Timeout: time.Second, Page: 1, MaxBytes: 1}
	if _, err := noticerelay.New(good); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*noticerelay.Config){
		"no address": func(c *noticerelay.Config) { c.URL = "" }, "no host": func(c *noticerelay.Config) { c.URL = "http://" }, "another scheme": func(c *noticerelay.Config) { c.URL = "file:///x" },
		"a password in it": func(c *noticerelay.Config) { c.URL = "http://a:b@relay.invalid" }, "a query": func(c *noticerelay.Config) { c.URL = "http://relay.invalid?a=b" },
		"no token": func(c *noticerelay.Config) { c.Token = "" }, "a token of two lines": func(c *noticerelay.Config) { c.Token = "a\nb" },
		"no timeout": func(c *noticerelay.Config) { c.Timeout = 0 }, "no page": func(c *noticerelay.Config) { c.Page = 0 }, "no bound": func(c *noticerelay.Config) { c.MaxBytes = 0 },
	} {
		c := good
		edit(&c)
		if _, err := noticerelay.New(c); !errors.Is(err, noticerelay.ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	c, _ := noticerelay.New(good)
	for _, ask := range [][2]int64{{-1, 1}, {0, 0}, {0, 2}} {
		if _, err := c.Pull(context.Background(), ask[0], int(ask[1])); !errors.Is(err, noticerelay.ErrConfig) {
			t.Errorf("asked %v: %v", ask, err)
		}
	}
}
