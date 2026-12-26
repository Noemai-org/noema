package chain

import "context"

// ReadTenantChain returns one named tenant's whole chain, in order, straight from the Record table. It needs SELECT on record_event, which no power and no per-tenant login has: only the
// administrator and the verification login (REC-05) can run it. The anchor check of REC-07 reads the chain with it, in the same snapshot as the verification. It reads only.
func ReadTenantChain(ctx context.Context, q Queryer, tenantID string) ([]Row, error) {
	return readTenantChain(ctx, q, tenantID)
}
