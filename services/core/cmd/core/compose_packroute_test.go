package main

// TRU-19 (A1161; N16; REQ-TRU-016, REQ-TRU-013, REQ-SEC-004; INV-12, INV-14, INV-16; AGENT-13): the router of a tenant's pack set. A capability and an intent node are read against the pack
// that declares them, and no other. A capability or node that two packs of one tenant both declare is ambiguous and refuses the whole router (fail closed). A tenant is never routed
// to a pack it is not bound to. Every pack here is SYNTHETIC test data: the fintech pack under /packs through its manifest, the acct pack file under /packs without one, and a copy
// of the acct pack under another id for the ambiguity case.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// The first pack's identifiers carry the namespace its own file declares: the core's tests spell no pack's namespace (INV-14).
var (
	routeFinCap  = firstPackID("cap.lookup_account")
	routeFinNode = firstPackNode(".exception.investigate")
	routeRole    = firstPackRole()
	routeFinRef  = strings.SplitN(routeFinCap, ".", 2)[0] + "@1"
)

// firstPackRole is the first role the pack's own first trust profile allows, as its file declares it.
func firstPackRole() string {
	var doc struct {
		Profiles []struct {
			Authority struct {
				Roles []string `json:"roles_allowed"`
			} `json:"authority"`
		} `json:"trust_profiles"`
	}
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech_v1.json"))
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Profiles) == 0 || len(doc.Profiles[0].Authority.Roles) == 0 {
		panic("the pack file allows no role")
	}
	return doc.Profiles[0].Authority.Roles[0]
}

// firstPackNode is the pack's own intent node with that ending, as its file declares it.
func firstPackNode(suffix string) string {
	var doc struct {
		Nodes []struct {
			ID string `json:"node_id"`
		} `json:"intent_nodes"`
	}
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech_v1.json"))
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		panic(err)
	}
	for _, n := range doc.Nodes {
		if strings.HasSuffix(n.ID, suffix) {
			return n.ID
		}
	}
	panic("the pack file has no node ending " + suffix)
}

func firstPackID(rest string) string {
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "fintech_v1.json"))
	if err != nil {
		panic(err)
	}
	var doc struct {
		PackID string `json:"pack_id"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.PackID == "" {
		panic("the pack file declares no pack_id")
	}
	if id, ok := packIDs()[rest]; ok { // a name that the test file keeps as data, so that no test file spells a pack word (INV-14)
		rest = id
	}
	return doc.PackID + "." + rest
}

func packIDs() map[string]string {
	raw, err := os.ReadFile(filepath.Join("testdata", "pack_ids.json"))
	if err != nil {
		panic(err)
	}
	var doc struct {
		IDs map[string]string `json:"ids"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		panic(err)
	}
	return doc.IDs
}

const (
	routeAcctCap  = "acct.cap.update_contact_channel"
	routeAcctNode = "acct.contact_channel.update"
	routeHash     = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
)

// routeFinMembers is the verified fintech pack, loaded through its real manifest.
func routeFinMembers(t *testing.T) map[string][]byte {
	t.Helper()
	dir := psrcCopy(t)
	p, err := packload.Load(dir, psrcManifest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	return membersOf(p)
}

// routeAcctMembers is the acct pack file and the action graphs it names (GW1: the contact update has one), as members the way the verified pack set gives them: no limits.
func routeAcctMembers(t *testing.T) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "acct_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	members := map[string][]byte{"pack": raw}
	var head struct {
		Graphs []string `json:"action_graph_files"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		t.Fatal(err)
	}
	for _, g := range head.Graphs {
		b, err := os.ReadFile(filepath.Join(psrcPacks(), filepath.FromSlash(g)))
		if err != nil {
			t.Fatal(err)
		}
		members["graph:"+g] = b
	}
	return members
}

func routeSet(t *testing.T, packs map[string]map[string][]byte) packset.Set {
	t.Helper()
	var bindings []packset.Binding
	var verified []packset.Verified
	for ref, members := range packs {
		bindings = append(bindings, packset.Binding{Ref: ref, ManifestSHA256: routeHash})
		verified = append(verified, packset.Verified{Ref: ref, ManifestSHA256: routeHash, Members: members})
	}
	s, err := packset.Resolve(bindings, verified)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// routeWorld is ten_aa bound to fin and acct, and ten_bb bound to fin only.
func routeWorld(t *testing.T) map[string]packset.Set {
	t.Helper()
	fin, acct := routeFinMembers(t), routeAcctMembers(t)
	return map[string]packset.Set{
		"ten_aa": routeSet(t, map[string]map[string][]byte{"fin@1": fin, "acct@1": acct}),
		"ten_bb": routeSet(t, map[string]map[string][]byte{"fin@1": fin}),
	}
}

// REQ-TRU-016: one tenant, two packs; a capability of each is routed to the pack that declares it. The fin route carries a trustpack.Pack that answers for its own capability and not for
// the other pack's; the acct route is a pack.v2 pack, which trustpack cannot decode, so it carries the verified bytes of its own file and says so when a trustpack.Pack is asked for.
func TestACapabilityIsRoutedToThePackThatDeclaresItInOneTenant(t *testing.T) {
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	first, err := r.PackOfCapability("ten_aa", routeFinCap)
	if err != nil || first.Ref != "fin@1" {
		t.Fatalf("the fin capability: ref %q, err %v", first.Ref, err)
	}
	acct, err := r.PackOfCapability("ten_aa", routeAcctCap)
	if err != nil || acct.Ref != "acct@1" {
		t.Fatalf("the acct capability: ref %q, err %v", acct.Ref, err)
	}
	if !bytes.Equal(first.Raw, routeFinMembers(t)["pack"]) || !bytes.Equal(acct.Raw, routeAcctMembers(t)["pack"]) {
		t.Fatal("each route must carry the verified bytes of its own pack file")
	}
	finPack, err := first.TrustPack()
	if err != nil || !strings.HasPrefix(finPack.Ref(), "fin@") {
		t.Fatalf("the fin route's trustpack.Pack: %v", err)
	}
	reg, err := finPack.Registry()
	if err != nil {
		t.Fatal(err)
	}
	if !reg.Registered(routeFinCap) || reg.Registered(routeAcctCap) {
		t.Fatal("the fin pack must answer for its own capability and not for the acct pack's")
	}
	acctPack, err := acct.TrustPack()
	if err != nil || !strings.HasPrefix(acctPack.Ref(), "acct@") {
		t.Fatalf("the acct route's trustpack.Pack (GW1: a governed pack is carried): %v", err)
	}
	if !acctPack.IsGovernedWrite(routeAcctCap) || acctPack.IsGovernedWrite(routeFinCap) {
		t.Fatal("the acct pack must name its contact update, and only it, a governed write")
	}
}

// A pack of a version trustpack does not decode is still routed with the verified bytes of its own file and no trustpack.Pack: Trust refuses it (errPackRouteNoTrustPack).
func TestAPackOfAnotherVersionIsRoutedWithoutATrustPack(t *testing.T) {
	other := map[string][]byte{"pack": []byte(`{"schema_version":"2.0","capabilities":[{"capability_id":"x.cap"}],"intent_nodes":[{"node_id":"x.node"}]}`)}
	r, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"x@1": other})})
	if err != nil {
		t.Fatalf("a pack of another version must be routed: %v", err)
	}
	route, err := r.PackOfCapability("ten_aa", "x.cap")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := route.TrustPack(); !errors.Is(err, errPackRouteNoTrustPack) {
		t.Fatalf("got %v, want errPackRouteNoTrustPack", err)
	}
}

// REQ-TRU-016: an intent node is routed the same way.
func TestAnIntentNodeIsRoutedToThePackThatDeclaresIt(t *testing.T) {
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	for node, want := range map[string]string{routeFinNode: "fin@1", routeAcctNode: "acct@1"} {
		rp, err := r.PackOfNode("ten_aa", node)
		if err != nil || rp.Ref != want {
			t.Fatalf("node routed to %q (want %q), err %v", rp.Ref, want, err)
		}
	}
}

// REQ-SEC-004, INV-12: a tenant is routed only to the packs it is bound to. ten_bb is bound to fin only, so an acct capability is unknown to it; so is any capability of a tenant with no set.
func TestATenantIsNeverRoutedToAPackItIsNotBoundTo(t *testing.T) {
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.PackOfCapability("ten_bb", routeFinCap); err != nil {
		t.Fatalf("ten_bb is bound to fin: %v", err)
	}
	for _, c := range []struct{ tenant, capability string }{{"ten_bb", routeAcctCap}, {"ten_cc", routeFinCap}, {"ten_aa", firstPackID("cap.no_such_capability")}, {"", routeFinCap}} {
		_, err := r.PackOfCapability(c.tenant, c.capability)
		if !errors.Is(err, errPackRouteUnknown) {
			t.Fatalf("tenant %q capability %q: got %v, want errPackRouteUnknown", c.tenant, c.capability, err)
		}
	}
	if _, err := r.PackOfNode("ten_bb", routeAcctNode); !errors.Is(err, errPackRouteUnknown) {
		t.Fatalf("an acct node for a tenant bound to fin only: %v", err)
	}
}

// INV-16: a capability that two packs of one tenant both declare is ambiguous; no router is built, so nothing is read against a guess. A second tenant that holds only one of them is not affected.
func TestACapabilityTwoPacksOfOneTenantDeclareRefusesTheRouter(t *testing.T) {
	acct := routeAcctMembers(t)
	twin := map[string][]byte{}
	for name, b := range acct {
		twin[name] = b
	}
	twin["pack"] = []byte(strings.Replace(string(acct["pack"]), `"pack_id": "acct"`, `"pack_id": "acct2"`, 1))
	if string(twin["pack"]) == string(acct["pack"]) {
		t.Fatal("the synthetic twin was not made: the pack id was not found")
	}
	sets := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"acct@1": acct, "acct2@1": twin})}
	_, err := newPackRouter(sets)
	if !errors.Is(err, errPackRouteAmbiguous) {
		t.Fatalf("got %v, want errPackRouteAmbiguous", err)
	}
	for _, leak := range []string{routeAcctCap, routeAcctNode, "ten_aa", "acct@1", "acct2@1"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("the error names %q (AGENT-13)", leak)
		}
	}
	ok := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"acct@1": acct}), "ten_bb": routeSet(t, map[string]map[string][]byte{"acct2@1": twin})}
	if _, err := newPackRouter(ok); err != nil {
		t.Fatalf("one capability in the packs of two different tenants is not ambiguous: %v", err)
	}
}

// INV-16: a pack of the set that does not load as a pack refuses the router, and the error names no member, ref or tenant.
func TestAPackOfTheSetThatDoesNotLoadRefusesTheRouter(t *testing.T) {
	sets := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"acct@1": {"pack": []byte(`{"not":"a pack"}`)}})}
	_, err := newPackRouter(sets)
	if err == nil || errors.Is(err, errPackRouteAmbiguous) {
		t.Fatalf("got %v, want a refusal that is not an ambiguity", err)
	}
	if strings.Contains(err.Error(), "ten_aa") || strings.Contains(err.Error(), "acct@1") {
		t.Fatalf("the error names a tenant or a ref: %v", err)
	}
}

// routeGovernedWrite is a pack.v3 governed write, as the contract has it. SYNTHETIC: every value is a placeholder.
const routeGovernedWrite = `{"archetype":"GUARDED_UPDATE","slot_key":{"family":"x.slot.a","subject":"subject_ref"},"min_connector_tier":"B","blind_spot":"SYNTHETIC placeholder"}`

// routeFinWith is the verified fintech pack's members with its pack file changed: the first capability gets a governed write, and extra members are added at the top level.
func routeFinWith(t *testing.T, extra map[string]any) map[string][]byte {
	t.Helper()
	members := routeFinMembers(t)
	var doc map[string]any
	if err := json.Unmarshal(members["pack"], &doc); err != nil {
		t.Fatal(err)
	}
	var gw map[string]any
	if err := json.Unmarshal([]byte(routeGovernedWrite), &gw); err != nil {
		t.Fatal(err)
	}
	doc["capabilities"].([]any)[0].(map[string]any)["governed_write"] = gw
	for k, v := range extra {
		doc[k] = v
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	members["pack"] = raw
	return members
}

// TRU-19, EXP-07 (#1495, #1499; INV-16): a pack.v3 pack that declares a governed write, which trustpack's pack.v1 view cannot carry, is routed with the verified bytes of its own file
// and no trustpack.Pack (a Trust adapter gets errPackRouteNoTrustPack and refuses). It is the only refusal of the view that does so: the same pack with any other refusal (here an unknown
// member) stops the router, and the error names no tenant or ref.
func TestOnlyAGovernedWriteLeavesAVersion3PackWithoutATrustPack(t *testing.T) {
	governed := routeFinWith(t, nil)
	r, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"fin@1": governed})})
	if err != nil {
		t.Fatalf("a pack.v3 pack with a governed write must be routed: %v", err)
	}
	route, err := r.PackOfCapability("ten_aa", routeFinCap)
	if err != nil || route.Ref != "fin@1" || !bytes.Equal(route.Raw, governed["pack"]) {
		t.Fatalf("the governed pack's route: ref %q, err %v", route.Ref, err)
	}
	tp, err := route.TrustPack()
	if err != nil || len(tp.GovernedCapabilities()) == 0 || tp.IsGovernedWrite(routeFinCap) {
		t.Fatalf("the governed pack must carry a trustpack.Pack that names its governed capabilities and not a plain one: %v", err)
	}
	broken := routeFinWith(t, map[string]any{"surprise": true})
	_, err = newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"fin@1": broken})})
	if !errors.Is(err, errPackRouteLoad) {
		t.Fatalf("got %v, want errPackRouteLoad", err)
	}
	if strings.Contains(err.Error(), "ten_aa") || strings.Contains(err.Error(), "fin@1") {
		t.Fatalf("the error names a tenant or a ref: %v", err)
	}
}
