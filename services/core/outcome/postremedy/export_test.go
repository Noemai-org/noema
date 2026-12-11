package postremedy

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// CloseNoLateInTx closes the watch with NO_LATE_SUCCESS inside the caller's transaction and does nothing else: no window check, no check of the Record for an incident. It is how a test holds the
// closing transaction open next to another one (A1129), and how it shows that the database, not this package's own check, refuses the close when an incident exists.
func (w *Writer) CloseNoLateInTx(ctx context.Context, tx pgx.Tx, r CloseRequest) (CloseResult, error) {
	row, found, err := readWatchFrom(ctx, tx, r.WatchID)
	if err != nil {
		return CloseResult{}, err
	}
	if !found {
		return CloseResult{}, ErrNoSuchWatch
	}
	return w.closeIn(ctx, tx, r, row, w.now(), lateProof{})
}
