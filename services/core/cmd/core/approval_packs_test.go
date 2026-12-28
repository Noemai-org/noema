package main

// TRU-15, one process that serves several packs (REQ-TRU-009, REQ-TRU-016, INV-12, INV-16, INV-25; AGENT-16): an approval is judged by the evidence policy of the pack that owns the request's
// capability in the request's own tenant, never by another pack's. Composed as TestN13 is, over PostgreSQL. SYNTHETIC: the packs, their capabilities, their ages and their factors.

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// apMembers is a pack that declares one capability of its own and, when policy is given, pins an approval-evidence document at a path of its own.
func apMembers(id, capability, policy string) map[string][]byte {
	m := map[string][]byte{"pack": []byte(fmt.Sprintf(`{"schema_version":"9.9","pack_id":%q,"capabilities":[{"capability_id":%q}]}`, id, capability)), "limits:" + id + "/other.json": []byte(`{}`)}
	if policy != "" {
		m["limits:"+apPath(id)] = []byte(policy)
	}
	return m
}

func apPath(id string) string { return id + "/limits/approval_evidence.json" }

func apPolicy(id string, age int, allowed, possession string) string {
	return fmt.Sprintf(`{"schema_version":"1.0","pack_id":%q,"label":"SYNTHETIC","owner":"Founder","values_version":1,"source":"synthetic test value","max_age_seconds":%d,"allowed_amr":[%s],"possession_amr":[%s],"channel":%q}`,
		id, age, allowed, possession, id+"_channel")
}

// The two policies differ in both directions: the first allows an older login, the second allows another factor.
var (
	apLong  = apMembers("packlong", "cap.long", apPolicy("packlong", 600, `"hwk"`, `"hwk"`))
	apShort = apMembers("packshort", "cap.short", apPolicy("packshort", 60, `"hwk","pop"`, `"hwk","pop"`))
	apNone  = apMembers("packnone", "cap.none", "")
)

// apEnv names the approval-evidence document of every pack, each at the path that pack's manifest pins.
func apEnv(t *testing.T) Env {
	return aaEnv(t, map[string]string{EnvApprovalEvidencePath: strings.Join([]string{apPath("packlong"), apPath("packshort"), apPath("packnone")}, ",")})
}

func TestEachRequestIsJudgedByThePolicyOfThePackThatOwnsItsCapability(t *testing.T) {
	sets := map[string]packset.Set{
		confTenant: routeSet(t, map[string]map[string][]byte{"packlong@1": apLong, "packshort@1": apShort, "packnone@1": apNone}),
		n13Other:   routeSet(t, map[string]map[string][]byte{"packlong@1": apLong}),
	}
	w := newN13WorldOf(t, apEnv(t), packload.Pack{}, sets)
	reqs := map[string]n13Request{}
	for n, c := range []struct{ tenant, capability string }{{confTenant, "cap.long"}, {confTenant, "cap.short"}, {confTenant, "cap.none"}, {confTenant, "cap.nobody"}, {n13Other, "cap.long"}, {n13Other, "cap.short"}} {
		reqs[c.tenant+"/"+c.capability] = w.requestFor(c.tenant, fmt.Sprint(n+1), c.capability)
	}
	w.clk.Advance(4 * time.Minute)
	old := map[string]any{"auth_time": w.clk.Now().Add(-2 * time.Minute).Unix()}
	other := map[string]any{"amr": []string{"pop"}}
	accepted := 0
	for i, c := range []struct {
		what, tenant, capability string
		over                     map[string]any
		want                     int
	}{
		{"the first pack's other factor", confTenant, "cap.long", other, http.StatusForbidden},
		{"the second pack's old login", confTenant, "cap.short", old, http.StatusForbidden},
		{"a pack with no policy", confTenant, "cap.none", nil, http.StatusForbidden},
		{"a capability no pack declares", confTenant, "cap.nobody", nil, http.StatusForbidden},
		{"a capability only another tenant's pack declares", n13Other, "cap.short", nil, http.StatusForbidden},
		{"the first pack's old login", confTenant, "cap.long", old, http.StatusAccepted},
		{"the second pack's other factor", confTenant, "cap.short", other, http.StatusAccepted},
		{"the same pack in the other tenant", n13Other, "cap.long", old, http.StatusAccepted},
	} {
		r := reqs[c.tenant+"/"+c.capability]
		if code := w.accept(c.tenant, n13Approver, r.id, w.token(r, fmt.Sprintf("jti_p%d", i), c.over)); code != c.want {
			t.Errorf("%s: status %d, want %d", c.what, code, c.want)
		}
		if c.want == http.StatusAccepted {
			accepted++
		}
	}
	w.recorded(accepted, "after every pack")
	for key, want := range map[string]string{confTenant + "/cap.long": "packlong_channel", confTenant + "/cap.short": "packshort_channel", n13Other + "/cap.long": "packlong_channel"} {
		if _, _, _, p := w.receivedEvent(reqs[key]); p.Approval == nil || p.Approval.Channel != want { // the Record names the channel of the pack that owns the capability
			t.Errorf("%s: the event records %+v, want the channel %s", key, p.Approval, want)
		}
	}
}

// The login age of a pack's governed limits (TRU-15: the stricter of the pack's two) is that pack's alone: it neither shortens nor lengthens another's.
func TestTheGovernedLoginAgeOfOnePackIsNotAnothers(t *testing.T) {
	limits, err := os.ReadFile("testdata/approval_step_up_limits.json") // SYNTHETIC: one second
	if err != nil {
		t.Fatal(err)
	}
	strict := apMembers("packshort", "cap.short", apPolicy("packshort", 60, `"hwk"`, `"hwk"`))
	strict["limits:packshort/governed.json"] = limits
	ev, err := buildApprovalEvidence(apEnv(t), clock.NewManual(apiEpoch), packload.Pack{}, map[string]packset.Set{"ten_a": routeSet(t, map[string]map[string][]byte{"packlong@1": apLong, "packshort@1": strict})})
	if err != nil {
		t.Fatal(err)
	}
	if long, short := ev.policyFor("ten_a", "cap.long").MaxAge, ev.policyFor("ten_a", "cap.short").MaxAge; long != 600*time.Second || short != time.Second {
		t.Errorf("the login ages are %s and %s, want 10m0s and 1s", long, short)
	}
}

func TestACapabilityTwoPacksOfATenantDeclareHasNoPolicy(t *testing.T) { // two owners are no owner, whichever order they are read in
	twin := apMembers("packshort", "cap.long", apPolicy("packshort", 60, `"hwk"`, `"hwk"`))
	third := apMembers("packnone", "cap.long", apPolicy("packnone", 60, `"hwk"`, `"hwk"`))
	for name, packs := range map[string]map[string]map[string][]byte{
		"two":   {"packlong@1": apLong, "packshort@1": twin},
		"three": {"packlong@1": apLong, "packshort@1": twin, "packnone@1": third},
	} {
		ev, err := buildApprovalEvidence(apEnv(t), clock.NewManual(apiEpoch), packload.Pack{}, map[string]packset.Set{"ten_a": routeSet(t, packs)})
		if err != nil || ev == nil {
			t.Fatalf("%s: %v, %v", name, ev, err)
		}
		if pol := ev.policyFor("ten_a", "cap.long"); pol.MaxAge != 0 {
			t.Errorf("%s packs own the capability and it has a policy: %+v", name, pol)
		}
	}
}

// With pack sets the one pack of the process is never consulted: a tenant with no set has no pack.
func TestTheOnePackNeverAnswersForATenantOfTheSets(t *testing.T) {
	sets := map[string]packset.Set{"ten_a": routeSet(t, map[string]map[string][]byte{"packlong@1": apLong})}
	env := aaEnv(t, map[string]string{EnvApprovalEvidencePath: apPath("packlong") + "," + aaPolicyPath})
	ev, err := buildApprovalEvidence(env, clock.NewManual(apiEpoch), aaPack("syn"), sets)
	if err != nil || ev == nil || ev.policyFor("ten_a", "cap.long").MaxAge != 600*time.Second {
		t.Fatalf("got %v, %v; want the set's policy", ev, err)
	}
	for _, q := range [][2]string{{"ten_a", "cap.change"}, {"ten_b", "cap.change"}, {"ten_b", "cap.long"}, {"", "cap.long"}, {"ten_a", ""}} {
		if pol := ev.policyFor(q[0], q[1]); pol.MaxAge != 0 {
			t.Errorf("%v has a policy: %+v", q, pol)
		}
	}
}

func TestAnApprovalEvidencePathListThatIsNotOneDocumentAPackStopsTheProcess(t *testing.T) {
	two := apMembers("packlong", "cap.long", apPolicy("packlong", 600, `"hwk"`, `"hwk"`))
	two["limits:packlong/second.json"] = []byte(apPolicy("packlong", 60, `"hwk"`, `"hwk"`))
	for name, c := range map[string]struct {
		paths   string
		members map[string][]byte
	}{
		"two documents of one pack": {apPath("packlong") + ",packlong/second.json", two},
		"an empty path":             {apPath("packlong") + ",", apLong},
		"the same path twice":       {apPath("packlong") + "," + apPath("packlong"), apLong},
		"another pack's document":   {apPath("packlong"), apMembers("packlong", "cap.long", apPolicy("packshort", 60, `"hwk"`, `"hwk"`))},
	} {
		sets := map[string]packset.Set{"ten_a": routeSet(t, map[string]map[string][]byte{"packlong@1": c.members})}
		if ev, err := buildApprovalEvidence(aaEnv(t, map[string]string{EnvApprovalEvidencePath: c.paths}), clock.NewManual(apiEpoch), packload.Pack{}, sets); err == nil || ev != nil {
			t.Errorf("%s: got %v, %v; want an error and no gate", name, ev, err)
		}
	}
}

// The composition gives the gate the tenants' pack sets: the document of a pack that is only in a set judges that pack's capability, although the one pack of the process pins no document.
func TestTheComposedGateReadsThePacksOfTheTenantsSets(t *testing.T) {
	e, d := fullEnv(t), productionDeps()
	d.StandingStart = noStandingStart // the tenants' logins are lazy here and cannot answer (as compose_full_test.go)
	d = withNoRouteStart(d)
	approvalEnv := aaEnv(t, map[string]string{EnvApprovalKeyFile: writeApprovalKey(t), EnvApprovalEvidencePath: apPath("packlong")})
	for _, n := range approvalSettingNames {
		e[n] = approvalEnv.Getenv(n)
	}
	real := realSetBoundTo(t, "en-NG")
	readable := maps.Clone(apLong) // the write path reads every pack of the set, so this one is a whole pack: the shipped one under another id
	readable["pack"] = renamedPack(t, "packlong", "cap.long")
	bindings, verified := []packset.Binding{{Ref: "packlong@1", ManifestSHA256: routeHash, Locale: "en-NG"}}, []packset.Verified{{Ref: "packlong@1", ManifestSHA256: routeHash, Members: readable}}
	for _, l := range real.Loaded() {
		members := map[string][]byte{}
		for _, name := range real.MemberNames(l.Ref) {
			members[name], _ = real.Member(l.Ref, name)
		}
		bindings, verified = append(bindings, packset.Binding{Ref: l.Ref, ManifestSHA256: l.ManifestSHA256, Locale: "en-NG"}), append(verified, packset.Verified{Ref: l.Ref, ManifestSHA256: l.ManifestSHA256, Members: members})
	}
	set, err := packset.Resolve(bindings, verified)
	if err != nil {
		t.Fatal(err)
	}
	wire := d.WireTrust
	d.WireTrust = func(in trustWiringIn) (trustWired, error) {
		w, err := wire(in)
		w.PackSets = map[string]packset.Set{fullTenant: set}
		return w, err
	}
	clk := clock.NewManual(apiEpoch)
	c, _, closer, err := buildComponentsWith(t.Context(), mcEnvOf(e), clk, ids.New(clk, nil), slog.New(slog.DiscardHandler), d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closer)
	if c.Confirmations == nil || c.Confirmations.Evidence == nil {
		t.Fatal("no gate was composed")
	}
	if pol := c.Confirmations.Evidence.policyFor(fullTenant, "cap.long"); pol.MaxAge != 600*time.Second {
		t.Errorf("the capability of a pack of the tenant's set is judged by %+v, want that pack's policy", pol)
	}
}

// renamedPack is the shipped pack under another id, with one capability of another id and nothing that names the others.
func renamedPack(t *testing.T, id, capability string) []byte {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal(tiVerified(t).Pack, &d); err != nil {
		t.Fatal(err)
	}
	d["pack_id"] = id
	first := d["capabilities"].([]any)[0].(map[string]any)
	first["capability_id"] = capability
	d["capabilities"] = []any{first}
	d["action_graph_files"] = []any{}
	delete(d, "handoff")
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func writeApprovalKey(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "approval.pem")
	if err := os.WriteFile(p, aaKeyPEM(t), 0o400); err != nil {
		t.Fatal(err)
	}
	return p
}
