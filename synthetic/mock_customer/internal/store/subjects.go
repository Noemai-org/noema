package store

// A994: fresh subjects for the qualification harness. Each is a copy of one seed record that the commands accept. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"fmt"
)

// SubjectKind is the <vertical>.<kind> of this target's subject refs.
const SubjectKind = "acct.customer"

const subjectTemplate = "CUS-2001"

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

// SetPendingContact is the outside writer of the pending contact (A1363): it replaces the contact the customer asked for and, when verified is true, records the enterprise's verification of
// the new value. The version moves, as any outside change does. A hold on the record does not stop it: the bench's own control. found is false for a subject that does not exist.
func (s *Store) SetPendingContact(ctx context.Context, subject, channel, value string, verified bool) (found bool, err error) {
	if channel != "email" && channel != "phone" || value == "" {
		return false, nil
	}
	patch := map[string]any{"pending_channel": channel, "pending_value": value}
	if verified {
		patch["verified_"+channel] = value
	}
	raw, err := json.Marshal(patch)
	if err != nil {
		return false, err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE records SET facts = facts || $2::jsonb, version = version + 1 WHERE record_id = $1`, subject, raw)
	return err == nil && tag.RowsAffected() == 1, err
}
