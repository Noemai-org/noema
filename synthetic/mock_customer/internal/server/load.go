package server

// IL's load route (A927, A1043): the bench replaces the principals with one benchmark case's, in the shape benchmark/fixtures/vellum.py makes. Bench listener and bench credential
// only (the check is NewTruth's). SYNTHETIC.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"

	"github.com/Noemai-org/noema/synthetic/mock_customer/internal/store"
)

// maxLoad bounds one case's principals; it is not a threshold of Noema's.
const maxLoad = 1 << 20

var loadIDRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

type beneficiaryIn struct {
	BeneficiaryID *string   `json:"beneficiary_id"`
	Owner         *string   `json:"owner"` // the fixture carries it; the route implies it, so it is checked and not served
	Name          *string   `json:"name"`
	Aliases       *[]string `json:"aliases"`
	AccountLast4  *string   `json:"account_last4"`
}

type principalIn struct {
	PrincipalID   *string          `json:"principal_id"`
	DisplayName   *string          `json:"display_name"`
	Roles         *[]string        `json:"roles"`
	AccountRefs   *[]string        `json:"account_refs"`
	Beneficiaries *[]beneficiaryIn `json:"beneficiaries"`
}

func (in *principalIn) principal(id string) (store.Principal, bool) {
	if in == nil || in.PrincipalID == nil || *in.PrincipalID != id || !loadIDRe.MatchString(id) || in.DisplayName == nil || in.Roles == nil || in.AccountRefs == nil || in.Beneficiaries == nil {
		return store.Principal{}, false
	}
	list := make([]map[string]any, 0, len(*in.Beneficiaries))
	for _, b := range *in.Beneficiaries {
		if b.BeneficiaryID == nil || b.Name == nil || b.Aliases == nil || b.AccountLast4 == nil || (b.Owner != nil && *b.Owner != id) {
			return store.Principal{}, false
		}
		list = append(list, map[string]any{"beneficiary_id": *b.BeneficiaryID, "name": *b.Name, "aliases": *b.Aliases, "account_last4": *b.AccountLast4})
	}
	return store.Principal{PrincipalID: id, DisplayName: *in.DisplayName, Roles: *in.Roles, AccountRefs: *in.AccountRefs, Beneficiaries: list}, true
}

// decodeLoad reads the map of principal ID to principal; anything unknown or missing refuses the whole load.
func decodeLoad(r io.Reader) (map[string]store.Principal, bool) {
	body, err := io.ReadAll(io.LimitReader(r, maxLoad+1))
	if err != nil || len(body) > maxLoad {
		return nil, false
	}
	var in map[string]*principalIn
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.More() || in == nil {
		return nil, false
	}
	out := make(map[string]store.Principal, len(in))
	for id, p := range in {
		principal, ok := p.principal(id)
		if !ok {
			return nil, false
		}
		out[id] = principal
	}
	return out, true
}

func postLoad(w http.ResponseWriter, r *http.Request, st *store.Store) {
	principals, ok := decodeLoad(r.Body)
	if !ok {
		fail(w, 400, "not a load request")
		return
	}
	if err := st.LoadPrincipals(r.Context(), principals); err != nil {
		fail(w, 500, "store")
		return
	}
	reply(w, 200, map[string]any{"result": "LOADED", "records": len(principals)})
}
