package controller

import (
	"context"
	"time"
)

// RecoverAged is Recover for attempts spent at least minAge ago (A2030). STUB: the red commit of EXE-02's sweeper caller; the green replaces it.
func (c *Controller) RecoverAged(ctx context.Context, tenantID string, minAge time.Duration) (int, error) {
	return 0, nil
}
