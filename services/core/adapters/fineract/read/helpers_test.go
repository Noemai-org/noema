package read

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/finread"
)

// ENV-26: the helpers the tests of this package share. SYNTHETIC identifiers.
var scope = finread.Scope{TenantID: "ten_aa", PrincipalID: "prn_0001"}

func deadline(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func failure(err error) finread.ReadFailure {
	var re *finread.ReadError
	if errors.As(err, &re) {
		return re.Failure
	}
	return ""
}
