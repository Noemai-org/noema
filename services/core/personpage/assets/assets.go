// Package assets holds the person origin's copies of the shared layer (PGE-02; REQ-UI-003; design v3.3 11A and 11B): the one tokens file, the parts stylesheet, the four logo files and the person
// copy files, made only by tools/personpage_assets.py and checked byte for byte against ui/ by this package's tests. The pages are server-rendered, so they cannot import ui/shared; they use its
// Brand part's markup and class names, and they write no colour, size or sentence of their own.
package assets

import (
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"strings"
)

//go:embed data
var data embed.FS

// Texts is the person copy: the person page's file and the connect pages' file, one key space.
type Texts struct{ m map[string]string }

// Source returns the embedded text of a copy file by its name in ui/person (copy.en.json or connect.copy.en.json).
func Source(name string) string {
	b, err := data.ReadFile("data/" + map[string]string{"copy.en.json": "person.copy.en.json", "connect.copy.en.json": "connect.copy.en.json"}[name])
	if err != nil {
		return ""
	}
	return string(b)
}

// Copy loads both files. A file that does not parse is a build error, not a runtime one.
func Copy() Texts {
	m := map[string]string{}
	for _, f := range []string{"person.copy.en.json", "connect.copy.en.json"} {
		b, err := data.ReadFile("data/" + f)
		if err != nil {
			panic(err)
		}
		var one map[string]string
		if err := json.Unmarshal(b, &one); err != nil {
			panic(fmt.Sprintf("assets: %s: %v", f, err))
		}
		for k, v := range one {
			m[k] = v
		}
	}
	return Texts{m: m}
}

// Keys returns every key and its text.
func (c Texts) Keys() map[string]string { return c.m }

// Lookup returns the text of a key, or false when there is none.
func (c Texts) Lookup(key string) (string, bool) { v, ok := c.m[key]; return v, ok }

// T returns the text of a key, with each {name} filled from the name and value pairs. A missing key is an error (a programming one, caught by the tests), not a blank.
func (c Texts) T(key string, pairs ...string) string {
	v, ok := c.m[key]
	if !ok {
		panic("assets: no copy key " + key)
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		v = strings.ReplaceAll(v, "{"+pairs[i]+"}", pairs[i+1])
	}
	return v
}

// Brand is the shared Brand part's markup (ui/shared/src/parts/basic.ts): both logo variants are in the markup and the token picks one, the name is the person copy file's, and the surface name sits beside it.
func Brand(home, surface string) template.HTML {
	name := Copy().T("frame.brand_name")
	return template.HTML(`<a class="ds-brand" href="` + html.EscapeString(home) + `"><img class="ds-logo ds-logo-normal" src="/logo/decurrent-logo.svg" alt="` + html.EscapeString(name) +
		`"><img class="ds-logo ds-logo-reversed" src="/logo/decurrent-logo-reversed.svg" alt="" aria-hidden="true"><span class="ds-brand-name">` + html.EscapeString(name) +
		`</span><span class="ds-surface">` + html.EscapeString(surface) + `</span></a>`)
}

// Head is the two stylesheet links of every page, in the order the shared layer needs: tokens first.
const Head = `<link rel="stylesheet" href="/assets/tokens.css"><link rel="stylesheet" href="/assets/parts.css">`

// Handler serves the stylesheets and the logo files, and nothing else.
func Handler() http.Handler {
	mux := http.NewServeMux()
	serve := func(path, typ string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, err := data.ReadFile(path)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			h := w.Header()
			h.Set("Content-Type", typ)
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Cache-Control", "no-store")
			_, _ = w.Write(b)
		}
	}
	mux.HandleFunc("GET /assets/tokens.css", serve("data/tokens.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /assets/parts.css", serve("data/parts.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /logo/{file}", func(w http.ResponseWriter, r *http.Request) {
		f := r.PathValue("file")
		if !strings.HasPrefix(f, "decurrent-") || !strings.HasSuffix(f, ".svg") || strings.ContainsAny(f, "/\\") {
			http.NotFound(w, r)
			return
		}
		serve("data/logo/"+f, "image/svg+xml")(w, r)
	})
	return mux
}
