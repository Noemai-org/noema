package main

import (
	"context"

	execrecovery "github.com/Noemai-org/noema/services/core/execution/recovery"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

type recordRowsOf chainReader

func (f recordRowsOf) Rows(context.Context, string) ([]chain.Row, error) { return nil, nil }

type recoveryHandlerIn struct {
	Records reconstruct.TenantDBs
	Trust   execrecovery.Trust
	Alerts  execrecovery.Alerts
}

func recoveryHandlerOver(recoveryHandlerIn) (execrecovery.Handler, []string) {
	return execrecovery.Handler{}, nil
}
