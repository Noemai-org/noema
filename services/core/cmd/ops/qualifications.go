package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig/sign"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// qualificationProvisioner signs and stores a connector qualification record (EXE-15; REQ-OPS-006, REQ-SEC-004; INV-12, INV-34; A1024, A1046). It is the one place a qualification record is signed:
// the ops process holds the signing ring, and the core's Execution holds only the verifying half. The record is first checked against the evidence it carries (connector.Check, with the injected
// clock), so a tier is never raised by a request. It is then sealed under the newest key and stored through the definer function connector_qualification_provision(bytea), as the tenant's own admin
// emitter login: the tenant is the login's, never an argument, and the database checks that each column is its member of the signed bytes. Nothing is signed or stored for a record that fails a check.
//
// It writes no Record event: the chain writer is still on record-event.v3 and refuses the v4 types that name a qualification (CONNECTOR_QUALIFIED). The table is insert-only and carries the
// record's own hash; the event is a follow-up of the chain's move to v4 (see status/EXE-15.md).
type qualificationProvisioner struct {
	Logins  controlplane.Logins
	Signer  *sign.Signer
	Clock   clock.Clock
	Timeout time.Duration
}

var _ opslistener.QualificationProvisioner = (*qualificationProvisioner)(nil)

// Postgres error classes the provisioner tells apart: a unique violation is a record already stored; a check violation is a record the table's own checks refuse (the columns are tied to the
// signed bytes). Any other error, a missing privilege included, is an internal failure and carries no detail to the caller.
const (
	pgUniqueViolation = "23505"
	pgCheckViolation  = "23514"
)

// Provision implements opslistener.QualificationProvisioner. An error carries no tenant, connector or record content (AGENT-13).
func (p *qualificationProvisioner) Provision(ctx context.Context, tenantID string, r contracts.ConnectorQualificationRecordV1, c controlplane.Caller) error {
	if p == nil || p.Logins == nil || p.Signer == nil || p.Clock == nil || p.Timeout <= 0 {
		return errors.New("ops: the qualification provisioner is not configured")
	}
	if c.Role != controlplane.RoleAdmin || c.PrincipalID == "" {
		return controlplane.ErrCaller
	}
	if err := connector.Check(&r, p.Clock.Now()); err != nil {
		return fmt.Errorf("%w: %w", opslistener.ErrQualificationRefused, err)
	}
	b, err := p.Logins.For(tenantID)
	if err != nil {
		return opslistener.ErrQualificationNoTenant
	}
	raw, err := p.Signer.Seal(r)
	if err != nil {
		return fmt.Errorf("ops: the record cannot be sealed: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ops: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT connector_qualification_provision($1)`, raw); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			switch pg.Code {
			case pgUniqueViolation:
				return opslistener.ErrQualificationExists
			case pgCheckViolation:
				return opslistener.ErrQualificationRefused
			}
		}
		return fmt.Errorf("ops: provision: %w", err)
	}
	return tx.Commit(ctx)
}
