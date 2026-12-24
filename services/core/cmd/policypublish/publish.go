package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/policystore"
)

// publish.go is the one publication. The database decides what is allowed: policy_publish_t admits the tenant's admin emitter login only (migration 0078, SEC-04, A1963) and the guard refuses
// a version that is not higher than the active one (migration 0015). This file adds the two answers a seed script needs on top of that: "already published" for the version that is active,
// and a clear refusal for a login that is not the tenant's admin login. It compares no version itself: it only asks whether the active version is the one it tried, and then whether the
// publication holds the hash of the document it tried (migration 0035): the same document is "already published", a different one is errDocumentChanged.

const (
	resultPublished = "published"
	resultAlready   = "already_published"
)

// errDocumentChanged marks the active version offered again with a different policy document: the stored hash is not the hash of the document offered.
var errDocumentChanged = errors.New("policypublish: a different document is published under this version")

// errDocumentUnknown marks the active version offered again when its publication holds no document hash (it was made before hashes were kept, migration 0035). There is nothing to compare
// the document with, so the command neither says "already published" nor writes: the safe reading is that the operator publishes a new version.
var errDocumentUnknown = errors.New("policypublish: the published version has no document hash")

// errNotOperatorLogin marks a login that is not the admin login of the tenant, whether the tenant exists or not: one answer for both, so the command does not tell a login which
// tenants exist.
var errNotOperatorLogin = errors.New("policypublish: the login is not the admin login of this tenant")

// publish records the version and its POLICY_PUBLISHED event in one transaction and returns resultPublished. A version that is not higher than the active one is refused by the
// database. When it is the active version itself the answer is resultAlready and nothing was written: the refused insert is rolled back with the transaction, so no event exists
// for it. Any other refusal is policystore.ErrNotNewer. The active version is read after the refusal, on a fresh read, so that another run that published the same version a
// moment before also gets "already published" and not a refusal.
func publish(ctx context.Context, conn *pgx.Conn, store *policystore.Store, r policystore.Request) (string, error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("policypublish: begin: %w", err)
	}
	if err := store.Publish(ctx, tx, r); err != nil {
		rollback(ctx, tx)
		if errors.Is(err, policystore.ErrNotOperator) {
			return "", errNotOperatorLogin
		}
		if !errors.Is(err, policystore.ErrNotNewer) {
			return "", err
		}
		active, rerr := policystore.ActiveForOperator(ctx, conn, r.PolicyID)
		if rerr != nil {
			return "", rerr
		}
		if active.Policy != r.PolicyID+"@"+r.Version {
			return "", err
		}
		return storedDocumentVerdict(active, r)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("policypublish: commit: %w", err)
	}
	return resultPublished, nil
}

// storedDocumentVerdict is asked when the version offered is the active one: it is "already published" only when the publication holds the hash of the document offered. A different hash is
// errDocumentChanged; no hash (a publication made before hashes were kept) is errDocumentUnknown.
func storedDocumentVerdict(active policystore.Offered, r policystore.Request) (string, error) {
	switch active.DocumentHash {
	case "":
		return "", errDocumentUnknown
	case r.DocumentHash:
		return resultAlready, nil
	}
	return "", errDocumentChanged
}

// rollback ends a transaction that is not kept. Its own error is not returned: the connection is closed at the end of the run, which ends the transaction in any case, and the
// caller already has the error that matters.
func rollback(ctx context.Context, tx pgx.Tx) { _ = tx.Rollback(ctx) }
