package modes

import (
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// maxExpectedVersion is the integer ceiling of every Noema contract (2^53-1), the maximum of mode-change-request.v1 `expected_version`.
const maxExpectedVersion = crypto.MaxSafeInt

var timestampRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)

// RequestOf reads a mode-change-request.v1 (already decoded by the contract's own decoder, which refuses an unknown or null member and a value outside an enum) as a Request: the window's timestamps are
// parsed as the contract's RFC 3339 UTC form and nothing looser, the version is within the contract's range, and a write mode that writes needs reads (the contract's `if`/`then`, which the decoder
// does not enforce). It is the one reading of the contract's request, used by the route, the provisioning command and the token's action hash alike. It returns an error that names no value.
func RequestOf(r contracts.ModeChangeRequestV1) (Request, error) {
	if r.SchemaVersion != contracts.ModeChangeRequestV1SchemaVersion10 {
		return Request{}, fmt.Errorf("modes: the request is not of a version this core reads")
	}
	if !capabilityRe.MatchString(string(r.CapabilityId)) {
		return Request{}, fmt.Errorf("modes: the capability is not a pack capability ID")
	}
	if !segmentRe.MatchString(string(r.Segment)) {
		return Request{}, fmt.Errorf("modes: the segment is not a lower-case word")
	}
	if r.ExpectedVersion < 0 || r.ExpectedVersion > maxExpectedVersion {
		return Request{}, fmt.Errorf("modes: the expected version is out of range")
	}
	w := WriteMode(r.WriteMode)
	if !w.known() {
		return Request{}, fmt.Errorf("modes: the write mode is not OFF, SHADOW, ASSISTED or GOVERNED")
	}
	if w != WriteOff && !r.ReadEnabled {
		return Request{}, fmt.Errorf("modes: %s needs reads, because it needs evidence", w)
	}
	var win Window
	for _, f := range []struct {
		name string
		in   *contracts.CommonV2Timestamp
		out  *time.Time
	}{{"not_before", r.NotBefore, &win.NotBefore}, {"not_after", r.NotAfter, &win.NotAfter}} {
		if f.in == nil {
			continue
		}
		if !timestampRe.MatchString(string(*f.in)) {
			return Request{}, fmt.Errorf("modes: %s is not an RFC 3339 UTC time", f.name)
		}
		t, err := time.Parse(time.RFC3339Nano, string(*f.in))
		if err != nil {
			return Request{}, fmt.Errorf("modes: %s is not a time", f.name)
		}
		*f.out = t.UTC()
	}
	return Request{CapabilityID: string(r.CapabilityId), Segment: string(r.Segment), ExpectedVersion: r.ExpectedVersion, ReadEnabled: r.ReadEnabled, WriteMode: w, Window: win}, nil
}
