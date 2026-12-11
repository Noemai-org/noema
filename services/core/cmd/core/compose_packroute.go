package main

import (
	"encoding/json"
	"errors"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// compose_packroute.go routes a capability or an intent node to the pack of the tenant's set that declares it (TRU-19, A1161; N16; REQ-TRU-016, REQ-SEC-004; INV-12, INV-14, INV-16;
// AGENT-13, AGENT-16).
//
// A tenant's pack set holds several verified packs (trust/packset). Every consumer of pack data used to take THE pack; with a set, a read of a capability or a node must go to the pack
// that declares it and to no other, and only to a pack the tenant is bound to. The router is built once from the sets and reads only the verified bytes the set holds (nothing is read
// from a directory again, INV-16, INV-21). It holds no industry term and no capability or node name: it reads what the pack file declares (INV-14).
//
// What a route carries: the ref, the pack file's verified bytes (any pack version), and the trustpack.Pack when trustpack can decode the pack. trustpack reads pack.v1 and the pack.v1
// view of pack.v3 (platform/packdoc), and that view carries no governed write. So a pack.v2 pack, or a pack.v3 pack that declares a governed write (packdoc.ErrGovernedWrite), is routed
// but carries no trustpack.Pack: a Trust adapter that needs one gets errPackRouteNoTrustPack and refuses, it never reads another pack in its place (fail closed). Any other pack.v3 or
// pack.v1 pack that trustpack cannot load stops the router (errPackRouteLoad). Closing the governed-write gap is trustpack's own change, not this router's.
//
// Fail closed. A capability or a node that two packs of one tenant both declare is ambiguous and no router is built: nothing is read against a guess. A tenant with no set, a capability or
// node no pack of the tenant's set declares, and an empty name all give errPackRouteUnknown. The same capability in the packs of two DIFFERENT tenants is not ambiguous: a route is
// always asked with its tenant. No error names a tenant, a ref, a capability or a node (AGENT-13).

var (
	errPackRouteUnknown     = errors.New("cmd/core: no pack of the tenant's set declares it")
	errPackRouteAmbiguous   = errors.New("cmd/core: two packs of one tenant declare the same capability or intent node")
	errPackRouteLoad        = errors.New("cmd/core: a pack of a tenant's set cannot be read for routing")
	errPackRouteNoTrustPack = errors.New("cmd/core: the pack that declares it is not one trustpack can decode")
)

// The schema_versions of the pack files trustpack decodes (A1171: a pack is v1 or v3).
const (
	packSchemaV1 = "1.0"
	packSchemaV3 = "3.0"
)

// routedPack is the answer of a route.
type routedPack struct {
	Ref string // the pack_ref of the tenant's set, the one PACK_LOADED names
	Raw []byte // the verified bytes of the pack file, a copy
	// Pack is the trustpack.Pack of a pack.v1 or pack.v3 pack. It is nil for any other version; TrustPack says so with an error.
	Pack *trustpack.Pack
}

// TrustPack is the trustpack.Pack of the route, or errPackRouteNoTrustPack when trustpack cannot decode that pack.
func (r routedPack) TrustPack() (*trustpack.Pack, error) {
	if r.Pack == nil {
		return nil, errPackRouteNoTrustPack
	}
	return r.Pack, nil
}

type tenantRoutes struct {
	packs map[string]routedPack // by pack_ref
	caps  map[string]string     // capability id -> pack_ref
	nodes map[string]string     // intent node id -> pack_ref
}

// packRouter answers, for a tenant, which pack of its set declares a capability or an intent node.
type packRouter struct {
	tenants map[string]tenantRoutes
}

// newPackRouter reads every pack of every set and records what each declares. It returns no router when a pack cannot be read or when two packs of one tenant declare the same
// capability or node.
func newPackRouter(sets map[string]packset.Set) (*packRouter, error) {
	r := &packRouter{tenants: make(map[string]tenantRoutes, len(sets))}
	for tenant, set := range sets {
		tr := tenantRoutes{packs: map[string]routedPack{}, caps: map[string]string{}, nodes: map[string]string{}}
		for _, ref := range set.Refs() {
			raw, ok := set.Member(ref, "pack")
			if !ok {
				return nil, errPackRouteLoad
			}
			var doc struct {
				Schema string `json:"schema_version"`
				Caps   []struct {
					ID string `json:"capability_id"`
				} `json:"capabilities"`
				Nodes []struct {
					ID string `json:"node_id"`
				} `json:"intent_nodes"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil || doc.Schema == "" {
				return nil, errPackRouteLoad
			}
			rp := routedPack{Ref: ref, Raw: raw}
			if doc.Schema == packSchemaV1 || doc.Schema == packSchemaV3 && !carriesGovernedWrite(raw) {
				p, err := trustPackOf(func(name string) ([]byte, bool) { return set.Member(ref, name) })
				if err != nil {
					return nil, errPackRouteLoad
				}
				rp.Pack = p
			}
			tr.packs[ref] = rp
			for _, c := range doc.Caps {
				if err := claim(tr.caps, ref, c.ID); err != nil {
					return nil, err
				}
			}
			for _, n := range doc.Nodes {
				if err := claim(tr.nodes, ref, n.ID); err != nil {
					return nil, err
				}
			}
		}
		r.tenants[tenant] = tr
	}
	return r, nil
}

// trustPackOf builds the trustpack.Pack of a pack.v1 or pack.v3 pack from its verified members: the pack file and the action graphs it names. The limits files are not read here: routing needs the
// pack's capabilities and nodes, not its clocks.
func trustPackOf(member func(name string) ([]byte, bool)) (*trustpack.Pack, error) {
	raw, ok := member("pack")
	if !ok {
		return nil, errPackRouteLoad
	}
	var head struct {
		Graphs []string `json:"action_graph_files"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, errPackRouteLoad
	}
	graphs := make(map[string][]byte, len(head.Graphs))
	for _, path := range head.Graphs {
		b, ok := member("graph:" + path)
		if !ok {
			return nil, errPackRouteLoad
		}
		graphs[path] = b
	}
	return trustpack.LoadVerified(raw, graphs)
}

// carriesGovernedWrite says whether the pack.v1 view refuses the pack only because it declares a governed write, which that view cannot carry. Every other answer of the view is
// trustPackOf's to act on.
func carriesGovernedWrite(raw []byte) bool {
	_, err := packdoc.Decode(raw)
	return errors.Is(err, packdoc.ErrGovernedWrite)
}

// claim records that ref declares the name, and refuses a name another pack of the tenant already declared. An empty name is the pack's own error and is not recorded.
func claim(owner map[string]string, ref, name string) error {
	if name == "" {
		return nil
	}
	if _, taken := owner[name]; taken {
		return errPackRouteAmbiguous
	}
	owner[name] = ref
	return nil
}

// PackOfCapability gives the pack of the tenant's set that declares the capability.
func (r *packRouter) PackOfCapability(tenant, capability string) (routedPack, error) {
	return r.route(tenant, capability, func(t tenantRoutes) map[string]string { return t.caps })
}

// PackOfNode gives the pack of the tenant's set that declares the intent node.
func (r *packRouter) PackOfNode(tenant, node string) (routedPack, error) {
	return r.route(tenant, node, func(t tenantRoutes) map[string]string { return t.nodes })
}

func (r *packRouter) route(tenant, name string, owners func(tenantRoutes) map[string]string) (routedPack, error) {
	if r == nil || tenant == "" || name == "" {
		return routedPack{}, errPackRouteUnknown
	}
	tr, ok := r.tenants[tenant]
	if !ok {
		return routedPack{}, errPackRouteUnknown
	}
	ref, ok := owners(tr)[name]
	if !ok {
		return routedPack{}, errPackRouteUnknown
	}
	rp := tr.packs[ref]
	rp.Raw = append([]byte(nil), rp.Raw...)
	return rp, nil
}
