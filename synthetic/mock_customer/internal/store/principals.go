package store

// A927 (noema#1273): the principals of the SYNTHETIC tenant. The runtime only reads them; the bench can replace them with a case's (A1043). They are not facts: a fact is a scalar (action-connector.v1), so the arrays are served by a
// route of their own. A beneficiary carries exactly the four fields of benchmark-fixture.v1 beneficiaries[] (without owner and tenant, which the route implies).

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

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
func (s *Store) Principal(ctx context.Context, id string) (Principal, bool, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT body FROM principals WHERE principal_id = $1`, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, false, nil
	}
	if err != nil {
		return Principal{}, false, err
	}
	var p Principal
	if err := json.Unmarshal(raw, &p); err != nil {
		return Principal{}, false, err
	}
	return p, true, nil
}

// seedPrincipalRows inserts the seed principals that are not there yet (idempotent).
func (s *Store) seedPrincipalRows(ctx context.Context) error {
	for id, p := range seedPrincipals() {
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO principals (principal_id, body) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, b); err != nil {
			return err
		}
	}
	return nil
}

// LoadPrincipals replaces every principal with the ones given, in one transaction.
func (s *Store) LoadPrincipals(ctx context.Context, principals map[string]Principal) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // a rollback after commit is a no-op
	if _, err := tx.Exec(ctx, `DELETE FROM principals`); err != nil {
		return err
	}
	for id, p := range principals {
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO principals (principal_id, body) VALUES ($1, $2)`, id, b); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
