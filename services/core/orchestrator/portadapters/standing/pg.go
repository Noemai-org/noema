package standing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pg reads the standing facts of a tenant through that tenant's own Trust login (migration 0117): whether a principal is suspended, the tenant's class and how many of its capabilities are in a write
// mode. A tenant with no login is an error, never a default. Every read is bounded by Timeout.
type Pg struct {
	logins  map[string]*pgxpool.Pool
	timeout time.Duration
}

var (
	_ Suspensions = (*Pg)(nil)
	_ TenantFacts = (*Pg)(nil)
)

// NewPg builds the reader. The logins and a positive timeout are required.
func NewPg(logins map[string]*pgxpool.Pool, timeout time.Duration) (*Pg, error) {
	if len(logins) == 0 || timeout <= 0 {
		return nil, ErrConfig
	}
	return &Pg{logins: logins, timeout: timeout}, nil
}

func (p *Pg) one(ctx context.Context, tenantID, query string, args []any, dest any) error {
	pool, ok := p.logins[tenantID]
	if !ok || pool == nil || tenantID == "" {
		return errors.New("standing: no Trust login for this tenant")
	}
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("standing: begin: %w", err)
	}
	defer func() {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), p.timeout)
		defer stop()
		_ = tx.Rollback(rb) // a read: nothing to keep
	}()
	if err := tx.QueryRow(ctx, query, args...).Scan(dest); err != nil {
		return fmt.Errorf("standing: read: %w", err)
	}
	return nil
}

// Suspended implements Suspensions.
func (p *Pg) Suspended(ctx context.Context, tenantID, principalID string) (bool, error) {
	if principalID == "" {
		return false, errors.New("standing: no principal")
	}
	var v bool
	if err := p.one(ctx, tenantID, `SELECT principal_suspended_of_login($1)`, []any{principalID}, &v); err != nil {
		return false, err
	}
	return v, nil
}

// ClassOf implements Classes.
func (p *Pg) ClassOf(ctx context.Context, tenantID string) (Class, error) {
	var c string
	if err := p.one(ctx, tenantID, `SELECT tenant_class_of_login()`, nil, &c); err != nil {
		return "", err
	}
	return Class(c), nil
}

// WriteModes implements TenantFacts.
func (p *Pg) WriteModes(ctx context.Context, tenantID string) (int, error) {
	var n int
	if err := p.one(ctx, tenantID, `SELECT capability_mode_write_modes_of_login()`, nil, &n); err != nil {
		return 0, err
	}
	return n, nil
}
