package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	handoffsettings "github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/modes/modestore"
)

// errChoices is the one error of a handoffs file that cannot be used. It names nothing of the file (AGENT-13).
var errChoices = errors.New("modeinit: the handoffs file is not a list of handoff-setting-change-request.v1")

// parseChoices reads the handoffs file: ONE JSON array of handoff-setting-change-request.v1, each through the settings store's own parser. Each is a first choice, so its expected_version is 0, and a
// capability (or the tenant's default, the empty one) is named once.
func parseChoices(raw []byte) ([]contracts.HandoffSettingChangeRequestV1, error) {
	if len(raw) > maxSeedBytes {
		return nil, errChoices
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	var items []json.RawMessage
	if err := dec.Decode(&items); err != nil || items == nil {
		return nil, errChoices
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errChoices
	}
	var out []contracts.HandoffSettingChangeRequestV1
	seen := map[string]bool{}
	for _, item := range items {
		req, err := handoffsettings.Parse(item)
		if err != nil || req.ExpectedVersion != 0 || seen[string(req.CapabilityId)] {
			return nil, errChoices
		}
		seen[string(req.CapabilityId)] = true
		out = append(out, req)
	}
	return out, nil
}

// choose makes each choice that is not there yet, each with its Record event in a transaction of its own.
func choose(ctx context.Context, st *modestore.Store, op modes.Operator, corr string, choices []contracts.HandoffSettingChangeRequestV1) error {
	b, err := st.Logins.For(op.TenantID)
	if err != nil {
		return fmt.Errorf("modeinit: no admin login for the tenant: %w", err)
	}
	for _, c := range choices {
		if err := chooseOne(ctx, b, st, op, corr, c); err != nil {
			return err
		}
	}
	return nil
}

func chooseOne(ctx context.Context, b modestore.Beginner, st *modestore.Store, op modes.Operator, corr string, c contracts.HandoffSettingChangeRequestV1) error {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	tx, err := b.Begin(ctx)
	if err != nil {
		return fmt.Errorf("modeinit: begin: %w", err)
	}
	defer func() { // after a commit it does nothing
		undo, stop := context.WithTimeout(context.WithoutCancel(ctx), opTimeout)
		defer stop()
		_ = tx.Rollback(undo)
	}()
	store := &handoffsettings.Store{Appender: st.Appender}
	if _, err := store.Set(ctx, tx, op.TenantID, op.PrincipalID, corr, c); errors.Is(err, handoffsettings.ErrStale) {
		return nil // a choice is there: provisioning never overrides an operator
	} else if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("modeinit: commit: %w", err)
	}
	return nil
}
