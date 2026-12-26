package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/handoff/settings"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// TRU-21: a grant is dispatched only under a mode setting of its tenant's capability. These two give a test that is not about modes a SYNTHETIC setting and the binding Trust writes with a grant.

// governedModes sets each capability to GOVERNED for the tenant of the admin login, version 1, through the control plane's one function.
func governedModes(t *testing.T, login *pgxpool.Pool, capabilities ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, c := range capabilities {
		if _, err := login.Exec(ctx, `SELECT capability_mode_apply_t($1, '', 0, true, 'GOVERNED', NULL, NULL, 'operator:op_synthetic', now())`, c); err != nil {
			t.Fatalf("the mode setting of %s: %v", c, err)
		}
	}
}

// packCapabilities is every capability of the shipped pack that is not prohibited.
func packCapabilities(t *testing.T) []string {
	t.Helper()
	var doc struct {
		Capabilities []struct {
			ID         string `json:"capability_id"`
			Prohibited bool   `json:"prohibited"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(wpPackBytes(t), &doc); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range doc.Capabilities {
		if !c.Prohibited {
			out = append(out, c.ID)
		}
	}
	return out
}

// consoleHandoffs chooses the operator console for every handoff of the tenant, as a tenant's own operator does: without a choice a stored GOVERNED is held at ASSISTED (A2121). SYNTHETIC.
func consoleHandoffs(t *testing.T, login *pgxpool.Pool, appender *chain.Appender, tenant, correlation string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := settings.Parse([]byte(`{"schema_version":"1.0","capability_id":"","expected_version":0,"destination":"CONSOLE_ONLY","label":"SYNTHETIC"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, login, func(tx pgx.Tx) error {
		_, err := (&settings.Store{Appender: appender}).Set(ctx, tx, tenant, "operator:op_synthetic", correlation, r)
		return err
	}); err != nil {
		t.Fatalf("the console as the destination: %v", err)
	}
}
