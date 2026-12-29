package main

import (
	"context"
	"errors"
	"sync"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// compose_obs_recordcounts.go: the slice-1 counters of OBS-01 in the core (REQ-OBS-001; PERD 44.1; SoT 49; INV-14, AGENT-13, AGENT-21). The scheduled Record observer (obs_observe.go) already reads
// each served tenant's chain through the verified Record reader; this counts the ten Record-derived metrics (platform/alerting/recordcounts.go) from the same rows, so it adds no read, no schedule
// and no setting. Each count is taken from the Record's own rows, once per sequence number and per tenant, never at a call site: a replay that appends nothing counts nothing. Without the observer
// the counters stay NO SOURCE. No label is a tenant, a reference or text; a row whose value is outside a closed enum is not counted and is reported, with no content, through onError.

// observeRecordCounts wraps a chain reader and returns what the inner reader returned, unchanged. The counters are live only while the last read of every tenant was good and every row in it could
// be judged. A read cut short by a stop of the process changes nothing. onError is told of a chain whose rows could not be judged; a failed read is the observer's to report.
func (o *obsMetrics) observeRecordCounts(tenants []string, inner observeChainReader, onError func(tenantID string, err error)) observeChainReader {
	if o == nil || o.counts == nil {
		return inner
	}
	var mu sync.Mutex
	good := map[string]bool{}
	settle := func(tenantID string, ok bool) error {
		mu.Lock()
		defer mu.Unlock()
		good[tenantID] = ok
		for _, t := range tenants {
			ok = ok && good[t]
		}
		return o.counts.SetLive(ok)
	}
	return func(ctx context.Context, tenantID string) ([]chain.Row, error) {
		rows, err := inner(ctx, tenantID)
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return rows, err
			}
			if down := settle(tenantID, false); down != nil {
				err = errors.Join(err, down)
			}
			return rows, err
		}
		_, unread := o.counts.Observe(tenantID, rows)
		if unread = errors.Join(unread, settle(tenantID, unread == nil)); unread != nil && onError != nil {
			onError(tenantID, unread)
		}
		return rows, nil
	}
}
