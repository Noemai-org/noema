package native_test

// SYNTHETIC. GW1 (A1326 gap 8; REQ-CAP-007, REQ-VER-001; INV-37, INV-38, AGENT-25): the rows an entity gets from a find_effect answer, read with the read credential, and an effect that is not
// yet known is never an absence.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/native"
)

const (
	effTenant  = "ten_synthetic01"
	effSubject = "x.thing:T1"
	effKey     = "idk_v1_ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12ab12"
)

func effectBinding(t *testing.T) native.Binding {
	t.Helper()
	b, err := native.ParseBinding([]byte(`{"kinds":{"x.thing":"t"},"commands":{"x.cap.make":{"kind":"x.thing","target_command":"make","subject_param":"ref"}},
	"entities":{"made":{"kind":"x.thing","id_field":"id","fields":{},"effects":[
	{"command":"x.cap.make","id":"effect","link_field":"of","fields":{"state":"DONE"}},
	{"command":"x.cap.mark","id":"subject","fields":{"state":"MARKED"}}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func effectConnector(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) (*native.Connector, *[]string) {
	t.Helper()
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Header.Get("Authorization"))
		w.Header().Set("X-Mock-Synthetic", "true")
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	read, write := filepath.Join(dir, "read"), filepath.Join(dir, "write")
	for p, v := range map[string]string{read: "read-secret", write: "write-secret"} {
		if err := os.WriteFile(p, []byte(v), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := native.New(effTenant, effectBinding(t), map[string]native.Target{"t": {BaseURL: srv.URL, ReadTokenFile: read, WriteTokenFile: write, HTTP: srv.Client()}})
	if err != nil {
		t.Fatal(err)
	}
	return c, &auth
}

func reply(w http.ResponseWriter, body map[string]any) {
	body["schema_version"], body["operation"], body["kind"] = "1.0", "find_effect", "response"
	_ = json.NewEncoder(w).Encode(body)
}

func TestEffectRowsOfAFoundEffectAreTheRowsOfTheEntityAndTheReadCredentialIsUsed(t *testing.T) {
	c, auth := effectConnector(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/effects/"+effKey) {
			t.Errorf("path %q", r.URL.Path)
		}
		reply(w, map[string]any{"result": "FOUND", "effect": map[string]any{"command": "make", "effect_ref": "eff_1", "applied_at": "2026-12-11T09:00:01Z"}})
	})
	class, idField, rows, err := c.EffectRows(t.Context(), effTenant, "made", effSubject, effKey)
	if err != nil || class != native.EffectFound || idField != "id" || len(rows) != 1 {
		t.Fatalf("got %q %q %+v, %v", class, idField, rows, err)
	}
	row := rows[0]
	if row["id"] != "eff_1" || row["of"] != effSubject || row["state"] != "DONE" {
		t.Fatalf("row %v", row)
	}
	if len(*auth) != 1 || (*auth)[0] != "Bearer read-secret" {
		t.Fatalf("the read credential must be the one used (INV-38): %v", *auth)
	}
}

func TestEffectRowsAnAuthoritativeAbsenceIsAnEmptyAnswerAndNotYetKnownIsNeverOne(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   map[string]any
		want   string
	}{
		"absent":      {http.StatusOK, map[string]any{"result": "ABSENT_AUTHORITATIVE", "as_of": "2026-12-11T09:00:01Z"}, native.EffectAbsent},
		"not yet":     {http.StatusOK, map[string]any{"result": "NOT_YET_KNOWN"}, native.EffectNotYet},
		"server down": {http.StatusServiceUnavailable, nil, native.EffectNotYet},
		"malformed":   {http.StatusOK, map[string]any{"result": "FOUND"}, native.EffectNotYet},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := effectConnector(t, func(w http.ResponseWriter, _ *http.Request) {
				if tc.status != http.StatusOK {
					w.WriteHeader(tc.status)
					return
				}
				reply(w, tc.body)
			})
			class, _, rows, err := c.EffectRows(t.Context(), effTenant, "made", effSubject, effKey)
			if err != nil || class != tc.want || len(rows) != 0 {
				t.Fatalf("got %q %+v, %v", class, rows, err)
			}
		})
	}
}

func TestEffectRowsRefusesAnotherTenantAnUnknownEntityAndAnEffectTheEntityDoesNotName(t *testing.T) {
	c, _ := effectConnector(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"result": "FOUND", "effect": map[string]any{"command": "other", "effect_ref": "eff_1", "applied_at": "2026-12-11T09:00:01Z"}})
	})
	if _, _, _, err := c.EffectRows(t.Context(), "ten_other", "made", effSubject, effKey); err == nil {
		t.Error("another tenant must be refused")
	}
	if _, _, _, err := c.EffectRows(t.Context(), effTenant, "nothing", effSubject, effKey); err == nil {
		t.Error("an unknown entity must be refused")
	}
	if class, _, rows, err := c.EffectRows(t.Context(), effTenant, "made", effSubject, effKey); err == nil {
		t.Errorf("an effect of a command the entity does not name must be an error, got %q %+v", class, rows)
	}
}

func TestEffectRowsTheSubjectRowCarriesTheSubjectAsItsID(t *testing.T) {
	c, _ := effectConnector(t, func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"result": "FOUND", "effect": map[string]any{"command": "x.cap.mark", "effect_ref": "eff_9", "applied_at": "2026-12-11T09:00:01Z"}})
	})
	_, _, rows, err := c.EffectRows(t.Context(), effTenant, "made", effSubject, effKey)
	if err != nil || rows[0]["id"] != effSubject || rows[0]["state"] != "MARKED" {
		t.Fatalf("got %+v, %v", rows, err)
	}
}
