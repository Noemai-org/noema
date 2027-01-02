// Package pgstore implements the accounts service's store ports on PostgreSQL, through the accounts_* SECURITY DEFINER functions of migration 0241 and nothing else
// (ACC-01 slice 3; REQ-ACC-001, REQ-ACC-002, REQ-SEC-004; OD-P-402). The login it connects as is accounts_rw: it holds no privilege on any table, so a statement that is not one of those
// functions is refused by the database. One Store value implements every port the service needs.
package pgstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/accounts"
)

// Querier is the part of a pgx pool or connection the store uses.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Store is the accounts service's view of the database.
type Store struct{ db Querier }

// New returns a Store over a connection that logs in as accounts_rw.
func New(db Querier) (*Store, error) {
	if db == nil {
		return nil, errors.New("pgstore: a connection is required")
	}
	return &Store{db: db}, nil
}

func roles(in []string) []accounts.Role {
	out := make([]accounts.Role, len(in))
	for i, r := range in {
		out[i] = accounts.Role(r)
	}
	return out
}

func strs(in []accounts.Role) []string {
	out := make([]string, len(in))
	for i, r := range in {
		out[i] = string(r)
	}
	return out
}

const accountCols = `account_id, tenant_id, email, password_hash, roles, verified, second_factor_enrolled`

func (s *Store) account(ctx context.Context, q string, arg string) (accounts.Account, bool, error) {
	var a accounts.Account
	var rs []string
	err := s.db.QueryRow(ctx, q, arg).Scan(&a.ID, &a.WorkspaceID, &a.Email, &a.PasswordHash, &rs, &a.Verified, &a.SecondFactorEnrolled)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.Account{}, false, nil
	}
	if err != nil {
		return accounts.Account{}, false, fmt.Errorf("pgstore: account: %w", err)
	}
	a.Roles = roles(rs)
	return a, true, nil
}

// ByEmail finds the account an address belongs to, by its digest. The address is compared lower-cased.
func (s *Store) ByEmail(ctx context.Context, email string) (accounts.Account, bool, error) {
	return s.account(ctx, `SELECT `+accountCols+` FROM accounts_by_email($1)`, email)
}

// ByID finds an account by its ID.
func (s *Store) ByID(ctx context.Context, id string) (accounts.Account, bool, error) {
	return s.account(ctx, `SELECT `+accountCols+` FROM accounts_by_id($1)`, id)
}

// Create makes an account. An address already in use is a unique violation the caller turns into its one refusal.
func (s *Store) Create(ctx context.Context, a accounts.Account) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_create($1, $2, $3, $4, $5, $6)`, a.ID, a.WorkspaceID, a.Email, a.PasswordHash, strs(a.Roles), a.Verified); err != nil {
		return fmt.Errorf("pgstore: create: %w", err)
	}
	return nil
}

// ReplacePassword sets the hash, ends every session and clears the failures in one transaction (the function is one).
func (s *Store) ReplacePassword(ctx context.Context, accountID, hash string) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_replace_password($1, $2)`, accountID, hash); err != nil {
		return fmt.Errorf("pgstore: replace password: %w", err)
	}
	return nil
}

// Record notes one failed sign-in.
func (s *Store) Record(ctx context.Context, accountID, source string, at time.Time) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_failure_record($1, $2, $3)`, accountID, source, at); err != nil {
		return fmt.Errorf("pgstore: failure: %w", err)
	}
	return nil
}

// CountSince counts the failed sign-ins since a time.
func (s *Store) CountSince(ctx context.Context, accountID, source string, since time.Time) (int, error) {
	var n int
	if err := s.db.QueryRow(ctx, `SELECT accounts_failure_count_since($1, $2, $3)`, accountID, source, since).Scan(&n); err != nil {
		return 0, fmt.Errorf("pgstore: failures: %w", err)
	}
	return n, nil
}

// Clear forgets an account's failed sign-ins.
func (s *Store) Clear(ctx context.Context, accountID, source string) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_failure_clear($1, $2)`, accountID, source); err != nil {
		return fmt.Errorf("pgstore: clear: %w", err)
	}
	return nil
}

// Put stores a session. Only the token's hash is stored.
func (s *Store) Put(ctx context.Context, r accounts.SessionRecord) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_session_put($1, $2, $3, $4, $5, $6, $7)`,
		r.ID, r.AccountID, string(r.Origin), r.AuthTime, r.ExpiresAt, r.SecondFactor, r.TokenHash); err != nil {
		return fmt.Errorf("pgstore: session: %w", err)
	}
	return nil
}

func (s *Store) session(ctx context.Context, q, arg string) (accounts.SessionRecord, bool, error) {
	var r accounts.SessionRecord
	var rs []string
	var origin string
	err := s.db.QueryRow(ctx, q, arg).Scan(&r.ID, &r.AccountID, &r.WorkspaceID, &rs, &origin, &r.AuthTime, &r.ExpiresAt, &r.SecondFactor, &r.Revoked, &r.LastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.SessionRecord{}, false, nil
	}
	if err != nil {
		return accounts.SessionRecord{}, false, fmt.Errorf("pgstore: session: %w", err)
	}
	r.Roles, r.Origin = roles(rs), accounts.Origin(origin)
	return r, true, nil
}

// ByTokenHash finds a session by the hash of its token.
func (s *Store) ByTokenHash(ctx context.Context, tokenHash string) (accounts.SessionRecord, bool, error) {
	r, ok, err := s.session(ctx, `SELECT * FROM accounts_session_by_token($1)`, tokenHash)
	r.TokenHash = tokenHash
	return r, ok, err
}

// SessionByID finds a session by its ID.
func (s *Store) SessionByID(ctx context.Context, sessionID string) (accounts.SessionRecord, bool, error) {
	return s.session(ctx, `SELECT * FROM accounts_session_by_id($1)`, sessionID)
}

// RevokeAll ends every session of an account.
func (s *Store) RevokeAll(ctx context.Context, accountID string) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_session_revoke_all($1)`, accountID); err != nil {
		return fmt.Errorf("pgstore: revoke: %w", err)
	}
	return nil
}

// Spend marks a proof used. It is true for the first caller only: the table's primary key is the rule.
func (s *Store) Spend(ctx context.Context, proofID, workspaceID string, at time.Time) (bool, error) {
	var first bool
	if err := s.db.QueryRow(ctx, `SELECT accounts_proof_spend($1, $2, $3)`, proofID, workspaceID, at).Scan(&first); err != nil {
		return false, fmt.Errorf("pgstore: spend: %w", err)
	}
	return first, nil
}

// PutReset stores a recovery link's hash. An empty account ID stores a decoy.
func (s *Store) PutReset(ctx context.Context, r accounts.ResetRecord) error {
	var id *string
	if r.AccountID != "" {
		id = &r.AccountID
	}
	if _, err := s.db.Exec(ctx, `SELECT accounts_reset_put($1, $2, $3)`, r.TokenHash, id, r.ExpiresAt); err != nil {
		return fmt.Errorf("pgstore: reset: %w", err)
	}
	return nil
}

// TakeReset uses a recovery link up as it reads it. A decoy reads as an empty account.
func (s *Store) TakeReset(ctx context.Context, tokenHash string) (accounts.ResetRecord, bool, error) {
	var id *string
	var r accounts.ResetRecord
	err := s.db.QueryRow(ctx, `SELECT account_id, expires_at FROM accounts_reset_take($1)`, tokenHash).Scan(&id, &r.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.ResetRecord{}, false, nil
	}
	if err != nil {
		return accounts.ResetRecord{}, false, fmt.Errorf("pgstore: reset: %w", err)
	}
	r.TokenHash = tokenHash
	if id != nil {
		r.AccountID = *id
	}
	return r, true, nil
}

// Revoke ends one session.
func (s *Store) Revoke(ctx context.Context, sessionID string) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_session_revoke($1)`, sessionID); err != nil {
		return fmt.Errorf("pgstore: revoke: %w", err)
	}
	return nil
}

// PutInvite stores an invitation by the hash of its link.
func (s *Store) PutInvite(ctx context.Context, r accounts.InviteRecord) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_invite_put($1, $2, $3, $4, $5)`, r.TokenHash, r.WorkspaceID, r.Email, strs(r.Roles), r.ExpiresAt); err != nil {
		return fmt.Errorf("pgstore: invite: %w", err)
	}
	return nil
}

// TakeInvite uses an invitation up as it reads it.
func (s *Store) TakeInvite(ctx context.Context, tokenHash string) (accounts.InviteRecord, bool, error) {
	var r accounts.InviteRecord
	var rs []string
	err := s.db.QueryRow(ctx, `SELECT tenant_id, email, roles, expires_at FROM accounts_invite_take($1)`, tokenHash).Scan(&r.WorkspaceID, &r.Email, &rs, &r.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return accounts.InviteRecord{}, false, nil
	}
	if err != nil {
		return accounts.InviteRecord{}, false, fmt.Errorf("pgstore: invite: %w", err)
	}
	r.TokenHash, r.Roles = tokenHash, roles(rs)
	return r, true, nil
}

// Touch writes a session's last-seen time.
func (s *Store) Touch(ctx context.Context, sessionID string, at time.Time) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_session_touch($1, $2)`, sessionID, at); err != nil {
		return fmt.Errorf("pgstore: touch: %w", err)
	}
	return nil
}

// UpgradeHash replaces a password hash of an older cost, only if the stored one is still the one read. It ends no session.
func (s *Store) UpgradeHash(ctx context.Context, accountID, from, to string) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_upgrade_hash($1, $2, $3)`, accountID, from, to); err != nil {
		return fmt.Errorf("pgstore: upgrade hash: %w", err)
	}
	return nil
}

// Live lists an account's sessions that are not revoked and not past their lifetime.
func (s *Store) Live(ctx context.Context, accountID string, now time.Time) ([]accounts.SessionRecord, error) {
	rows, err := s.db.Query(ctx, `SELECT * FROM accounts_session_live($1, $2)`, accountID, now)
	if err != nil {
		return nil, fmt.Errorf("pgstore: live: %w", err)
	}
	defer rows.Close()
	var out []accounts.SessionRecord
	for rows.Next() {
		var r accounts.SessionRecord
		var rs []string
		var origin string
		if err := rows.Scan(&r.ID, &r.AccountID, &r.WorkspaceID, &rs, &origin, &r.AuthTime, &r.ExpiresAt, &r.SecondFactor, &r.Revoked, &r.LastSeen); err != nil {
			return nil, fmt.Errorf("pgstore: live: %w", err)
		}
		r.Roles, r.Origin = roles(rs), accounts.Origin(origin)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("pgstore: live: %w", err)
	}
	return out, nil
}

// PutSealed stores a staged second-factor secret (already sealed by the accounts service). It is false when the account already has one in force.
func (s *Store) PutSealed(ctx context.Context, accountID, sealed, keyID string, at time.Time) (bool, error) {
	var ok bool
	if err := s.db.QueryRow(ctx, `SELECT accounts_totp_stage($1, $2, $3, $4)`, accountID, sealed, keyID, at).Scan(&ok); err != nil {
		return false, fmt.Errorf("pgstore: totp stage: %w", err)
	}
	return ok, nil
}

// GetSealed reads the sealed secret of an account and whether it is in force.
func (s *Store) GetSealed(ctx context.Context, accountID string) (sealed string, confirmed, found bool, err error) {
	err = s.db.QueryRow(ctx, `SELECT sealed_secret, confirmed FROM accounts_totp_get($1)`, accountID).Scan(&sealed, &confirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, false, nil
	}
	if err != nil {
		return "", false, false, fmt.Errorf("pgstore: totp get: %w", err)
	}
	return sealed, confirmed, true, nil
}

// ConfirmSealed puts the staged secret in force and marks the account enrolled, in one transaction (the function is one).
func (s *Store) ConfirmSealed(ctx context.Context, accountID string) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_totp_confirm($1)`, accountID); err != nil {
		return fmt.Errorf("pgstore: totp confirm: %w", err)
	}
	return nil
}

// SpendCounter is true only for the first use of an account's counter: the primary key is the rule.
func (s *Store) SpendCounter(ctx context.Context, accountID string, counter uint64) (bool, error) {
	var first bool
	if err := s.db.QueryRow(ctx, `SELECT accounts_totp_spend($1, $2)`, accountID, int64(counter)).Scan(&first); err != nil {
		return false, fmt.Errorf("pgstore: totp spend: %w", err)
	}
	return first, nil
}

// Latest is the newest failure since a time and how many there are, for one account and one source.
func (s *Store) Latest(ctx context.Context, accountID, source string, since time.Time) (time.Time, int, error) {
	var last *time.Time
	var n int64
	if err := s.db.QueryRow(ctx, `SELECT last_at, n FROM accounts_failure_latest($1, $2, $3)`, accountID, source, since).Scan(&last, &n); err != nil {
		return time.Time{}, 0, fmt.Errorf("pgstore: failure latest: %w", err)
	}
	if last == nil {
		return time.Time{}, 0, nil
	}
	return *last, int(n), nil
}

// PutCode stores the hash of an emailed recovery code for an account, replacing the one before it.
func (s *Store) PutCode(ctx context.Context, accountID, codeHash string, expires time.Time) error {
	if _, err := s.db.Exec(ctx, `SELECT accounts_code_put($1, $2, $3)`, accountID, codeHash, expires); err != nil {
		return fmt.Errorf("pgstore: code put: %w", err)
	}
	return nil
}

// VerifyCode checks a code hash in one locked step: it counts the attempt, burns the code at the limit and uses a right code up.
func (s *Store) VerifyCode(ctx context.Context, accountID, codeHash string, now time.Time, maxAttempts int) (bool, error) {
	var ok bool
	if err := s.db.QueryRow(ctx, `SELECT accounts_code_verify($1, $2, $3, $4)`, accountID, codeHash, now, maxAttempts).Scan(&ok); err != nil {
		return false, fmt.Errorf("pgstore: code verify: %w", err)
	}
	return ok, nil
}

// SetRoles changes an account's roles, ends its sessions and writes the audit row, in one transaction. The database refuses it unless the actor is an administrator of the
// target's workspace and is not the target.
func (s *Store) SetRoles(ctx context.Context, actorID, accountID string, roles []accounts.Role, at time.Time) error {
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = string(r)
	}
	if _, err := s.db.Exec(ctx, `SELECT accounts_set_roles($1, $2, $3, $4)`, actorID, accountID, names, at); err != nil {
		return fmt.Errorf("pgstore: set roles: %w", err)
	}
	return nil
}
