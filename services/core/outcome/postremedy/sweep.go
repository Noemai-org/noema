package postremedy

import (
	"context"
	"errors"
	"fmt"
	"math"
)

// SweepReport is what one sweep did. Closed holds each watch it closed (or found closed by a racing closer: the same close, as a replay); LateSuccessFound and IncidentOnWatch name the due watches it left
// OPEN because a close with NO_LATE_SUCCESS is refused for them (a finding says the original exists; an incident exists): each needs the incident path, never a quiet close. StillOpen counts the watches
// whose window is not over.
type SweepReport struct {
	Closed           []CloseResult
	LateSuccessFound []string
	IncidentOnWatch  []string
	StillOpen        int
}

// SweepDue closes every OPEN watch of the tenant whose window is over, with NO_LATE_SUCCESS, through CloseWatch (A1156, A1181). It lists at most `limit` open watches, earliest close first, through the
// database function of the tenant's own login (no table is read), and takes the correlation of each watch from the verified Record's POST_REMEDY_WATCH_OPENED event it names. Nothing here decides a close
// beyond what CloseWatch decides: a refusal of CloseWatch for a late success or an incident leaves the watch open and is named in the report, and any other refusal stops the sweep with that error and
// the report so far. The sweep is idempotent: a closed watch is no longer listed, and a close that raced another closer is a replay.
func (w *Writer) SweepDue(ctx context.Context, tenantID string, limit int) (SweepReport, error) {
	if err := w.ready(ctx); err != nil {
		return SweepReport{}, err
	}
	if !tenantRe.MatchString(tenantID) || limit < 1 || limit > math.MaxInt32 {
		return SweepReport{}, fmt.Errorf("%w: the tenant or the limit of a sweep", ErrRequest)
	}
	open, err := w.listOpen(ctx, limit)
	if err != nil {
		return SweepReport{}, err
	}
	var rep SweepReport
	if len(open) == 0 {
		return rep, nil
	}
	now := w.now()
	record, err := w.verifiedRows(ctx, tenantID)
	if err != nil {
		return SweepReport{}, err
	}
	for _, row := range open {
		if now.Before(row.ClosesAt) {
			rep.StillOpen++
			continue
		}
		corr := ""
		for _, r := range record {
			if r.EventID == row.OpenedEventID {
				corr = r.CorrelationID
				break
			}
		}
		if corr == "" {
			return rep, fmt.Errorf("%w: the event %s that opened the watch %s is not on the Record", ErrUnreadableRecord, row.OpenedEventID, row.WatchID)
		}
		res, err := w.CloseWatch(ctx, CloseRequest{TenantID: tenantID, CorrelationID: corr, WatchID: row.WatchID})
		switch {
		case err == nil:
			rep.Closed = append(rep.Closed, res)
		case errors.Is(err, ErrLateSuccessFound):
			rep.LateSuccessFound = append(rep.LateSuccessFound, row.WatchID)
		case errors.Is(err, ErrIncidentOnWatch):
			rep.IncidentOnWatch = append(rep.IncidentOnWatch, row.WatchID)
		default:
			return rep, fmt.Errorf("close the watch %s: %w", row.WatchID, err)
		}
	}
	return rep, nil
}

// listOpen reads the open watches of the calling login's tenant through post_remedy_watch_list_open, earliest close first.
func (w *Writer) listOpen(ctx context.Context, limit int) ([]watchRow, error) {
	rows, err := w.Pool.Query(ctx, `SELECT post_remedy_watch_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, result, closed_at, incident_id, opened_event_id, closed_event_id, evidence_hash
		FROM post_remedy_watch_list_open($1)`, int32(limit)) // #nosec G115 -- limit is checked 1..MaxInt32 in SweepDue before this call
	if err != nil {
		return nil, refusal(err)
	}
	defer rows.Close()
	var out []watchRow
	for rows.Next() {
		var r watchRow
		if err := rows.Scan(&r.WatchID, &r.DecisionID, &r.SlotKey, &r.SlotEpoch, &r.GrantID, &r.OpensAt, &r.ClosesAt, &r.State, &r.Result, &r.ClosedAt, &r.IncidentID, &r.OpenedEventID, &r.ClosedEventID, &r.EvidenceHash); err != nil {
			return nil, fmt.Errorf("%sread an open watch: %w", errPrefix, err)
		}
		r.OpensAt, r.ClosesAt = r.OpensAt.UTC(), r.ClosesAt.UTC()
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, refusal(err)
	}
	return out, nil
}
