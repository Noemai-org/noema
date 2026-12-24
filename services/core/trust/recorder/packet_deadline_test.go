package recorder_test

// UND-GW1 (A1337; REQ-TRU-015, REQ-TRU-017; INV-25, INV-21): the packet's deadline and its request's deadline come from one TTL. gw1-run-94 refused a CONFIRM with
// "recorder: store the approval packet" when the writer's clock crossed a whole second between the packet and the request: each read its own TTL from the clock, the
// request's came out one second shorter, and 0071's check refused the packet as showing a later deadline than its request. Real PostgreSQL, as in recorder_test.go. SYNTHETIC.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

// steppingClock moves a whole second forward each time it is read, so every two readings of it straddle a second boundary. It is SYNTHETIC.
type steppingClock struct{ m *clock.Manual }

func (c steppingClock) Now() time.Time {
	c.m.Advance(time.Second)
	return c.m.Now()
}

func (c steppingClock) After(d time.Duration) <-chan time.Time { return c.m.After(d) }

func TestAPacketIsStoredWhenTheWritersClockCrossesASecondBetweenThePacketAndItsRequest(t *testing.T) {
	w := newWorld(t)
	w.w.Clock = steppingClock{m: clock.NewManual(epoch)}
	c := confirmRequest(t, w, "evs_01ABC", true)
	c.ConfirmationRequest.Packet = packetSpec()
	res, err := w.write(t, c, true)
	if err != nil {
		t.Fatalf("a CONFIRM with a packet was refused when the clock moved a second during the write: %v", err)
	}
	var packetDeadline, requestDeadline time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT (p.packet_json::jsonb ->> 'expires_at')::timestamptz, q.expires_at FROM confirmation_request q JOIN approval_packet p USING (tenant_id, confirmation_request_id)
		WHERE q.tenant_id = $1 AND q.confirmation_request_id = $2`, tenant, res.ConfirmationRequestID).Scan(&packetDeadline, &requestDeadline); err != nil {
		t.Fatalf("the request has no packet beside it: %v", err)
	}
	if packetDeadline.After(requestDeadline) || requestDeadline.Sub(packetDeadline) >= time.Second {
		t.Fatalf("the packet shows %s and its request %s; want the request's deadline cut down to whole seconds", packetDeadline, requestDeadline)
	}
}
