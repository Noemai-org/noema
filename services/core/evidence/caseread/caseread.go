// Package caseread is Outcome's read-only view of the case system: it implements verifier.TargetReader over the case adapter's find, and builds that view from the two case settings
// (A1047; REQ-VER-001, REQ-EXE-003; INV-04, INV-14, AGENT-13, AGENT-16). It lives under evidence because the case adapter is one that only execution and evidence may import (A949):
// the verifier itself never imports it. It has no write method and no retry; the verifier's budget decides what is read again.
package caseread

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// The settings are the case Site's (A1047): the same two, no default.
const (
	EnvURL           = "NOEMA_CASE_URL"
	EnvReadTokenFile = "NOEMA_CASE_READ_TOKEN_FILE"
)

// Reader implements verifier.TargetReader over the case adapter. Of the adapter it uses only the find: it holds no way to write and none to read one case. It is the connector's adapter, so it is
// where a case becomes a generic target record and the owner queue becomes an attribute (OUT-07, A7).
type Reader struct {
	Cases adapters.Case
}

var _ verifier.TargetReader = Reader{}

// FindRecords passes the query as asked, with no page size of its own (the adapter's default stands; AGENT-16), and returns the page with its items, its cursor and its completeness marker. A failed read is a
// *verifier.ReadError of one of its three kinds, never an empty complete page (INV-19): an unavailable target is UNAVAILABLE, a body that cannot be read is MALFORMED, and a query or a credential the target
// refuses is REFUSED. Anything that is not an adapter read failure (a cancelled context, a reset) is UNAVAILABLE.
func (r Reader) FindRecords(ctx context.Context, q verifier.TargetQuery) (verifier.TargetPage, error) {
	if r.Cases == nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: verifier.ReadRefused}
	}
	page, err := r.Cases.FindCases(ctx, adapters.CaseQuery{TenantID: q.TenantID, IdempotencyKey: q.IdempotencyKey, PrincipalID: q.PrincipalID, TransactionRef: q.SubjectRef, Cursor: q.Cursor})
	if err != nil {
		return verifier.TargetPage{}, &verifier.ReadError{Kind: kindOf(err)}
	}
	out := verifier.TargetPage{Complete: page.Complete, NextCursor: page.NextCursor, Items: make([]verifier.TargetRecord, 0, len(page.Items))}
	for _, c := range page.Items {
		if q.IdempotencyKey != "" && q.IdempotencyKey != roleKey(c, q) {
			continue // found through the key of the other role (a create key asked as a route key, or the reverse): not this write's record (A1317)
		}
		rec := verifier.TargetRecord{ID: c.CaseID, TenantID: c.TenantID, PrincipalID: c.PrincipalID, IdempotencyKey: keyOf(c, q), SubjectRef: c.TransactionRef,
			Status: c.Status, CreatedByIntent: c.CreatedByIntent, Epoch: c.Epoch}
		if c.OwnerQueue != "" {
			rec.Attributes = map[string]string{"owner_queue": c.OwnerQueue}
		}
		out.Items = append(out.Items, rec)
	}
	return out, nil
}

// roleKey is the key of the case that the read is about: the key of its latest route for a follow-up read, the key it was created under for any other (A1317).
func roleKey(c adapters.CaseRecord, q verifier.TargetQuery) string {
	if q.FollowUp {
		return c.RouteIdempotencyKey
	}
	return c.IdempotencyKey
}

// keyOf is the key a case record is read under. A case holds two keys, the one it was created under and the one of its latest route (A1316). The key of the role the read is about (roleKey)
// is the only one that can be the asked key or the hint: a read by key holds the record under the asked key; a read by subject carries the receipt's key as a hint (never a filter), and the
// record holds it only when it equals the role's key of the case exactly. Otherwise the record holds the case's own create key and the hint is never echoed (A1317).
func keyOf(c adapters.CaseRecord, q verifier.TargetQuery) string {
	for _, k := range []string{q.IdempotencyKey, q.KeyHint} {
		if k != "" && k == roleKey(c, q) {
			return k
		}
	}
	return c.IdempotencyKey
}

func kindOf(err error) verifier.ReadKind {
	var re *adapters.ReadError
	if !errors.As(err, &re) {
		return verifier.ReadUnavailable
	}
	switch re.Failure {
	case adapters.ReadMalformed:
		return verifier.ReadMalformed
	case adapters.ReadNotFound, adapters.ReadInvalid, adapters.ReadUnauthorized:
		return verifier.ReadRefused
	}
	return verifier.ReadUnavailable
}

// Build builds the reader from the two case settings. With none of them it returns no reader, no gap names and no error (the composition names its own gap). With one it returns the name of the
// missing one. A setting that cannot be applied is an error that names the settings and quotes no URL, path or token (AGENT-13). Nothing is dialled here.
func Build(getenv func(string) string) (verifier.TargetReader, []string, error) {
	url, token := getenv(EnvURL), getenv(EnvReadTokenFile)
	switch {
	case url == "" && token == "":
		return nil, nil, nil
	case url == "":
		return nil, []string{EnvURL}, nil
	case token == "":
		return nil, []string{EnvReadTokenFile}, nil
	}
	c, err := synthetic_tushe.NewCaseClient(url, token, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("caseread: the case settings cannot be applied (%s, %s)", EnvURL, EnvReadTokenFile)
	}
	return Reader{Cases: c}, nil, nil
}

// Client builds the case adapter's client from the same two case settings, for the Evidence stage's case lists (A1250, A1252): it is made from the read token only, and the execution credential is
// never read here. With none of the settings it returns no client, no gap names and no error; with one it returns the name of the missing one. Nothing is dialled here.
func Client(getenv func(string) string) (*synthetic_tushe.CaseClient, []string, error) {
	url, token := getenv(EnvURL), getenv(EnvReadTokenFile)
	switch {
	case url == "" && token == "":
		return nil, nil, nil
	case url == "":
		return nil, []string{EnvURL}, nil
	case token == "":
		return nil, []string{EnvReadTokenFile}, nil
	}
	c, err := synthetic_tushe.NewCaseClient(url, token, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("caseread: the case settings cannot be applied (%s, %s)", EnvURL, EnvReadTokenFile)
	}
	return c, nil, nil
}

// Lists is the case adapter's read side as the Evidence adapter takes it: the case find and the record finds. The client Client builds satisfies it (A1250).
type Lists interface {
	adapters.Case
	adapters.CaseRecords
}
