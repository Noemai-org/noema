package adapters_test

// ING-17, A2081 (SR on noema#1862, finding 2): the one-send rule must itself be able to fail. Each case below is a connector source file, written as a string, that the rule must refuse, and one
// it must accept. The rule counts per request, not per file; it asks a file that writes for the single-use, HTTP/1.1-only write transport (`noReuse` and `onlyHTTP1`) because `GetBody = nil` alone
// does not stop an empty-body write being resent over HTTP/2 (A2320); and it refuses `http.Post` and `client.Post`, which build a request the rule cannot guard. SYNTHETIC sources.

import (
	"strings"
	"testing"
)

const pair = `
func noReuse() { onlyHTTP1() }
func onlyHTTP1() {}
`

func src(body string) []byte { return []byte("package x\nimport \"net/http\"\n" + body) }

func TestTheOneSendRuleRefusesWhatItMustAndAcceptsWhatItMust(t *testing.T) {
	for name, c := range map[string]struct {
		src     string
		refused bool
	}{
		"a guarded write with the write transport pair": {pair + `func w() { r, _ := http.NewRequest("POST", "u", nil); r.GetBody = nil }`, false},
		"a GET only file": {`func g() { _, _ = http.NewRequest(http.MethodGet, "u", nil) }`, false},
		"a second write in the same function with one guard": {pair + `func w() {
	a, _ := http.NewRequest("POST", "u", nil)
	a.GetBody = nil
	b, _ := http.NewRequest("PUT", "u", nil)
	_ = b
}`, true},
		"a second function with a write and no guard": {pair + `func w() { r, _ := http.NewRequest("POST", "u", nil); r.GetBody = nil }
func v() { r, _ := http.NewRequest("DELETE", "u", nil); _ = r }`, true},
		"a guard in another function": {pair + `func w() { r, _ := http.NewRequest("POST", "u", nil); _ = r }
func v() { var q http.Request; q.GetBody = nil }`, true},
		"GetBody set to something else":                    {pair + `func w() { r, _ := http.NewRequest("POST", "u", nil); r.GetBody = f }`, true},
		"a guarded write without the write transport pair": {`func w() { r, _ := http.NewRequest("POST", "u", nil); r.GetBody = nil }`, true},
		"a guarded write with only onlyHTTP1":              {"func onlyHTTP1() {}\nfunc w() { r, _ := http.NewRequest(\"POST\", \"u\", nil); r.GetBody = nil }", true},
		"onlyHTTP1 defined and never called":               {"func noReuse() {}\nfunc onlyHTTP1() {}\nfunc w() { r, _ := http.NewRequest(\"POST\", \"u\", nil); r.GetBody = nil }", true},
		"a guarded write with only noReuse":                {"func noReuse() {}\nfunc w() { r, _ := http.NewRequest(\"POST\", \"u\", nil); r.GetBody = nil }", true},
		"http.Post":                                        {pair + `func w() { _, _ = http.Post("u", "t", nil) }`, true},
		"client.Post":                                      {pair + `func w(c *http.Client) { _, _ = c.Post("u", "t", nil) }`, true},
		"http.PostForm":                                    {pair + `func w() { _, _ = http.PostForm("u", nil) }`, true},
		"the write guarded by NoReplay through the SDK":    {pair + `func w() { r, _ := http.NewRequest("POST", "u", nil); sdk.NoReplay(r) }`, false},
	} {
		problems, _, err := violationsOf("synthetic.go", src(c.src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if (len(problems) > 0) != c.refused {
			t.Errorf("%s: refused=%v, want %v (%s)", name, len(problems) > 0, c.refused, strings.Join(problems, "; "))
		}
	}
}
