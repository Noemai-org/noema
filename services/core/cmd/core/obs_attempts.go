package main

// obs_attempts.go: STUB of the red commit (UND-07). It counts nothing and is not wired.

func (o *obsMetrics) observeAttempts(_ []string, inner observeChainReader, _ func(tenantID string, err error)) observeChainReader {
	return inner
}
