package store

// A927 (noema#1273): the principals of the SYNTHETIC tenant. They are fixed data, read-only, and not facts: a fact is a scalar (action-connector.v1), so the arrays are served by a
// route of their own. A beneficiary carries exactly the four fields of benchmark-fixture.v1 beneficiaries[] (without owner and tenant, which the route implies).

// Principal is one principal as the read route answers it.
type Principal struct {
	PrincipalID   string           `json:"principal_id"`
	DisplayName   string           `json:"display_name"`
	Roles         []string         `json:"roles"`
	AccountRefs   []string         `json:"account_refs"`
	Beneficiaries []map[string]any `json:"beneficiaries"`
}

func seedPrincipals() map[string]Principal {
	return map[string]Principal{
		"prn_0001": {PrincipalID: "prn_0001", DisplayName: "SYNTHETIC principal one", Roles: []string{"customer"}, AccountRefs: []string{"acc_prn_0001"},
			Beneficiaries: []map[string]any{{"beneficiary_id": "ben_0001", "name": "SYNTHETIC Beneficiary One", "aliases": []string{"Ben One"}, "account_last4": "0001"}}},
		"prn_0002": {PrincipalID: "prn_0002", DisplayName: "SYNTHETIC principal two", Roles: []string{"customer", "joint_holder"}, AccountRefs: []string{"acc_prn_0002"},
			Beneficiaries: []map[string]any{{"beneficiary_id": "ben_0002", "name": "SYNTHETIC Beneficiary Two", "aliases": []string{}, "account_last4": "0002"}}},
	}
}

// Principal returns the principal, or false if the tenant holds none by that id.
func (s *Store) Principal(id string) (Principal, bool) {
	p, ok := seedPrincipals()[id]
	return p, ok
}
