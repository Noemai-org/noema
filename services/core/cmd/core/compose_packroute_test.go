package main

// TRU-19 (A1161; N16; REQ-TRU-016, REQ-TRU-013, REQ-SEC-004; INV-12, INV-14, INV-16; AGENT-13): the router of a tenant's pack set. A capability and an intent node are read against the pack
// that declares them, and no other. A capability or node that two packs of one tenant both declare is ambiguous and refuses the whole router (fail closed). A tenant is never routed
// to a pack it is not bound to. Every pack here is SYNTHETIC test data: the fintech pack under /packs through its manifest, the acct pack file under /packs without one, and a copy
// of the acct pack under another id for the ambiguity case.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const (
	routeFinCap   = "fin.cap.lookup_account"
	routeAcctCap  = "acct.cap.update_contact_channel"
	routeFinNode  = "fin.payments.exception.investigate"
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

// routeAcctMembers is the acct pack file as it is on main: one file, no manifest, no graph, no limits.
func routeAcctMembers(t *testing.T) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "acct_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"pack": raw}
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

// REQ-TRU-016: one tenant, two packs; a capability of each is routed to the pack that declares it, and that pack answers for it and the other does not.
func TestACapabilityIsRoutedToThePackThatDeclaresItInOneTenant(t *testing.T) {
	r, err := newPackRouter(routeWorld(t), trustPackOf)
	if err != nil {
		t.Fatal(err)
	}
	finPack, finRef, err := r.PackOfCapability("ten_aa", routeFinCap)
	if err != nil || finRef != "fin@1" {
		t.Fatalf("the fin capability: ref %q, err %v", finRef, err)
	}
	acctPack, acctRef, err := r.PackOfCapability("ten_aa", routeAcctCap)
	if err != nil || acctRef != "acct@1" {
		t.Fatalf("the acct capability: ref %q, err %v", acctRef, err)
	}
	if finPack == acctPack || !strings.HasPrefix(finPack.Ref(), "fin@") || !strings.HasPrefix(acctPack.Ref(), "acct@") {
		t.Fatalf("each capability must be read against its own pack: %q and %q", finPack.Ref(), acctPack.Ref())
	}
	finReg, err := finPack.Registry()
	if err != nil {
		t.Fatal(err)
	}
	acctReg, err := acctPack.Registry()
	if err != nil {
		t.Fatal(err)
	}
	if !finReg.Registered(routeFinCap) || finReg.Registered(routeAcctCap) || !acctReg.Registered(routeAcctCap) || acctReg.Registered(routeFinCap) {
		t.Fatal("a pack must answer for its own capability and not for the other pack's")
	}
}

// REQ-TRU-016: an intent node is routed the same way.
func TestAnIntentNodeIsRoutedToThePackThatDeclaresIt(t *testing.T) {
	r, err := newPackRouter(routeWorld(t), trustPackOf)
	if err != nil {
		t.Fatal(err)
	}
	for node, want := range map[string]string{routeFinNode: "fin@1", routeAcctNode: "acct@1"} {
		_, ref, err := r.PackOfNode("ten_aa", node)
		if err != nil || ref != want {
			t.Fatalf("node routed to %q (want %q), err %v", ref, want, err)
		}
	}
}

// REQ-SEC-004, INV-12: a tenant is routed only to the packs it is bound to. ten_bb is bound to fin only, so an acct capability is unknown to it; so is any capability of a tenant with no set.
func TestATenantIsNeverRoutedToAPackItIsNotBoundTo(t *testing.T) {
	r, err := newPackRouter(routeWorld(t), trustPackOf)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.PackOfCapability("ten_bb", routeFinCap); err != nil {
		t.Fatalf("ten_bb is bound to fin: %v", err)
	}
	for _, c := range []struct{ tenant, capability string }{{"ten_bb", routeAcctCap}, {"ten_cc", routeFinCap}, {"ten_aa", "fin.cap.no_such_capability"}, {"", routeFinCap}} {
		_, _, err := r.PackOfCapability(c.tenant, c.capability)
		if !errors.Is(err, errPackRouteUnknown) {
			t.Fatalf("tenant %q capability %q: got %v, want errPackRouteUnknown", c.tenant, c.capability, err)
		}
	}
	if _, _, err := r.PackOfNode("ten_bb", routeAcctNode); !errors.Is(err, errPackRouteUnknown) {
		t.Fatalf("an acct node for a tenant bound to fin only: %v", err)
	}
}

// INV-16: a capability that two packs of one tenant both declare is ambiguous; no router is built, so nothing is read against a guess. A second tenant that holds only one of them is not affected.
func TestACapabilityTwoPacksOfOneTenantDeclareRefusesTheRouter(t *testing.T) {
	acct := routeAcctMembers(t)
	twin := map[string][]byte{"pack": []byte(strings.Replace(string(acct["pack"]), `"pack_id": "acct"`, `"pack_id": "acct2"`, 1))}
	if string(twin["pack"]) == string(acct["pack"]) {
		t.Fatal("the synthetic twin was not made: the pack id was not found")
	}
	sets := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"acct@1": acct, "acct2@1": twin})}
	_, err := newPackRouter(sets, trustPackOf)
	if !errors.Is(err, errPackRouteAmbiguous) {
		t.Fatalf("got %v, want errPackRouteAmbiguous", err)
	}
	for _, leak := range []string{routeAcctCap, routeAcctNode, "ten_aa", "acct@1", "acct2@1"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("the error names %q (AGENT-13)", leak)
		}
	}
	ok := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"acct@1": acct}), "ten_bb": routeSet(t, map[string]map[string][]byte{"acct2@1": twin})}
	if _, err := newPackRouter(ok, trustPackOf); err != nil {
		t.Fatalf("one capability in the packs of two different tenants is not ambiguous: %v", err)
	}
}

// INV-16: a pack of the set that does not load as a pack refuses the router, and the error names no member, ref or tenant.
func TestAPackOfTheSetThatDoesNotLoadRefusesTheRouter(t *testing.T) {
	sets := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"acct@1": {"pack": []byte(`{"not":"a pack"}`)}})}
	_, err := newPackRouter(sets, trustPackOf)
	if err == nil || errors.Is(err, errPackRouteAmbiguous) {
		t.Fatalf("got %v, want a refusal that is not an ambiguity", err)
	}
	if strings.Contains(err.Error(), "ten_aa") || strings.Contains(err.Error(), "acct@1") {
		t.Fatalf("the error names a tenant or a ref: %v", err)
	}
}

var _ = trustpack.ErrPack
