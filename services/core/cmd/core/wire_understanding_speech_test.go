package main

// AMB-04 (A1970, REQ-AMB-007, REQ-VOI-003; INV-02, INV-14, AGENT-16): the composed core holds a spoken turn to the speech threshold of the pack that reads it, at both places it makes an Interpreter:
// the one pack of a tenant with no pack set, and a pack of a tenant's set. At or above the threshold speech is treated like typed text. A pack that states no threshold treats no speech as heard well.
// Real PostgreSQL and mutual TLS; the model service is a stand-in. All data is SYNTHETIC.

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// speechPack is a copy of the real pack whose trust limits state the threshold; 0 takes the member away.
func speechPack(t *testing.T, bp int) string {
	t.Helper()
	dir := copyPack(t)
	path := filepath.Join(dir, "fintech", "limits", "trust_limits.json")
	doc := readJSON(t, path)
	delete(doc, "speech_confidence_threshold_bp")
	if bp != 0 {
		doc["speech_confidence_threshold_bp"] = bp
	}
	b, err := json.Marshal(doc)
	must(t, err)
	must(t, os.WriteFile(path, b, 0o600))
	reseal(t, dir)
	return dir
}

// withLimits is the set of the one pack with these trust limits beside its other members.
func withLimits(t *testing.T, set packset.Set, ref string, limits []byte) packset.Set {
	t.Helper()
	l := set.Loaded()[0]
	members := map[string][]byte{"limits:fintech/limits/trust_limits.json": limits}
	for _, name := range set.MemberNames(ref) {
		members[name], _ = set.Member(ref, name)
	}
	out, err := packset.Resolve([]packset.Binding{{Ref: ref, ManifestSHA256: l.ManifestSHA256}}, []packset.Verified{{Ref: ref, ManifestSHA256: l.ManifestSHA256, Members: members}})
	must(t, err)
	return out
}

func TestAMB04ASpokenTurnIsHeldToItsOwnPacksThreshold(t *testing.T) {
	const none = 0
	for _, bound := range []bool{false, true} {
		for name, c := range map[string]struct {
			bp, heard int
			want      orchestrator.InterpretationKind
		}{
			"at the threshold it is like typed text": {8500, 8500, orchestrator.Admitted},
			"just below it the person is asked":      {8500, 8499, orchestrator.NeedsClarification},
			"another pack's threshold is its own":    {9000, 8500, orchestrator.NeedsClarification},
			"a pack that states none asks always":    {none, 10000, orchestrator.NeedsClarification},
		} {
			t.Run(map[bool]string{false: "the one pack: ", true: "a pack of the set: "}[bound]+name, func(t *testing.T) {
				dir, other := speechPack(t, c.bp), speechPack(t, 10000)
				if !bound {
					other = dir
				}
				u := newUndWorld(t, envMap{EnvPackDir: other, undSpokenTurn: "yes"}) // with a set, the one pack of the process is stricter and must not be the one that counts
				if bound {
					limits, err := os.ReadFile(filepath.Join(dir, "fintech", "limits", "trust_limits.json"))
					must(t, err)
					must(t, u.parts.BindPacks(map[string]packset.Set{"ten_aa": withLimits(t, soloSet(t, realSet(t), firstSet), firstSet, limits)}))
				}
				u.model.respond = func(ci map[string]any, n int) (int, []byte) {
					return http.StatusOK, compiled(ci, intentFor(ci, n, func(m map[string]any) {
						src := m["source"].(map[string]any)
						src["channel"], src["asr_confidence"] = "voice", c.heard
					}))
				}
				if code := u.as(t, session.RoleEndUser, "ten_aa", "usr_88213"); code != http.StatusNoContent || u.probe.err != nil {
					t.Fatalf("%d, %v", code, u.probe.err)
				}
				var flags []string
				must(t, u.admin.QueryRow(deadline(t), `SELECT ARRAY(SELECT jsonb_array_elements_text(json->'ambiguity_flags')) FROM admitted_intent WHERE tenant_id = 'ten_aa'`).Scan(&flags))
				if u.probe.in.Kind != c.want || slices.Contains(flags, "KEY_SLOT_LOW_ASR_CONFIDENCE") == (c.want == orchestrator.Admitted) {
					t.Errorf("heard at %d against %d: %s, flags %v; want %s", c.heard, c.bp, u.probe.in.Kind, flags, c.want)
				}
			})
		}
	}
}

// A limits file that is not the pack's own trust limits is a refusal at start-up, never a pack without a threshold (INV-16).
func TestAMB04TrustLimitsThatCannotBeReadStopStartup(t *testing.T) {
	dir := speechPack(t, 8499) // below the least value the contract admits
	p, err := buildUnd(t, undSettings(dir, newModelStub(t)), undFakeRecorder(t, "ten_aa"))
	if err == nil {
		t.Fatal("built with limits that do not load")
	}
	wantNone(t, "limits", p)
}
