package store

// A994: fresh subjects for the qualification harness. Each is a copy of one seed record that the commands accept. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"fmt"
)

// SubjectKind is the <vertical>.<kind> of this target's subject refs.
const SubjectKind = "fin.transaction"

const subjectTemplate = "ENT-1001"

// NewSubject inserts a fresh record at version 1 and gives its ID.
func (s *Store) NewSubject(ctx context.Context) (string, string, error) {
	var n int64
	if err := s.pool.QueryRow(ctx, `SELECT nextval('subject_seq')`).Scan(&n); err != nil {
		return "", "", err
	}
	id := fmt.Sprintf("NEW-%d", n)
	facts, err := json.Marshal(seedRecords()[subjectTemplate])
	if err != nil {
		return "", "", err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO records (record_id, facts, version) VALUES ($1, $2, 1)`, id, facts); err != nil {
		return "", "", err
	}
	return id, token(1), nil
}
