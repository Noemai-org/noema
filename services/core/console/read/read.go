// Package read is the console's read side: what the page's shell shows, read through the tenant-isolated, read-only database role `console_read` (UI-08 slice 1; REQ-UI-003, REQ-SEC-004,
// INV-12; design note 4).
//
// The console's login is mapped to ONE tenant in the database (tenant_login, power console_read), and the database, not this package, decides which tenant a read is for: the functions take no
// tenant argument. Every connection is read-only (default_transaction_read_only is on and each read is a read-only transaction), and the login holds no privilege to write anything: the
// proof is the matrix in platform/db/console_read_test.go.
//
// May import: the standard library and the pgx driver.
//
// Must never: take a tenant from an argument or a request; write; call a function other than console_shell_t(); put a driver message in an error.
package read

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Shell is what every screen's chrome needs from the database.
type Shell struct {
	TenantID     string
	TenantName   string
	Synthetic    bool       // the tenant's class is SYNTHETIC; a tenant with no class row is REAL
	KillSwitchOn bool       // the stored tenant switch
	KillSince    *time.Time // when it was last turned on: nil until the Record's view of it is read (a later slice); a nil is never shown as a time
	ScopedBrakes int64      // scoped brakes engaged now
}

// Source is where the shell is read from. The database implements it; a test supplies another.
type Source interface {
	Shell(ctx context.Context) (Shell, error)
}

// DB reads the shell through a pool of the console login.
type DB struct {
	pool    *pgxpool.Pool
	timeout time.Duration
}

// ErrUnavailable is the one error of a read that did not give an answer. It holds no driver text.
var ErrUnavailable = errors.New("read: the database did not answer")

// NewPool opens the pool for a DSN. Every connection is read-only by setting, besides the login holding no privilege to write.
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("read: the database address is not valid")
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, ErrUnavailable
	}
	return pool, nil
}

// New wraps a pool. The timeout bounds every read.
func New(pool *pgxpool.Pool, timeout time.Duration) (*DB, error) {
	if pool == nil || timeout <= 0 {
		return nil, errors.New("read: a pool and a timeout are required")
	}
	return &DB{pool: pool, timeout: timeout}, nil
}

// Shell reads the shell of the login's own tenant.
func (d *DB) Shell(ctx context.Context) (Shell, error) {
	ctx, cancel := context.WithTimeout(ctx, d.timeout)
	defer cancel()
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return Shell{}, ErrUnavailable
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var s Shell
	var class string
	if err := tx.QueryRow(ctx, `SELECT o_tenant_id, o_name, o_class, o_kill_switch, o_scoped_brakes FROM console_shell_t()`).
		Scan(&s.TenantID, &s.TenantName, &class, &s.KillSwitchOn, &s.ScopedBrakes); err != nil {
		return Shell{}, ErrUnavailable
	}
	s.Synthetic = class == "SYNTHETIC"
	return s, nil
}
