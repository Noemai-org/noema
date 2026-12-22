package conformance_e2e

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/fineract"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// The command, the resource kinds and the finTenant are this harness's own configuration of the connector: the adapter holds no pack name (INV-14).
const (
	finCommand  = "x.cmd.credit_back"
	savingsKind = "x.finAccount"
	clientKind  = "x.contact"
	finTenant   = contracts.CommonV1TenantId("ten_aa")
)

// finConfig is what Start is given.
type finConfig struct {
	WorkDir string
	// Wrap, when set, wraps every connector the harness builds (a hand mutant of the connector under test).
	Wrap func(inner conformance.Connector) conformance.Connector
}

// Harness is the conformance harness of the Fineract connector over the double.
type finHarness struct {
	cfg    finConfig
	finSim *finSim
	up     *httptest.Server
	proxy  *wire.Proxy
	mark   int
	main   conformance.Connector
	decoy  *conformance.Subject
}

var _ conformance.Harness = (*finHarness)(nil)

// startFineractHarness runs the double and the proxy and builds the connector.
func startFineractHarness(ctx context.Context, cfg finConfig) (*finHarness, error) {
	h := &finHarness{cfg: cfg, finSim: newFinSim()}
	h.up = httptest.NewServer(h.finSim)
	p, err := wire.New(h.up.URL)
	if err != nil {
		h.up.Close()
		return nil, err
	}
	h.proxy = p
	for name, v := range map[string]string{"read": "SYNTHETIC-read-password\n", "write": "SYNTHETIC-write-password\n"} {
		if err := os.WriteFile(filepath.Join(cfg.WorkDir, name), []byte(v), 0o600); err != nil {
			h.Close()
			return nil, err
		}
	}
	if h.main, err = h.ConnectorWith(ctx, conformance.Options{}); err != nil {
		h.Close()
		return nil, err
	}
	return h, nil
}

// Close stops the proxy and the double.
func (h *finHarness) Close() {
	h.proxy.Close()
	h.up.Close()
}

// Tenant, finCommand and the rest implement conformance.Harness.
func (h *finHarness) Tenant() contracts.CommonV1TenantId { return finTenant }

// finCommand implements conformance.Harness.
func (h *finHarness) Command() string { return finCommand }

// SyntheticTarget implements conformance.Harness: the double is synthetic and says so, but it is a double of a real system's shapes, and a tier from it is not a tier of that system. The report
// is capped by what the double cannot be asked, and the README of this package says it is not a qualification.
func (h *finHarness) SyntheticTarget() bool { return true }

// Secrets implements conformance.Harness.
func (h *finHarness) Secrets() []string {
	return []string{"SYNTHETIC-read-password", "SYNTHETIC-write-password"}
}

// Connector implements conformance.Harness.
func (h *finHarness) Connector() conformance.Connector { return h.main }

// ForeignSubject implements conformance.Harness.
func (h *finHarness) ForeignSubject() string { return "zzz.thing:1" }

// Recover implements conformance.Harness: the adapter keeps no state, so there is nothing to bring back.
func (h *finHarness) Recover(context.Context, conformance.Connector) error { return nil }

// Mark implements conformance.Harness.
func (h *finHarness) Mark() { h.mark = len(h.proxy.Entries()) }

// Attempts implements conformance.Harness.
func (h *finHarness) Attempts() conformance.Attempts {
	e := h.proxy.Entries()
	if h.mark > len(e) {
		h.mark = 0
	}
	return conformance.CountAttempts(e[h.mark:])
}

// Quiesce implements conformance.Harness.
func (h *finHarness) Quiesce() { h.proxy.Wait() }

// ConnectorWith implements conformance.Harness.
func (h *finHarness) ConnectorWith(_ context.Context, o conformance.Options) (conformance.Connector, error) {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	cred := func(user, file string) fineract.Credential {
		return fineract.Credential{User: user, PasswordFile: filepath.Join(h.cfg.WorkDir, file)}
	}
	c, err := fineract.New(fineract.Config{BaseURL: h.proxy.URL() + "/api", FineractTenant: tenantName, Tenant: finTenant, Write: cred(writeUser, "write"), Read: cred(readUser, "read"),
		Commands: map[string]fineract.Op{finCommand: fineract.Deposit}, SavingsKind: savingsKind, ClientKind: clientKind, PaymentTypeID: 1, Zone: time.UTC,
		Clock: clock.NewManual(time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)), HTTP: &http.Client{Timeout: timeout}})
	if err != nil {
		return nil, err
	}
	var out conformance.Connector = connectorsdk.Funcs{
		DescribeFn:  func(context.Context) (contracts.ActionConnectorV1DescribeResponse, error) { return c.Describe(), nil },
		ReadStateFn: c.ReadState, FindEffectFn: c.FindEffect, ApplyFn: c.Apply,
	}
	if h.cfg.Wrap != nil {
		out = h.cfg.Wrap(out)
	}
	return out, nil
}

// NewSubject implements conformance.Harness.
func (h *finHarness) NewSubject(context.Context) (conformance.Subject, error) {
	id := h.finSim.newAccount()
	return conformance.Subject{Ref: savingsKind + ":" + strconv.Itoa(id), ID: strconv.Itoa(id)}, nil
}

// TrueEffects implements conformance.Harness.
func (h *finHarness) TrueEffects(_ context.Context, s conformance.Subject) (int, error) {
	id, err := strconv.Atoi(s.ID)
	if err != nil {
		return 0, err
	}
	return h.finSim.effects(id), nil
}

// Request implements conformance.Harness.
func (h *finHarness) Request(ctx context.Context, s conformance.Subject, key, version, original string, v conformance.Variant) (contracts.ActionConnectorV1ApplyRequest, error) {
	amount, ref := int64(1050), s.Ref
	switch v {
	case conformance.VariantOtherPayload:
		amount = 1051
	case conformance.VariantOtherSubject:
		if h.decoy == nil {
			d, _ := h.NewSubject(ctx)
			h.decoy = &d
		}
		ref = h.decoy.Ref
	}
	p := func(s string) contracts.ActionConnectorV1ApplyRequestParamsValue {
		return contracts.ActionConnectorV1ApplyRequestParamsValue(s)
	}
	return contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: finTenant, SubjectRef: contracts.CommonV1ResourceRef(s.Ref), Command: finCommand,
		IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key), ExpectedVersion: version, SlotKey: "slot-" + original,
		Params: map[string]contracts.ActionConnectorV1ApplyRequestParamsValue{"subject_ref": p(fmt.Sprintf("%q", ref)), "amount_minor": p(fmt.Sprint(amount)), "currency": p(`"NGN"`), "original_ref": p(fmt.Sprintf("%q", original))}}, nil
}

// Arm implements conformance.Harness: wire faults only. A contract-version change of an answer does not apply: the target does not speak the contract.
func (h *finHarness) Arm(_ context.Context, f conformance.Fault, _ conformance.Subject) error {
	switch {
	case wire.Effect(f.Kind) == wire.ContractVersion:
		return fmt.Errorf("%w: the target's answers are not messages of the contract, so a change of their contract version means nothing (the request side is checked)", conformance.ErrNotApplicable)
	case conformance.IsWireKind(f.Kind):
		return conformance.ArmWire(h.proxy, f)
	}
	return fmt.Errorf("%w: the double offers no target-side fault (%s); the real system offers none either", conformance.ErrUnsupported, f.Kind)
}

// Disarm implements conformance.Harness.
func (h *finHarness) Disarm(context.Context) error { h.proxy.Reset(); return nil }

// AdvanceClock implements conformance.Harness.
func (h *finHarness) AdvanceClock(context.Context, int64) error {
	return fmt.Errorf("%w: the target has no clock a harness can move", conformance.ErrUnsupported)
}

// HoldInFlight implements conformance.Harness.
func (h *finHarness) HoldInFlight(context.Context, conformance.Subject, string, string) (func(), error) {
	return nil, fmt.Errorf("%w: the target cannot hold a dispatch in flight", conformance.ErrUnsupported)
}

// WriteAs implements conformance.Harness.
func (h *finHarness) WriteAs(context.Context, string, conformance.Subject) (bool, error) {
	return false, fmt.Errorf("%w: the harness has no outside writer on this target", conformance.ErrUnsupported)
}

// PlaceHold implements conformance.Harness.
func (h *finHarness) PlaceHold(context.Context, conformance.Subject) error {
	return fmt.Errorf("%w: a hold that refuses every writer is not something this target can be given", conformance.ErrUnsupported)
}
