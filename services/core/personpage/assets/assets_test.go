package assets_test

// PGE-02 (REQ-UI-003; design v3.3 11A and 11B; tests E40, E41, E42, E46, E49): the person origin's pages use the shared layer's one tokens file, its parts stylesheet, its logo and the person copy files,
// by copy and never by redrawing, and write no colour, size or sentence of their own.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/personpage/assets"
)

const repo = "../../../.."

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repo, p))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTheEmbeddedFilesAreByteCopiesOfTheSharedLayer(t *testing.T) {
	h := assets.Handler()
	for route, src := range map[string]string{"/assets/tokens.css": "ui/shared/src/tokens.css", "/assets/parts.css": "ui/shared/src/parts.css",
		"/logo/decurrent-logo.svg": "ui/shared/assets/logo/decurrent-logo.svg", "/logo/decurrent-logo-reversed.svg": "ui/shared/assets/logo/decurrent-logo-reversed.svg"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", route, nil))
		if rec.Code != 200 || rec.Body.String() != read(t, src) {
			t.Errorf("%s is not a copy of %s (%d)", route, src, rec.Code)
		}
	}
	for _, f := range []string{"ui/person/copy.en.json", "ui/person/connect.copy.en.json"} {
		if assets.Source(filepath.Base(f)) != read(t, f) {
			t.Errorf("the embedded %s is not a copy; run tools/personpage_assets.py", f)
		}
	}
}

func TestTheAssetsAreServedWithTheRightHeadersAndNothingElseIsServed(t *testing.T) {
	h := assets.Handler()
	for route, typ := range map[string]string{"/assets/tokens.css": "text/css", "/assets/parts.css": "text/css", "/logo/decurrent-logo.svg": "image/svg+xml"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", route, nil))
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), typ) || rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'none'") {
			t.Errorf("%s: %v", route, rec.Header())
		}
	}
	for _, route := range []string{"/logo/../../etc/passwd", "/logo/nothing.svg", "/logo/tokens.css", "/assets/other.css", "/logo/person.copy.en.json"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", route, nil))
		if rec.Code == 200 {
			t.Errorf("%s was served", route)
		}
	}
}

func TestTheBrandPartIsTheSharedOneAndCarriesTheName(t *testing.T) {
	c := assets.Copy()
	b := string(assets.Brand("/me", c.T("connect.frame.surface")))
	for _, must := range []string{`class="ds-brand"`, `href="/me"`, `ds-logo ds-logo-normal`, `ds-logo ds-logo-reversed`, `src="/logo/decurrent-logo.svg"`, `src="/logo/decurrent-logo-reversed.svg"`, `aria-hidden="true"`, `>Decurrent<`, `class="ds-surface"`} {
		if !strings.Contains(b, must) {
			t.Errorf("the Brand part lacks %q: %s", must, b)
		}
	}
	css := read(t, "ui/shared/src/parts.css")
	for _, cls := range []string{"ds-brand", "ds-logo", "ds-logo-normal", "ds-logo-reversed", "ds-brand-name", "ds-frame", "ds-header", "ds-main", "ds-button"} {
		if !strings.Contains(css, "."+cls) {
			t.Errorf("parts.css has no %s", cls)
		}
	}
	if c.T("frame.brand_name") != "Decurrent" {
		t.Fatal("the name is not the person copy file's")
	}
}

func TestAMissingCopyKeyIsAnErrorAndAValueFillsItsNames(t *testing.T) {
	c := assets.Copy()
	func() {
		defer func() {
			if recover() == nil {
				t.Error("a missing key returned text")
			}
		}()
		c.T("connect.no_such_key")
	}()
	if got := c.T("connect.consent.agent", "agent", "Acme", "enterprise", "Example Bank"); got != "Acme asks to connect with Example Bank." {
		t.Fatal(got)
	}
}

var (
	keyRe  = regexp.MustCompile(`\b(?:t|T|tf)(?:\s|\()"((?:connect|confirm)\.[a-z_.]+)"`)
	tmplRe = regexp.MustCompile(`\{\{\s*t(?:f)?\s+"((?:connect|confirm)\.[a-z_.]+)"`)
)

// E46: no sentence, colour or size in the Go of the pages. Every key a page names is in the copy file and every key in the copy file is named by a page.
func TestThePagesHoldNoSentenceColourOrSizeOfTheirOwn(t *testing.T) {
	copyKeys := assets.Copy().Keys()
	used := map[string]bool{}
	for _, dir := range []string{"pages", "confirmpage"} {
		files, _ := filepath.Glob(filepath.Join("..", dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, _ := os.ReadFile(f)
			s := string(src)
			for _, m := range append(keyRe.FindAllStringSubmatch(s, -1), tmplRe.FindAllStringSubmatch(s, -1)...) {
				used[m[1]] = true
				if _, ok := copyKeys[m[1]]; !ok {
					t.Errorf("%s names the missing key %s", f, m[1])
				}
			}
			if regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\b[0-9.]+(px|rem|em)\b|style=`).MatchString(s) {
				t.Errorf("%s holds a raw colour, size or inline style", f)
			}
			if regexp.MustCompile(`"[A-Z][a-z]+ [a-z ]{8,}[.,]?"`).MatchString(regexp.MustCompile(`(?m)^\s*//.*$`).ReplaceAllString(s, "")) {
				t.Errorf("%s holds a sentence of its own", f)
			}
		}
	}
	for k := range copyKeys {
		if (strings.HasPrefix(k, "connect.") || strings.HasPrefix(k, "confirm.")) && !used[k] {
			t.Errorf("the copy key %s is named by no page", k)
		}
	}
}

// E40, E41, E42, E49: the connect copy file has no synthetic label, no banned word, no run of five digits, and never the old name.
func TestTheConnectCopyIsPlainAndKeepsTheBannedWordsOut(t *testing.T) {
	banned := regexp.MustCompile(`(?i)\b(ticket|tickets|case|cases|complaint|complaints|investigation|investigations|resolution|queue|queues|cust` + `omer|cust` + `omers|unresolved)\b`)
	for k, v := range assets.Copy().Keys() {
		if !strings.HasPrefix(k, "connect.") && !strings.HasPrefix(k, "confirm.") {
			continue
		}
		if banned.MatchString(v) || regexp.MustCompile(`(?i)synthetic|made-up|noema`).MatchString(v+k) || regexp.MustCompile(`\d[\s,.\-]*\d[\s,.\-]*\d[\s,.\-]*\d[\s,.\-]*\d`).MatchString(v) {
			t.Errorf("%s: %q", k, v)
		}
	}
}

var _ = http.StatusOK
