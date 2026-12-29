package main

// compose_obs_recordcounts.go: the slice-1 counters of OBS-01 in the core (REQ-OBS-001; PERD 44.1; SoT 49; AGENT-21). STUB for the red commit: it counts nothing.
func (o *obsMetrics) observeRecordCounts(tenants []string, inner observeChainReader, onError func(tenantID string, err error)) observeChainReader {
	return inner
}
