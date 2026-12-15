package testpg

// A packet for a request, for the tests whose subject is something else (A1012, migration 0053): an ACCEPT answers a stored packet, so a test that accepts a request first stores its packet. The
// packet holds the members the database compares and is the request's own bound values, as the contract's members; it is SYNTHETIC and is not the packet Trust builds (that is tested in
// trust/approvalpacket and in the cross test of cmd/core).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PacketDoc is the minimal packet document of a request: its own tenant, id, correlation id, capability, policy version and hashes, and a deadline that is not later than the request's.
func PacketDoc(tenant, request, correlation, capability, policy, intent, params, plan, evidence string, expires time.Time) map[string]any {
	return map[string]any{
		"schema_version": "1.0", "tenant_id": tenant, "confirmation_request_id": request, "decision_id": "dec_9F1", "correlation_id": correlation,
		"action":      map[string]any{"capability_id": capability, "summary": "Correct a refund", "target": "refund ending 2144"},
		"eligibility": map[string]any{"reason_code": "fin.reason.x", "evidence_set_hash": evidence},
		"policy":      map[string]any{"policy_version": policy},
		"hashes":      map[string]any{"intent_hash": intent, "params_hash": params, "plan_hash": plan, "evidence_set_hash": evidence},
		"expires_at":  expires.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

// StorePacket stores the packet of a request that exists and has none, as the request's own tenant login (trust) would; the request is read by admin. It does nothing for a request that does not
// exist, so that refusal stays the answer's, and nothing for one that already has a packet.
func StorePacket(ctx context.Context, admin, trust *pgxpool.Pool, tenant, request string) error {
	var corr, capability, policy, intent, params, plan, evidence string
	var exp time.Time
	var stored bool
	err := admin.QueryRow(ctx, `SELECT r.correlation_id, r.capability_id, r.policy_version, r.intent_hash, r.params_hash, r.plan_hash, r.evidence_set_hash, date_trunc('second', r.expires_at),
		EXISTS (SELECT 1 FROM approval_packet p WHERE p.tenant_id = r.tenant_id AND p.confirmation_request_id = r.confirmation_request_id)
		FROM confirmation_request r WHERE r.tenant_id = $1 AND r.confirmation_request_id = $2`, tenant, request).Scan(&corr, &capability, &policy, &intent, &params, &plan, &evidence, &exp, &stored)
	if errors.Is(err, pgx.ErrNoRows) || stored {
		return nil
	}
	if err != nil {
		return err
	}
	raw, err := json.Marshal(PacketDoc(tenant, request, corr, capability, policy, intent, params, plan, evidence, exp))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	_, err = trust.Exec(ctx, `INSERT INTO approval_packet (tenant_id, confirmation_request_id, packet_hash, packet_json) VALUES ($1, $2, $3, $4)`, tenant, request, "sha256:"+hex.EncodeToString(sum[:]), string(raw))
	return err
}
