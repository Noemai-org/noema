package store

// A994: fresh subjects for the qualification harness. Each is a copy of one seed record that the commands accept. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// SubjectKind is the <vertical>.<kind> of this target's subject refs.
const SubjectKind = "fin.transaction"

const subjectTemplate = "ENT-1001"

// ErrTemplate is returned for a template that is not on offer.
var ErrTemplate = errors.New("store: that template is not on offer")

// Templates are the seed records a fresh subject may be a copy of: the one the correction accepts (the default) and the unmatched charge the refund accepts (A1332).
var Templates = map[string]bool{subjectTemplate: true, "ENT-1003": true}

// NewSubject inserts a fresh copy of the template at version 1 and gives its ID. An empty template is the default; one that is not on offer is an error.
func (s *Store) NewSubject(ctx context.Context, template string) (string, string, error) {
	if template == "" {
		template = subjectTemplate
	}
	if !Templates[template] {
		return "", "", ErrTemplate
	}
	var n int64
	if err := s.pool.QueryRow(ctx, `SELECT nextval('subject_seq')`).Scan(&n); err != nil {
		return "", "", err
	}
	id := fmt.Sprintf("NEW-%d", n)
	facts, err := json.Marshal(seedRecords()[template])
	if err != nil {
		return "", "", err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO records (record_id, facts, version) VALUES ($1, $2, 1)`, id, facts); err != nil {
		return "", "", err
	}
	return id, token(1), nil
}
