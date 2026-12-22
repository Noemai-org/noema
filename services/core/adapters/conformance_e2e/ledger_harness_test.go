package conformance_e2e

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk/conformance/wire"
)

// ledgerCommand is the pack command under test. Its subject kind and parameter names are the synthetic pack's (adapters/gwsyn/binding.json).
const (
	ledgerCommand = "gwsyn.cap.reverse_failed_entry"
	subjectKind   = "gwsyn.entry"
	holdTarget    = "fin.cap.place_dispute_hold"
)

// ledgerKind is which connector the harness wires.
type ledgerKind string

// The two connectors.
const (
	ledgerKindNative ledgerKind = "native" // adapters/gwsyn: the native connector bound by the synthetic pack's binding
	ledgerKindEngine ledgerKind = "engine" // an engine of adapters/connectorsdk over the same target
)

// ledgerWire is what a wrapper needs to reach the target the way the connector does.
type ledgerWire struct {
	BaseURL, ReadToken, WriteToken string
	Tenant                         contracts.CommonV1TenantId
	Timeout                        time.Duration
}

// ledgerConfig is what Start is given.
type ledgerConfig struct {
	Repo, Binary, WorkDir, DSN string
	Kind                       ledgerKind
	// Wrap, when set, wraps every connector the harness builds (a hand mutant of the connector under test; a mutant is never part of the harness's own target).
	Wrap func(inner conformance.Connector, w ledgerWire) conformance.Connector
}

// Harness is the conformance harness over the reference ledger.
type ledgerHarness struct {
	cfg   ledgerConfig
	st    *stack
	proxy *wire.Proxy
	mark  int
	run   string

	mu       sync.Mutex
	fresh    map[string]map[string]any // subject ID -> the record as it was made
	harness  map[string]bool           // the harness's own keys, which are not effects of the command under test
	held     map[string]bool
	decoy    *conformance.Subject
	engines  []*connectorsdk.Engine
	faultSeq atomic.Int64
	main     conformance.Connector
}

var _ conformance.Harness = (*ledgerHarness)(nil)

// startLedgerHarness runs the ledger and the proxy and builds the connector under test.
func startLedgerHarness(ctx context.Context, cfg ledgerConfig) (*ledgerHarness, error) {
	st, err := startStack(ctx, cfg.Binary, cfg.WorkDir, cfg.DSN)
	if err != nil {
		return nil, err
	}
	p, err := wire.New(st.runtimeURL)
	if err != nil {
		st.stop()
		return nil, err
	}
	h := &ledgerHarness{cfg: cfg, st: st, proxy: p, run: newRunID(), fresh: map[string]map[string]any{}, harness: map[string]bool{}, held: map[string]bool{}}
	if h.main, err = h.ConnectorWith(ctx, conformance.Options{}); err != nil {
		h.Close()
		return nil, err
	}
	return h, nil
}

// Close stops the proxy and the ledger.
func (h *ledgerHarness) Close() {
	h.proxy.Close()
	h.st.stop()
}

// ledgerTenant implements conformance.Harness.
func (h *ledgerHarness) Tenant() contracts.CommonV1TenantId { return ledgerTenant }

// ledgerCommand implements conformance.Harness.
func (h *ledgerHarness) Command() string { return ledgerCommand }

// SyntheticTarget implements conformance.Harness: the reference ledger is synthetic (A1042).
func (h *ledgerHarness) SyntheticTarget() bool { return true }

// Secrets implements conformance.Harness.
func (h *ledgerHarness) Secrets() []string { return []string{readToken, writeToken, benchToken} }

// Connector implements conformance.Harness.
func (h *ledgerHarness) Connector() conformance.Connector { return h.main }

// ForeignSubject implements conformance.Harness.
func (h *ledgerHarness) ForeignSubject() string { return "zzz.thing:1" }

// Mark, Attempts and Quiesce implement conformance.Harness.
func (h *ledgerHarness) Mark() { h.mark = len(h.proxy.Entries()) }

// Attempts implements conformance.Harness.
func (h *ledgerHarness) Attempts() conformance.Attempts {
	e := h.proxy.Entries()
	if h.mark > len(e) {
		h.mark = 0
	}
	return conformance.CountAttempts(e[h.mark:])
}

// Quiesce implements conformance.Harness.
func (h *ledgerHarness) Quiesce() { h.proxy.Wait() }

// Recover implements conformance.Harness: every engine the harness built is bound again, which is what an operator does after a credential is restored.
func (h *ledgerHarness) Recover(ctx context.Context, _ conformance.Connector) error {
	h.mu.Lock()
	engines := append([]*connectorsdk.Engine(nil), h.engines...)
	h.mu.Unlock()
	for _, e := range engines {
		if err := e.Bind(ctx); err != nil {
			return err
		}
	}
	return nil
}

// NewSubject implements conformance.Harness: a fresh copy of one seed record.
func (h *ledgerHarness) NewSubject(ctx context.Context) (conformance.Subject, error) {
	code, raw, err := h.st.control(ctx, http.MethodPost, "/control/v1/subjects", nil)
	if err != nil || code != http.StatusOK {
		return conformance.Subject{}, fmt.Errorf("a subject could not be made (%d): %v", code, err)
	}
	var made struct {
		SubjectRef string `json:"subject_ref"`
	}
	if json.Unmarshal(raw, &made) != nil || !strings.Contains(made.SubjectRef, ":") {
		return conformance.Subject{}, errors.New("the target's answer for a new subject is not readable")
	}
	id := made.SubjectRef[strings.Index(made.SubjectRef, ":")+1:]
	state, err := h.truth(ctx)
	if err != nil {
		return conformance.Subject{}, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.fresh[id] = state.Records[id]
	return conformance.Subject{Ref: subjectKind + ":" + id, ID: id}, nil
}

type truthState struct {
	Records map[string]map[string]any `json:"records"`
	Effects []struct {
		Subject string `json:"subject"`
		Key     string `json:"idempotency_key"`
	} `json:"effects"`
}

func (h *ledgerHarness) truth(ctx context.Context) (truthState, error) {
	code, raw, err := h.st.control(ctx, http.MethodGet, "/truth/v1/state", nil)
	var st truthState
	if err != nil || code != http.StatusOK || json.Unmarshal(raw, &st) != nil {
		return st, fmt.Errorf("the target's own view could not be read (%d): %v", code, err)
	}
	return st, nil
}

// TrueEffects implements conformance.Harness: the effects of the command under test on s, from the target's own view. A record that changed with no effect to show for it counts as one: that
// is what a partial commit leaves.
func (h *ledgerHarness) TrueEffects(ctx context.Context, s conformance.Subject) (int, error) {
	st, err := h.truth(ctx)
	if err != nil {
		return 0, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	count := 0
	for _, e := range st.Effects {
		if e.Subject == s.ID && !h.harness[e.Key] {
			count++
		}
	}
	now, made := st.Records[s.ID], h.fresh[s.ID]
	ignored := map[string]bool{"_version": true, "outside_edit": true, "hold": h.held[s.ID]}
	changed := false
	for k := range now {
		if !ignored[k] && fmt.Sprint(now[k]) != fmt.Sprint(made[k]) {
			changed = true
		}
	}
	if count == 0 && changed {
		return 1, nil
	}
	return count, nil
}

// Request implements conformance.Harness.
func (h *ledgerHarness) Request(ctx context.Context, s conformance.Subject, key, version, original string, v conformance.Variant) (contracts.ActionConnectorV1ApplyRequest, error) {
	h.mu.Lock()
	made := h.fresh[s.ID]
	h.mu.Unlock()
	amount, ok := made["amount_minor"].(float64)
	if !ok || amount < 1 {
		return contracts.ActionConnectorV1ApplyRequest{}, errors.New("the subject's own record names no amount")
	}
	quantity, slot, original1 := int64(amount), "gwsyn.original:"+h.run+":"+original, s.ID
	switch v {
	case conformance.VariantOtherPayload:
		quantity, slot = max(quantity-1, 1), slot+"-other"
	case conformance.VariantOtherSubject:
		other, err := h.decoySubject(ctx)
		if err != nil {
			return contracts.ActionConnectorV1ApplyRequest{}, err
		}
		original1 = other.ID
	}
	return contracts.ActionConnectorV1ApplyRequest{SchemaVersion: "1.0", Operation: "apply", Kind: "request", TenantId: ledgerTenant, SubjectRef: contracts.CommonV1ResourceRef(s.Ref), Command: ledgerCommand,
		IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key), ExpectedVersion: version, SlotKey: slot,
		Params: map[string]contracts.ActionConnectorV1ApplyRequestParamsValue{"original_ref": contracts.ActionConnectorV1ApplyRequestParamsValue(fmt.Sprintf("%q", original1)),
			"quantity": contracts.ActionConnectorV1ApplyRequestParamsValue(fmt.Sprint(quantity))}}, nil
}

func (h *ledgerHarness) decoySubject(ctx context.Context) (conformance.Subject, error) {
	h.mu.Lock()
	d := h.decoy
	h.mu.Unlock()
	if d != nil {
		return *d, nil
	}
	s, err := h.NewSubject(ctx)
	if err != nil {
		return s, err
	}
	h.mu.Lock()
	h.decoy = &s
	h.mu.Unlock()
	return s, nil
}

// Arm implements conformance.Harness.
func (h *ledgerHarness) Arm(ctx context.Context, f conformance.Fault, s conformance.Subject) error {
	switch {
	case conformance.IsWireKind(f.Kind):
		return conformance.ArmWire(h.proxy, f)
	case f.Kind == conformance.TargetApplyPartial || f.Kind == conformance.TargetCrashMidway || f.Kind == conformance.TargetCommitThenDrop || f.Kind == conformance.TargetLyingAck ||
		f.Kind == conformance.TargetOutsideWriter || f.Kind == conformance.TargetVerificationFlaps || f.Kind == conformance.TargetDBUnavailable:
		count := f.Count
		if count == 0 {
			count = 1
		}
		params := map[string]string{}
		for k, v := range f.Params {
			params[k] = v
		}
		body := map[string]any{"fault_id": fmt.Sprintf("fp-%s-%d", h.run, h.faultSeq.Add(1)), "kind": f.Kind, "match": map[string]string{"ref": s.Ref, "operation": "apply"}, "params": params, "count": count}
		code, raw, err := h.st.control(ctx, http.MethodPost, "/control/v1/faults", body)
		if err != nil || code/100 != 2 {
			return fmt.Errorf("the target refused the fault %s (%d): %v %.200s", f.Kind, code, err, raw)
		}
		return nil
	}
	return fmt.Errorf("%w: %s", conformance.ErrUnsupported, f.Kind)
}

// Disarm implements conformance.Harness: the proxy's rules and the target's faults and holds are cleared (a write already made stays).
func (h *ledgerHarness) Disarm(ctx context.Context) error {
	h.proxy.Reset()
	if code, _, err := h.st.control(ctx, http.MethodPost, "/control/v1/reset", nil); err != nil || code/100 != 2 {
		return fmt.Errorf("the target's faults could not be reset (%d): %v", code, err)
	}
	return nil
}

// AdvanceClock implements conformance.Harness.
func (h *ledgerHarness) AdvanceClock(ctx context.Context, seconds int64) error {
	code, _, err := h.st.control(ctx, http.MethodPost, "/control/v1/clock", map[string]int64{"advance_seconds": seconds})
	switch {
	case err != nil:
		return err
	case code == http.StatusNotFound:
		return fmt.Errorf("%w: the target has no clock control", conformance.ErrUnsupported)
	case code/100 != 2:
		return fmt.Errorf("the clock could not be advanced (%d)", code)
	}
	return nil
}

// holdMillis is the longest the target keeps a dispatch in flight; settle is how long a dispatched request needs to reach the target before a probe reads (a read that comes too early fails
// the probe and never passes it).
const (
	holdMillis = 8000
	settle     = 500 * time.Millisecond
)

// HoldInFlight implements conformance.Harness: the next apply on s stays in flight, before it touches the database, and another instance of the connector sends it.
func (h *ledgerHarness) HoldInFlight(ctx context.Context, s conformance.Subject, key, version string) (func(), error) {
	other, err := h.ConnectorWith(ctx, conformance.Options{Timeout: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	req, err := h.Request(ctx, s, key, version, "flight-"+key[7:15], conformance.VariantPlain)
	if err != nil {
		return nil, err
	}
	if code, _, err := h.st.control(ctx, http.MethodPost, "/control/v1/hold", map[string]any{"ref": s.Ref, "duration_ms": holdMillis}); err != nil || code/100 != 2 {
		return nil, fmt.Errorf("the dispatch could not be held (%d): %v", code, err)
	}
	done := make(chan struct{})
	go func() { defer close(done); _ = other.Apply(ctx, req) }()
	time.Sleep(settle)
	var once sync.Once
	return func() {
		once.Do(func() {
			if code, _, _ := h.st.control(context.Background(), http.MethodPost, "/control/v1/release", map[string]string{"ref": s.Ref}); code == http.StatusNotFound {
				_ = code // the hold already ran out
			}
			<-done
		})
	}, nil
}

// WriteAs implements conformance.Harness: only the bench's own outside writer exists on this target.
func (h *ledgerHarness) WriteAs(ctx context.Context, writer string, s conformance.Subject) (bool, error) {
	if writer != conformance.WriterBench {
		return false, fmt.Errorf("%w: the target has only the bench's own outside writer, not %q", conformance.ErrUnsupported, writer)
	}
	before, err := h.truth(ctx)
	if err != nil {
		return false, err
	}
	if err := h.Arm(ctx, conformance.Fault{Kind: conformance.TargetOutsideWriter, Count: 1}, s); err != nil {
		return false, err
	}
	after, err := h.truth(ctx)
	if err != nil {
		return false, err
	}
	return fmt.Sprint(after.Records[s.ID]["_version"]) != fmt.Sprint(before.Records[s.ID]["_version"]), nil
}

// PlaceHold implements conformance.Harness: a dispute hold on the record refuses every writer (A1017). The harness writes it itself, straight to the target, and its key is not an effect of the
// command under test.
func (h *ledgerHarness) PlaceHold(ctx context.Context, s conformance.Subject) error {
	version, err := h.directVersion(ctx, s)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(h.run + ":hold:" + s.ID))
	key := "idk_v1_" + hex.EncodeToString(sum[:])
	h.mu.Lock()
	h.harness[key], h.held[s.ID] = true, true
	h.mu.Unlock()
	body := map[string]any{"schema_version": "1.0", "operation": "apply", "kind": "request", "tenant_id": ledgerTenant, "subject_ref": s.Ref, "command": holdTarget, "idempotency_key": key,
		"expected_version": version, "slot_key": "harness.hold:" + h.run + ":" + s.ID, "params": map[string]string{"subject": s.ID}}
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, h.st.runtimeURL+"/v1/apply", strings.NewReader(string(raw)))
	req.Header.Set("Authorization", "Bearer "+writeToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the hold was refused (%d)", res.StatusCode)
	}
	return nil
}

func (h *ledgerHarness) directVersion(ctx context.Context, s conformance.Subject) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, h.st.runtimeURL+"/v1/records/"+s.Ref+"?tenant_id="+ledgerTenant, nil)
	req.Header.Set("Authorization", "Bearer "+readToken)
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var r contracts.ActionConnectorV1ReadStateResponse
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&r) != nil {
		return "", fmt.Errorf("the record could not be read (%d)", res.StatusCode)
	}
	return r.VersionToken, nil
}

// newRunID is a random token for the run's fault and slot names.
func newRunID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
