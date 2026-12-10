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
	EnvURL              = "NOEMA_CASE_URL"
	EnvRuntimeTokenFile = "NOEMA_CASE_RUNTIME_TOKEN_FILE"
)

// Entity is the evidence entity this reader serves, as a pack's evidence descriptors name it: the verifier is given it as its target entity and refuses a pack whose scope has no such entity.
// The core names no entity; the reader of a target does (INV-14, A1085).
const Entity = "case"

// Reader implements verifier.TargetReader over the case adapter. Of the adapter it uses only the find: it holds no way to write and none to read one case.
type Reader struct {
	Cases adapters.Case
}

var _ verifier.TargetReader = Reader{}

// FindRecords passes the query as asked, with no page size of its own (the adapter's default stands; AGENT-16), and returns the page with its items, its cursor and its completeness marker. A failed read is a
// *verifier.ReadError of one of its three kinds, never an empty complete page (INV-19): an unavailable target is UNAVAILABLE, a body that cannot be read is MALFORMED, and a query or a credential the target
// refuses is REFUSED. Anything that is not an adapter read failure (a cancelled context, a reset) is UNAVAILABLE. The case's own fields become the generic record's: the transaction reference is the subject
// and the owner queue is an attribute named as the pack names it (OUT-07, A7).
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
		out.Items = append(out.Items, verifier.TargetRecord{ID: c.CaseID, TenantID: c.TenantID, PrincipalID: c.PrincipalID, IdempotencyKey: c.IdempotencyKey, SubjectRef: c.TransactionRef,
			Status: c.Status, CreatedByIntent: c.CreatedByIntent, Epoch: c.Epoch, Attributes: map[string]string{"owner_queue": c.OwnerQueue}})
	}
	return out, nil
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
	url, token := getenv(EnvURL), getenv(EnvRuntimeTokenFile)
	switch {
	case url == "" && token == "":
		return nil, nil, nil
	case url == "":
		return nil, []string{EnvURL}, nil
	case token == "":
		return nil, []string{EnvRuntimeTokenFile}, nil
	}
	c, err := synthetic_tushe.NewCaseClient(url, token, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("caseread: the case settings cannot be applied (%s, %s)", EnvURL, EnvRuntimeTokenFile)
	}
	return Reader{Cases: c}, nil, nil
}
