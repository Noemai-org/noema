package main

// A2240 (REQ-AUD-007, REQ-SEC-004; OD-06): the verification result is written by a login of its own. The verification login (record_verify) reads; the result writer (record_verify_result)
// holds INSERT on record_verification_result and nothing else. This file opens the writer's connection and checks both logins' limits, so a login that could do more than its part is refused
// before anything is verified or stored. A connection string is a credential: it is read, used and never printed.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/verify"
)

// errUnrestrictedWriter is the refusal of a login that is not the result writer's login.
var errUnrestrictedWriter = errors.New("record-anchor: the login is not the restricted result writer login")

// errVerifierCanWrite is the refusal of a verification login that can write a result: a reader that can forge a result is not the restricted login.
var errVerifierCanWrite = errors.New("record-anchor: the verification login can write a verification result")

// verifierCannotWriteResults refuses a verification login that is a member of the writer's role or holds a write privilege on the result table, however it came by it.
func verifierCannotWriteResults(ctx context.Context, pool *pgxpool.Pool) error {
	var can bool
	err := pool.QueryRow(ctx, `SELECT pg_has_role(current_user, 'record_verify_result', 'MEMBER')
		OR has_table_privilege(current_user, 'record_verification_result', 'INSERT,UPDATE,DELETE,TRUNCATE')
		OR has_any_column_privilege(current_user, 'record_verification_result', 'INSERT,UPDATE')`).Scan(&can)
	if err != nil {
		return fmt.Errorf("record-anchor: read the login's privileges on the result table: %w", err)
	}
	if can {
		return errVerifierCanWrite
	}
	return nil
}

// preflightWriter refuses any login but the result writer's: not a superuser, a member of record_verify_result and of record_verify, INSERT on the result table, and no other privilege on it or on
// the Record tables or the tenant list. A run as the administrator, as the verifier or as a power's login would pass and prove nothing about the roles.
func preflightWriter(ctx context.Context, pool *pgxpool.Pool) error {
	var super, member, reads, insert, more bool
	err := pool.QueryRow(ctx, `SELECT r.rolsuper, pg_has_role(current_user, 'record_verify_result', 'MEMBER'), pg_has_role(current_user, 'record_verify', 'MEMBER'),
		has_table_privilege(current_user, 'record_verification_result', 'INSERT'),
		has_table_privilege(current_user, 'record_verification_result', 'SELECT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
		OR has_any_column_privilege(current_user, 'record_verification_result', 'SELECT,UPDATE,REFERENCES')
		OR has_table_privilege(current_user, 'record_event', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
		OR has_any_column_privilege(current_user, 'record_event', 'SELECT,INSERT,UPDATE,REFERENCES')
		OR has_table_privilege(current_user, 'record_chain_head', 'SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
		OR has_any_column_privilege(current_user, 'record_chain_head', 'SELECT,INSERT,UPDATE,REFERENCES')
		OR has_any_column_privilege(current_user, 'tenant', 'SELECT,INSERT,UPDATE,REFERENCES')
		FROM pg_roles r WHERE r.rolname = current_user`).Scan(&super, &member, &reads, &insert, &more)
	if err != nil {
		return fmt.Errorf("record-anchor: read the login's privileges: %w", err)
	}
	if super || !member || reads || !insert || more {
		return errUnrestrictedWriter
	}
	return nil
}

// openResultWriter connects as the result writer, checks the login and returns the store the verifier writes its results through.
func openResultWriter(ctx context.Context, dsn string) (verify.ResultStore, func(), error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, nil, errors.New("record-anchor: the result writer's connection string is not valid")
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, errors.New("record-anchor: the result writer's connection could not be set up")
	}
	if err := preflightWriter(ctx, pool); err != nil {
		pool.Close()
		return nil, nil, err
	}
	return verify.PGResultStore{DB: pool}, pool.Close, nil
}
