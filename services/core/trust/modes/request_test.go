package modes_test

// TRU-22 (REQ-TRU-017; INV-12): the one reading of mode-change-request.v1. SYNTHETIC.

import (
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func ts(s string) *contracts.CommonV2Timestamp { v := contracts.CommonV2Timestamp(s); return &v }

func goodRequest() contracts.ModeChangeRequestV1 {
	return contracts.ModeChangeRequestV1{SchemaVersion: contracts.ModeChangeRequestV1SchemaVersion10, CapabilityId: "tst.cap.example_write", ExpectedVersion: 3, ReadEnabled: true, WriteMode: "ASSISTED"}
}

func TestARequestIsReadAsTheModesRequest(t *testing.T) {
	r := goodRequest()
	r.NotBefore, r.NotAfter = ts("2026-12-23T00:00:00Z"), ts("2026-12-24T00:00:00.5Z")
	got, err := modes.RequestOf(r)
	if err != nil {
		t.Fatal(err)
	}
	if got.CapabilityID != "tst.cap.example_write" || got.ExpectedVersion != 3 || !got.ReadEnabled || got.WriteMode != modes.WriteAssisted ||
		!got.Window.NotBefore.Equal(time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)) || !got.Window.NotAfter.Equal(time.Date(2026, 12, 24, 0, 0, 0, 500_000_000, time.UTC)) {
		t.Fatalf("%+v", got)
	}
}

func TestARequestTheContractWouldRefuseIsRefused(t *testing.T) {
	for name, f := range map[string]func(*contracts.ModeChangeRequestV1){
		"a version this core does not read": func(r *contracts.ModeChangeRequestV1) { r.SchemaVersion = "2.0" },
		"a negative version":                func(r *contracts.ModeChangeRequestV1) { r.ExpectedVersion = -1 },
		"a version above the ceiling":       func(r *contracts.ModeChangeRequestV1) { r.ExpectedVersion = 9007199254740992 },
		"a capability that is no ID":        func(r *contracts.ModeChangeRequestV1) { r.CapabilityId = "*" },
		"an upper-case segment":             func(r *contracts.ModeChangeRequestV1) { r.Segment = "Gold" },
		"an unknown write mode":             func(r *contracts.ModeChangeRequestV1) { r.WriteMode = "AUTONOMOUS" },
		"write without read":                func(r *contracts.ModeChangeRequestV1) { r.ReadEnabled = false },
		"a time with an offset":             func(r *contracts.ModeChangeRequestV1) { r.NotBefore = ts("2026-12-23T00:00:00+01:00") },
		"a time that is not UTC":            func(r *contracts.ModeChangeRequestV1) { r.NotAfter = ts("2026-12-23T00:00:00") },
		"a time that is not a time":         func(r *contracts.ModeChangeRequestV1) { r.NotAfter = ts("2026-13-45T99:00:00Z") },
		"an empty time":                     func(r *contracts.ModeChangeRequestV1) { r.NotBefore = ts("") },
	} {
		r := goodRequest()
		f(&r)
		if _, err := modes.RequestOf(r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// OFF with reads off is allowed: it is how a capability is switched off
	r := goodRequest()
	r.ReadEnabled, r.WriteMode = false, "OFF"
	if _, err := modes.RequestOf(r); err != nil {
		t.Errorf("OFF: %v", err)
	}
}

func TestTheErrorNamesNoValue(t *testing.T) { // AGENT-13
	r := goodRequest()
	r.NotBefore = ts("SECRET-VALUE")
	if _, err := modes.RequestOf(r); err == nil || strings.Contains(err.Error(), "SECRET-VALUE") {
		t.Fatalf("%v", err)
	}
}
