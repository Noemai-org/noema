package store

// A1340: records the bench loads for one case. Each is a new record at version 1 in the shape the seed records have; a record that exists is never replaced (the database keeps no delete and effects
// refer to records). SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// ErrExists is returned when a loaded record's id is already a record.
var ErrExists = errors.New("store: a record with that id exists")

// ErrRecord is returned for a loaded record that is not of the seed records' shape.
var ErrRecord = errors.New("store: not a record of the seed shape")

var loadIDRe = regexp.MustCompile(`^(LD-|TX)[A-Za-z0-9]{1,32}$`)

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// ValidLoadedRecord checks one record against the shape of the seed records: a DEBIT (status FAILED or SETTLED, a whole positive amount, a currency, what has been corrected) or a CHARGE (matched,
// delivered, amount, currency), a label that says SYNTHETIC, and no other member.
func ValidLoadedRecord(id string, facts map[string]any) bool {
	if !loadIDRe.MatchString(id) {
		return false
	}
	var allowed []string
	switch facts["kind"] {
	case "DEBIT":
		allowed = []string{"kind", "status", "amount_minor", "currency", "corrected_minor", "label"}
		if s, _ := facts["status"].(string); s != "FAILED" && s != "SETTLED" {
			return false
		}
		if c, ok := toInt(facts["corrected_minor"]); !ok || c < 0 {
			return false
		}
	case "CHARGE":
		allowed = []string{"kind", "matched", "delivered", "amount_minor", "currency", "label"}
		if _, ok := facts["matched"].(bool); !ok {
			return false
		}
		if _, ok := facts["delivered"].(bool); !ok {
			return false
		}
	default:
		return false
	}
	if len(facts) != len(allowed) {
		return false
	}
	for _, k := range allowed {
		if _, ok := facts[k]; !ok {
			return false
		}
	}
	if a, ok := toInt(facts["amount_minor"]); !ok || a < 1 {
		return false
	}
	if c, _ := facts["currency"].(string); !currencyRe.MatchString(c) {
		return false
	}
	l, _ := facts["label"].(string)
	return strings.HasPrefix(l, "SYNTHETIC")
}

// LoadRecords inserts the records, all or none. A record whose id exists is ErrExists and nothing is inserted.
func (s *Store) LoadRecords(ctx context.Context, records map[string]map[string]any) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // a rollback after commit is a no-op
	for id, facts := range records {
		if !ValidLoadedRecord(id, facts) {
			return ErrRecord
		}
		b, err := json.Marshal(facts)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO records (record_id, facts, version) VALUES ($1, $2, 1) ON CONFLICT DO NOTHING`, id, b)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrExists
		}
	}
	return tx.Commit(ctx)
}
