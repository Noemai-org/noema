package agentkeys

import (
	"context"
	"errors"
	"path/filepath"
)

// KeySource is the key-verifier seam of A1490 (D3 step 5, D13): it gives a tenant's current VALID list, or the *InvalidError of an INVALID one. The edge
// checks every agent-route request against the list it returns, before the proposal signature is verified (A1507 point 1), and never against an
// earlier list (OD-P-228 point 2: no stale fallback).
type KeySource interface {
	Current(ctx context.Context, tenant string) (*List, error)
}

// ErrUnknownTenant is the answer for a tenant this deployment does not serve.
var ErrUnknownTenant = errors.New("agentkeys: the tenant is not served")

// Static is the BEN-39 P2 source: each served tenant's file read once, at start. A tenant whose file is wrong stays INVALID with its reason until the
// process restarts. BEN-39 P4 replaces it with the synchronous reload of OD-P-228 behind KeySource.
type Static struct {
	lists map[string]*List
	errs  map[string]error
}

// LoadStatic reads <dir>/<tenant>.json for every served tenant. It fails only on a programming error (no tenants, a tenant that is not a tenant id,
// unset bounds); a wrong file is that tenant's INVALID state, not a failure to start.
func LoadStatic(dir string, tenants []string, b Bounds) (*Static, error) {
	if len(tenants) == 0 {
		return nil, errors.New("agentkeys: no tenants")
	}
	if !b.set() {
		return nil, ErrBoundsUnset
	}
	s := &Static{lists: map[string]*List{}, errs: map[string]error{}}
	for _, t := range tenants {
		if !tenantRe.MatchString(t) {
			return nil, errors.New("agentkeys: a served tenant is not a tenant id")
		}
		l, err := ReadFile(filepath.Join(dir, t+".json"), t, b)
		if err != nil {
			s.errs[t] = err
			continue
		}
		s.lists[t] = l
	}
	return s, nil
}

// Current returns the tenant's list, its INVALID error, or ErrUnknownTenant.
func (s *Static) Current(_ context.Context, tenant string) (*List, error) {
	if l, ok := s.lists[tenant]; ok {
		return l, nil
	}
	if err, ok := s.errs[tenant]; ok {
		return nil, err
	}
	return nil, ErrUnknownTenant
}
