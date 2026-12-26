package standinsource

// A1047, EVD-07 slice 4 (REQ-VER-001, REQ-CTX-001; AGENT-13, AGENT-16; INV-14; SYNTHETIC): the record system is opened from its two settings or not at all, and answers under the names it was given.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

func env(m map[string]string) func(string) string { return func(n string) string { return m[n] } }

func listToken(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "list.token")
	if err := os.WriteFile(p, []byte("synthetic-runtime-token\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	return p
}

// asked is a server that notes the paths it was asked for and answers every find with an empty complete page.
type asked struct {
	mu    sync.Mutex
	paths []string
}

func (a *asked) serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.paths = append(a.paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"items":[],"complete":true}`)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (a *asked) seen() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string{}, a.paths...)
}

// AGENT-16: none of the settings is no system, no gap and no error; one names the other.
func TestTheSettingsGiveNothingNameTheMissingOneOrOpenTheSystemAndDialNothing(t *testing.T) {
	if s, g, err := OpenRecords(env(nil)); s != nil || len(g) != 0 || err != nil {
		t.Fatalf("none: system %v, gaps %v, err %v", s, g, err)
	}
	if s, g, err := OpenRecords(env(map[string]string{EnvListURL: "http://case.invalid:8080"})); s != nil || err != nil || len(g) != 1 || g[0] != EnvListTokenFile {
		t.Fatalf("url only: system %v, gaps %v, err %v", s, g, err)
	}
	if s, g, err := OpenRecords(env(map[string]string{EnvListTokenFile: "/synthetic/token"})); s != nil || err != nil || len(g) != 1 || g[0] != EnvListURL {
		t.Fatalf("token only: system %v, gaps %v, err %v", s, g, err)
	}
	var a asked
	s, g, err := OpenRecords(env(map[string]string{EnvListURL: a.serve(t), EnvListTokenFile: listToken(t)}))
	if s == nil || len(g) != 0 || err != nil || len(a.seen()) != 0 {
		t.Fatalf("both: system %v, gaps %v, err %v, requests %v; want a system and nothing dialled", s, g, err, a.seen())
	}
}

// AGENT-13: a setting that cannot be applied is an error that names the settings and quotes no URL, path or token.
func TestASettingThatCannotBeAppliedIsAnErrorThatQuotesNoValue(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"a URL that is not http(s)":   {EnvListURL: "ftp://user:pw-marker@host.invalid", EnvListTokenFile: listToken(t)},
		"a token file that is absent": {EnvListURL: "http://case.invalid:8080", EnvListTokenFile: "/synthetic/absent-marker/token"},
	} {
		s, _, err := OpenRecords(env(m))
		if s != nil || err == nil {
			t.Errorf("%s: system %v, err %v; want an error", name, s, err)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, EnvListURL) || !strings.Contains(msg, EnvListTokenFile) {
			t.Errorf("%s: the error does not name the settings: %q", name, msg)
		}
		for _, leak := range []string{"pw-marker", "absent-marker", "case.invalid"} {
			if strings.Contains(msg, leak) {
				t.Errorf("%s: the error quotes %q: %q", name, leak, msg)
			}
		}
	}
}

// Each of the four reads asks the system's own list, and only reads it (INV-04); a list with no name is never read.
func TestEachReadAsksItsOwnListAndOnlyReads(t *testing.T) {
	var a asked
	s, _, err := OpenRecords(env(map[string]string{EnvListURL: a.serve(t), EnvListTokenFile: listToken(t)}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	subject, attached := sourceread.Target{Source: "acme.src.desk", ResourceKind: "acme.job"}, sourceread.Target{Source: "acme.src.desk", ResourceKind: "acme.note"}
	scope := sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab12"}
	list := func(l sourceread.Lister, target sourceread.Target, ref string) error {
		_, err := l.List(ctx, scope, sourceread.ListRequest{Target: target, SubjectRef: ref})
		return err
	}
	both := s.Lists(subject, attached)
	if err := list(both, subject, "acme.thing:T1"); err != nil {
		t.Errorf("the first list: %v", err)
	}
	if err := list(both, attached, "j1"); err != nil {
		t.Errorf("the second list: %v", err)
	}
	if _, err := s.Subjects().FindRecords(ctx, verifier.TargetQuery{TenantID: "ten_aa", PrincipalID: "usr_ab12", SubjectRef: "acme.thing:T1"}); err != nil {
		t.Errorf("the records of Outcome: %v", err)
	}
	if _, err := s.Attached().FindRecords(ctx, verifier.TargetQuery{TenantID: "ten_aa", PrincipalID: "usr_ab12", IdempotencyKey: "k1"}); err != nil {
		t.Errorf("the evidence of Outcome: %v", err)
	}
	got := a.seen()
	if len(got) != 4 || got[0] != got[2] || got[0] == got[1] || got[1] == got[3] || got[0] == got[3] {
		t.Fatalf("asked %v; want the records, the notes, the records again and the evidence", got)
	}
	for _, p := range got {
		if !strings.HasPrefix(p, "GET ") {
			t.Errorf("%s is not a read", p)
		}
	}
	if err := list(s.Lists(subject, sourceread.Target{}), attached, "j1"); err == nil || len(a.seen()) != 4 {
		t.Errorf("a list nobody named: err %v, asked %v; want a refusal and no read", err, a.seen())
	}
}
