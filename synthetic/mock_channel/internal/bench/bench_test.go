package bench

// CON-14 (A1885, A959): the truth and the controls need the bench credential, and the truth shows what arrived whatever the target answered. SYNTHETIC.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/synthetic/mock_channel/internal/world"
)

func call(t *testing.T, s *httptest.Server, token, method, path, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, s.URL+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

func TestTheBenchNeedsItsOwnCredentialAndAClosedBody(t *testing.T) {
	w := world.New(time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC), nil)
	s := httptest.NewServer(New(w, "SYNTHETIC-bench", "CSYNTH"))
	defer s.Close()
	for _, c := range []struct{ method, path string }{{"GET", "/truth/v1/log"}, {"POST", "/control/v1/faults"}, {"POST", "/control/v1/messages"}, {"POST", "/control/v1/clock"}} {
		if code, _ := call(t, s, "SYNTHETIC-post", c.method, c.path, "{}"); code != 401 {
			t.Errorf("%s %s answered %d to another credential", c.method, c.path, code)
		}
	}
	for path, body := range map[string]string{"/control/v1/faults": `{"fault_id":"f","kind":"nope","face":"chat"}`, "/control/v1/clock": `{"advance_seconds":-1}`, "/control/v1/messages": `{"text":"no author"}`} {
		if code, _ := call(t, s, "SYNTHETIC-bench", "POST", path, body); code != 400 {
			t.Errorf("%s took %s: %d", path, body, code)
		}
		if code, _ := call(t, s, "SYNTHETIC-bench", "POST", path, `{"unknown":1}`); code != 400 {
			t.Errorf("%s took an unknown member: %d", path, code)
		}
	}
	if code, _ := call(t, s, "SYNTHETIC-bench", "POST", "/control/v1/messages", `{"user":"UOTHER","text":"hello","metadata":{"event_type":"copied","event_payload":{}}}`); code != 201 {
		t.Fatal(code)
	}
	code, raw := call(t, s, "SYNTHETIC-bench", "GET", "/truth/v1/log", "")
	if code != 200 || !strings.Contains(raw, `"synthetic":true`) || !strings.Contains(raw, "UOTHER") || !strings.Contains(raw, "copied") {
		t.Fatalf("%d %s", code, raw)
	}
}
