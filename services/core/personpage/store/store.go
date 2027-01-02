// Package store is the person origin's store over PostgreSQL and the Record (PGE-02; REQ-PGE-003, REQ-AUD-001, REQ-SEC-004; INV-12; design v3.4 8.3A to 8.3C). It implements the ports of
// personpage/connect and personpage/pages with one login: the edge's own emitter login (core-edge), the one that appends CONNECTION_CHANGED. Every write of the final step, the invitation's
// use, the key's binding, the connection and the Record event, is one transaction of that login; the tables are reached only through the person_* functions of migration 0241, which take no
// tenant and use the login's own.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/personpage/connect"
	"github.com/Noemai-org/noema/services/core/personpage/connection"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// Store is one tenant's person-origin store. Pool is the edge login's pool and Tenant its tenant, used only to name the tenant in the Record event; the database uses the login's own.
// ConsentLifetime is a Founder value: zero refuses to keep a consent.
type Store struct {
	Pool            *pgxpool.Pool
	Appender        *chain.Appender
	Clock           clock.Clock
	Tenant          string
	ConsentLifetime time.Duration
}

var (
	refRe  = regexp.MustCompile(`^[a-z]{2,6}_[0-9A-Za-z_]{2,64}$`)
	whoRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	alnumR = regexp.MustCompile(`[^0-9A-Za-z]`)
)

func tx(ctx context.Context, p *pgxpool.Pool, f func(pgx.Tx) error) error {
	if _, ok := ctx.Deadline(); !ok {
		return errors.New("personstore: the context needs a deadline")
	}
	t, err := p.Begin(ctx)
	if err != nil {
		return err
	}
	defer t.Rollback(ctx) //nolint:errcheck // a commit makes it a no-op
	if err := f(t); err != nil {
		return err
	}
	return t.Commit(ctx)
}

// IssueInvitation stores an invitation by the digest of its handle. The handle itself is never stored, and Noema sends nothing: the enterprise carries it.
func (s *Store) IssueInvitation(ctx context.Context, ref, digest string, kind connect.InvitationKind, person string, expires time.Time) error {
	return tx(ctx, s.Pool, func(t pgx.Tx) error {
		_, err := t.Exec(ctx, `SELECT person_invitation_issue_t($1, $2, $3, $4, $5)`, ref, digest, string(kind), person, expires)
		return err
	})
}

// Invitation finds an invitation of this tenant by digest; another tenant's is not found.
func (s *Store) Invitation(ctx context.Context, digest string) (*connect.Invitation, error) {
	var i connect.Invitation
	var kind, state string
	var found bool
	err := tx(ctx, s.Pool, func(t pgx.Tx) error {
		rows, err := t.Query(ctx, `SELECT o_ref, o_kind, o_person, o_state, o_expires, o_consumed_by, o_mismatches FROM person_invitation_get_t($1)`, digest)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			found = true
			if err := rows.Scan(&i.Ref, &kind, &i.Person, &state, &i.ExpiresAt, &i.ConsumedBy, &i.Mismatches); err != nil {
				return err
			}
		}
		return rows.Err()
	})
	if err != nil || !found {
		return nil, err
	}
	i.Tenant, i.Kind, i.State, i.ExpiresAt = s.Tenant, connect.InvitationKind(kind), connect.InvitationState(state), i.ExpiresAt.UTC()
	return &i, nil
}

// CountMismatch counts one mismatch on an invitation and returns the new count.
func (s *Store) CountMismatch(ctx context.Context, digest string) (int, error) {
	var n int
	err := tx(ctx, s.Pool, func(t pgx.Tx) error {
		return t.QueryRow(ctx, `SELECT person_invitation_mismatch_t($1)`, digest).Scan(&n)
	})
	return n, err
}

// KeyOwner says who a key is bound to. A key bound in another tenant reads as bound with no person.
func (s *Store) KeyOwner(ctx context.Context, key string) (string, bool, error) {
	var found bool
	var person string
	err := tx(ctx, s.Pool, func(t pgx.Tx) error {
		return t.QueryRow(ctx, `SELECT o_found, o_person FROM person_key_owner_t($1)`, key).Scan(&found, &person)
	})
	return person, found, err
}

func digestOf(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Put keeps a consent for the page and returns the token that names it. Only the token's digest is stored.
func (s *Store) Put(ctx context.Context, c connect.Consent) (string, error) {
	if s.ConsentLifetime <= 0 {
		return "", errors.New("personstore: the consent lifetime is a Founder value and is not set")
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(raw)
	body, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	err = tx(ctx, s.Pool, func(t pgx.Tx) error {
		_, err := t.Exec(ctx, `SELECT person_pending_put_t($1, $2, $3::jsonb, $4)`, digestOf(tok), c.Subject, string(body), s.Clock.Now().Add(s.ConsentLifetime))
		return err
	})
	return tok, err
}

// Take returns a consent once, inside its lifetime, and only for the tenant that kept it.
func (s *Store) Take(ctx context.Context, token string) (connect.Consent, bool, error) {
	var c connect.Consent
	var found bool
	var subject string
	var body []byte
	err := tx(ctx, s.Pool, func(t pgx.Tx) error {
		return t.QueryRow(ctx, `SELECT o_found, o_subject, o_consent FROM person_pending_take_t($1, $2)`, digestOf(token), s.Clock.Now()).Scan(&found, &subject, &body)
	})
	if err != nil || !found {
		return c, false, err
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return connect.Consent{}, false, err
	}
	return c, true, nil
}

// stored maps a flow's connection name to the Record's reference form.
func recordRef(ref string) string {
	if i := strings.LastIndex(ref, ":"); i >= 0 {
		ref = ref[i+1:]
	}
	if refRe.MatchString(ref) {
		return ref
	}
	// The Record refuses a run of more than four digits in any string (INV-23 payload guard), and a digest of a binding is hex. Each digit is written as a letter (0 to 9 as g to p), which
	// keeps the mapping one to one for hex and the reference readable as a reference.
	return "cnx_" + strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return 'g' + (r - '0')
		}
		return r
	}, alnumR.ReplaceAllString(ref, ""))
}

var kindOf = map[string]string{
	"CONNECTION_COMPLETED": "CONNECTION_COMPLETED", "CONNECTION_CREATED": "CONNECTION_COMPLETED", "CONNECTION_FAILED": "CONNECTION_FAILED", "SECURITY_ALERT": "CONNECTION_FAILED",
	"CONNECTION_DISCONNECTED": "CONNECTION_REVOKED", "CONNECTION_STOPPED": "CONNECTION_REVOKED", "CONNECTION_KEY_BROKEN": "CONNECTION_KEY_CHANGED", "CONNECTION_KEY_ROTATED": "CONNECTION_KEY_CHANGED",
	"CONNECTION_PAUSED": "CONNECTION_CONSENTED", "CONNECTION_RESUMED": "CONNECTION_CONSENTED", "CONNECTION_ALWAYS_ASK": "CONNECTION_CONSENTED", "CONNECTION_NARROWED": "CONNECTION_CONSENTED",
	"CONNECTION_EXPIRY_SET": "CONNECTION_CONSENTED", "CONNECTION_OFFER_ACCEPTED": "CONNECTION_CONSENTED",
}

// recordEvent turns the flow's event into the Record event at record-event.v4 minor 4.20. The invitation is named by its reference, never by its digest.
func (s *Store) recordEvent(ctx context.Context, t pgx.Tx, ev connect.Event) (chain.Event, error) {
	kind, ok := kindOf[ev.Name]
	if !ok {
		return chain.Event{}, fmt.Errorf("personstore: no Record kind for %q", ev.Name)
	}
	p := map[string]any{"event": kind, "before": ev.Before, "after": ev.After}
	reason := string(ev.Reason)
	if ev.Name == "SECURITY_ALERT" {
		reason = "wrong_person"
	}
	if reason != "" {
		p["failure_reason"] = reason
	}
	object := ""
	if ev.Connection != "" {
		object = recordRef(ev.Connection)
		p["connection_ref"] = object
	}
	if ev.Invitation != "" {
		var ref string
		if err := t.QueryRow(ctx, `SELECT COALESCE((SELECT o_ref FROM person_invitation_get_t($1)), '')`, ev.Invitation).Scan(&ref); err != nil {
			return chain.Event{}, err
		}
		if refRe.MatchString(ref) {
			p["invitation_ref"] = ref
			if object == "" {
				object = ref
			}
		}
	}
	if object == "" {
		object = "cnx_none"
	}
	sum := sha256.Sum256([]byte(s.Tenant + "|" + object + "|" + ev.Name + "|" + ev.At.Format(time.RFC3339Nano)))
	actor := "core-edge"
	if whoRe.MatchString(ev.Who) {
		actor = chain.StoredKind(chain.KindEndUser) + ":" + ev.Who
	}
	return chain.Event{TenantID: s.Tenant, CorrelationID: "corr_" + hex.EncodeToString(sum[:])[:24], WrittenBy: "core-edge", Actor: actor, EventType: "CONNECTION_CHANGED", ObjectRef: object,
		SchemaVersion: "4.20", Payload: p}, nil
}

func (s *Store) append(ctx context.Context, t pgx.Tx, ev connect.Event) error {
	ce, err := s.recordEvent(ctx, t, ev)
	if err != nil {
		return err
	}
	_, err = s.Appender.Append(ctx, t, ce)
	return err
}

// Append records an event that is not part of a connection (a failure, an alert).
func (s *Store) Append(ctx context.Context, ev connect.Event) error {
	return tx(ctx, s.Pool, func(t pgx.Tx) error { return s.append(ctx, t, ev) })
}

func refused(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23514")
}

func grantsJSON(c connection.Connection) (grants, excludes []byte, err error) {
	if grants, err = json.Marshal(c.Grants); err != nil {
		return nil, nil, err
	}
	ex := c.ExcludeRefs
	if ex == nil {
		ex = []string{}
	}
	excludes, err = json.Marshal(ex)
	return grants, excludes, err
}

// Commit is the flow's one atomic final step. The Record event is appended first in the transaction and the store then takes the invitation's use, the key and the connection; if either fails
// the transaction is rolled back and neither exists. A refusal of the store (an invitation that cannot be used, a key already bound) is connect.ErrRefused.
func (s *Store) Commit(ctx context.Context, ev connect.Event, c connection.Connection, invitationDigest, key string) error {
	grants, excludes, err := grantsJSON(c)
	if err != nil {
		return err
	}
	err = tx(ctx, s.Pool, func(t pgx.Tx) error {
		if err := s.append(ctx, t, ev); err != nil {
			return err
		}
		_, err := t.Exec(ctx, `SELECT person_connection_commit_t($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8, $9, $10, $11)`,
			c.Ref, c.Person, string(c.State), c.AlwaysAsk, c.Version, string(grants), string(excludes), c.ExpiresAt, key, invitationDigest, s.Clock.Now())
		return err
	})
	if refused(err) {
		return errors.Join(connect.ErrRefused, err)
	}
	return err
}

// ConnectionsOf lists a person's connections in this tenant.
func (s *Store) ConnectionsOf(ctx context.Context, person string) ([]connection.Connection, error) {
	var out []connection.Connection
	err := tx(ctx, s.Pool, func(t pgx.Tx) error {
		rows, err := t.Query(ctx, `SELECT o_ref, o_state, o_always_ask, o_version, o_grants, o_excludes, o_expires FROM person_connections_of_t($1)`, person)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c := connection.Connection{Person: person}
			var state string
			var grants, excludes []byte
			if err := rows.Scan(&c.Ref, &state, &c.AlwaysAsk, &c.Version, &grants, &excludes, &c.ExpiresAt); err != nil {
				return err
			}
			c.State = connection.State(state)
			if err := json.Unmarshal(grants, &c.Grants); err != nil {
				return err
			}
			if err := json.Unmarshal(excludes, &c.ExcludeRefs); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// Save stores a changed connection only if it is still at the version the caller read, and records the change with it. It reports false, and records nothing, when the version moved.
func (s *Store) Save(ctx context.Context, ev connect.Event, c connection.Connection, expected int) (bool, error) {
	grants, excludes, err := grantsJSON(c)
	if err != nil {
		return false, err
	}
	saved := false
	err = tx(ctx, s.Pool, func(t pgx.Tx) error {
		if err := t.QueryRow(ctx, `SELECT person_connection_save_t($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7)`, c.Ref, expected, string(c.State), c.AlwaysAsk, string(grants), string(excludes), c.ExpiresAt).Scan(&saved); err != nil {
			return err
		}
		if !saved {
			return nil
		}
		return s.append(ctx, t, ev)
	})
	return saved, err
}

// AllConnections lists every connection of this tenant, for the operator's list (8.3D). It is the operator session's to read: the pages call it only for that session.
func (s *Store) AllConnections(ctx context.Context) ([]connection.Connection, error) {
	var out []connection.Connection
	err := tx(ctx, s.Pool, func(t pgx.Tx) error {
		rows, err := t.Query(ctx, `SELECT o_ref, o_person, o_state, o_always_ask, o_version, o_grants, o_excludes, o_expires FROM person_connections_all_t()`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c connection.Connection
			var state string
			var grants, excludes []byte
			if err := rows.Scan(&c.Ref, &c.Person, &state, &c.AlwaysAsk, &c.Version, &grants, &excludes, &c.ExpiresAt); err != nil {
				return err
			}
			c.State = connection.State(state)
			if err := json.Unmarshal(grants, &c.Grants); err != nil {
				return err
			}
			if err := json.Unmarshal(excludes, &c.ExcludeRefs); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}
