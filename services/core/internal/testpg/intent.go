package testpg

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AdmitIntent stores a SYNTHETIC version 1 intent with the given hash for an investigation that has none, as the administrator: a stand-in for Trust issues a grant for an intent that the product
// always stored first (INP-01), and a spend refuses a grant with no stored intent. An investigation that has an intent keeps it.
func AdmitIntent(ctx context.Context, admin *pgxpool.Pool, tenant, correlation, intentHash string) error {
	_, err := admin.Exec(ctx, `INSERT INTO admitted_intent (tenant_id, intent_id, version, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch)
		SELECT $1::text, 'int_' || substr($2::text, 6), 1, 'synthetic.node', $3, $2, jsonb_build_object('intent_id', 'int_' || substr($2, 6), 'tenant_id', $1, 'correlation_id', $2, 'version', 1,
		'status', 'VALIDATED', 'intent_node', 'synthetic.node'), 1 WHERE NOT EXISTS (SELECT 1 FROM admitted_intent WHERE tenant_id = $1 AND correlation_id = $2) ON CONFLICT DO NOTHING`, tenant, correlation, intentHash)
	return err
}
