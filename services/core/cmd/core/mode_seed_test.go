package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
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
