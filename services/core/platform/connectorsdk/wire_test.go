package connectorsdk_test

// CON-13 (REQ-CAP-007; INV-07, AGENT-07, AGENT-21): what a wire answer lets a connector say. A success status is a transport fact that still needs an independent read, a timeout or a 5xx is
// an unknown outcome, and only a request that was refused before the target's store may be called refused. SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	sdk "github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

var _ net.Error = timeoutErr{}

func TestAStatusMapsToTheClassTheContractAllows(t *testing.T) {
	const (
		accepted = sdk.WireAccepted
		rejected = sdk.WireRejected
		unknown  = sdk.WireUnknown
	)
	srv := contracts.ActionConnectorV1ApplyResponseOption5TransportClassSERVERERROR
	for _, c := range []struct {
		status int
		class  sdk.WireClass
		tc     contracts.ActionConnectorV1ApplyResponseOption5TransportClass
		code   string
	}{
		{200, accepted, "", ""}, {201, accepted, "", ""}, {204, accepted, "", ""},
		{400, rejected, "", "TARGET_REFUSED"}, {401, rejected, "", "AUTH_REJECTED"}, {403, rejected, "", "AUTH_REJECTED"}, {404, rejected, "", "TARGET_REFUSED"}, {422, rejected, "", "TARGET_REFUSED"},
		{408, unknown, srv, ""}, {409, unknown, srv, ""}, {429, unknown, srv, ""},
		{500, unknown, srv, ""}, {502, unknown, srv, ""}, {503, unknown, srv, ""}, {504, unknown, srv, ""}, {599, unknown, srv, ""},
		{425, unknown, contracts.ActionConnectorV1ApplyResponseOption5TransportClassSILENCE, ""},
		{301, unknown, contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE, ""}, {302, unknown, contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE, ""},
		{100, unknown, contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE, ""}, {0, unknown, contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE, ""},
		{700, unknown, contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE, ""},
	} {
		v := sdk.ClassifyWire(sdk.Wire{Status: c.status})
		if v.Class != c.class || v.Transport != c.tc || v.Code != c.code {
			t.Errorf("status %d: got %+v, want class %v transport %q code %q", c.status, v, c.class, c.tc, c.code)
		}
	}
}

func TestATransportErrorIsAnUnknownOutcomeNeverARefusal(t *testing.T) { // INV-07
	for name, c := range map[string]struct {
		err  error
		want contracts.ActionConnectorV1ApplyResponseOption5TransportClass
	}{
		"deadline":    {context.DeadlineExceeded, contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT},
		"wrapped":     {fmt.Errorf("post: %w", context.DeadlineExceeded), contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT},
		"net timeout": {timeoutErr{}, contracts.ActionConnectorV1ApplyResponseOption5TransportClassTIMEOUT},
		"reset":       {errors.New("connection reset by peer"), contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET},
		"eof":         {errors.New("EOF"), contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET},
		"cancelled":   {context.Canceled, contracts.ActionConnectorV1ApplyResponseOption5TransportClassCONNECTIONRESET},
	} {
		v := sdk.ClassifyWire(sdk.Wire{Err: c.err})
		if v.Class != sdk.WireUnknown || v.Transport != c.want {
			t.Errorf("%s: %+v", name, v)
		}
		// An error wins over a status that came with it: the answer is not trusted.
		if v := sdk.ClassifyWire(sdk.Wire{Err: c.err, Status: 200}); v.Class != sdk.WireUnknown {
			t.Errorf("%s with a 200: %+v", name, v)
		}
	}
}

func TestOnlyARequestThatWasNeverSentIsRefusedWithoutAnAnswer(t *testing.T) {
	v := sdk.ClassifyWire(sdk.Wire{Err: fmt.Errorf("%w: the credential file is unreadable", sdk.ErrNotSent)})
	if v.Class != sdk.WireNotSent || v.Code != "NOT_SENT" {
		t.Errorf("%+v", v)
	}
}

func TestASuccessWhoseBodyCannotBeUsedIsNotATrustedSuccess(t *testing.T) { // AGENT-21: a 200 with an error body
	v := sdk.ClassifyWire(sdk.Wire{Status: 200, BodyUnusable: true})
	if v.Class != sdk.WireAccepted || !v.NeedsReadBack || v.BodyTrusted {
		t.Errorf("%+v", v)
	}
	if v := sdk.ClassifyWire(sdk.Wire{Status: 200}); !v.NeedsReadBack || !v.BodyTrusted {
		t.Errorf("a clean 200 still needs an independent read: %+v", v)
	}
}

func TestACachedRefusalProvesNothingAboutThisRequest(t *testing.T) { // the key's earlier request may have been another payload
	v := sdk.ClassifyWire(sdk.Wire{Status: 400, Cached: true})
	if v.Class != sdk.WireUnknown || v.Transport != contracts.ActionConnectorV1ApplyResponseOption5TransportClassUNPARSEABLE {
		t.Errorf("%+v", v)
	}
	if v := sdk.ClassifyWire(sdk.Wire{Status: 200, Cached: true}); v.Class != sdk.WireAccepted || !v.NeedsReadBack || !v.Replayed {
		t.Errorf("a cached success is a replay and still needs the read: %+v", v)
	}
}

func TestNoStatusAndNoErrorCanProduceASuccessWithoutARead(t *testing.T) { // AGENT-21, a property over the whole status range
	for status := -5; status < 1000; status++ {
		for _, cached := range []bool{false, true} {
			for _, body := range []bool{false, true} {
				v := sdk.ClassifyWire(sdk.Wire{Status: status, Cached: cached, BodyUnusable: body})
				if v.Class == sdk.WireAccepted && !v.NeedsReadBack {
					t.Fatalf("status %d: accepted without a read-back", status)
				}
				if v.Class == sdk.WireRejected && (status < 400 || status > 499 || cached) {
					t.Fatalf("status %d cached %v: rejected outside a fresh 4xx", status, cached)
				}
			}
		}
	}
}
