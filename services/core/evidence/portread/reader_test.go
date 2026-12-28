package portread_test

// ENV-04 wiring slice W1 (REQ-CTX-001, REQ-CTX-002, REQ-ENV-001, REQ-AUD-001; INV-12, INV-19, INV-23, AGENT-25): the Evidence Layer's call site for the read
// ports. These tests use fake ports and a fake recorder and need no database; the status of each observation is the one layer.AssignStatus gives it. All data is
// SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

var (
	epoch = time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC) // SYNTHETIC
	scope = adapters.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab12"}
	hash  = "sha256:" + strings.Repeat("ab", 32)
	prov  = adapters.Provenance{RawHash: hash, DataSource: "stand-in", Synthetic: true}
)

// portScope is the session's scope as the source port takes it.
var portScope = sourceread.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}

type ports struct {
	ledger  func(context.Context, adapters.Scope, string) (adapters.LedgerRead, error)
	sw      func(context.Context, adapters.Scope, string) (adapters.SwitchRead, error)
	dest    func(context.Context, adapters.Scope, string) (adapters.DestinationRead, error)
	calls   []string
	scopes  []adapters.Scope
	budgets []time.Time
	fault   func(ctx context.Context, call int) error // asked first at each call, by its number; an error is the port's answer
}

func (p *ports) note(ctx context.Context, name string, s adapters.Scope) error {
	p.calls = append(p.calls, name)
	p.scopes = append(p.scopes, s)
	if d, ok := ctx.Deadline(); ok {
		p.budgets = append(p.budgets, d)
	}
	if p.fault != nil {
		return p.fault(ctx, len(p.calls)-1)
	}
	return nil
}
func (p *ports) LedgerEntries(ctx context.Context, s adapters.Scope, ref string) (out adapters.LedgerRead, err error) {
	if err := p.note(ctx, "ledger", s); err != nil {
		return out, err
	}
	return p.ledger(ctx, s, ref)
}
func (p *ports) SwitchStatus(ctx context.Context, s adapters.Scope, ref string) (out adapters.SwitchRead, err error) {
	if err := p.note(ctx, "switch", s); err != nil {
		return out, err
	}
	return p.sw(ctx, s, ref)
}
func (p *ports) DestinationStatus(ctx context.Context, s adapters.Scope, ref string) (out adapters.DestinationRead, err error) {
	if err := p.note(ctx, "destination", s); err != nil {
		return out, err
	}
	return p.dest(ctx, s, ref)
}

type recorder struct {
	got  []layer.Observation
	fail int // fail the nth call (1-based); 0 never
}

func (r *recorder) Record(_ context.Context, o layer.Observation) (layer.Item, error) {
	r.got = append(r.got, o)
	if r.fail == len(r.got) {
		return layer.Item{}, errors.New("synthetic: the Record refused")
	}
	return layer.Item{EvidenceID: "evr_" + o.Source[len(o.Source)-4:]}, nil
}

func entry(id string, status adapters.PostingStatus) adapters.LedgerEntry {
	return adapters.LedgerEntry{EntryID: id, AccountRef: "acc_1", TransactionRef: "TX1", EntryType: adapters.EntryDebit, AmountMinor: 5000, Currency: "NGN",
		PostingStatus: status, PostedAt: "2026-11-11T08:00:00Z", Version: 1}
}

func healthy() *ports {
	return &ports{
		ledger: func(context.Context, adapters.Scope, string) (adapters.LedgerRead, error) {
			return adapters.LedgerRead{Entries: []adapters.LedgerEntry{entry("e1", adapters.PostingPosted)}, Provenance: prov}, nil
		},
		sw: func(context.Context, adapters.Scope, string) (adapters.SwitchRead, error) {
			return adapters.SwitchRead{Record: adapters.SwitchRecord{SwitchRef: "sw_1", TransactionRef: "TX1", RawCode: "00", RawCodeLabel: adapters.LabelSynthetic,
				SemanticStatus: adapters.SwitchSuccess, IsTerminal: true, DestinationAck: true, ReceivedAt: "2026-11-11T08:00:05Z", RawPayloadHash: hash}, Provenance: prov}, nil
		},
		dest: func(context.Context, adapters.Scope, string) (adapters.DestinationRead, error) {
			return adapters.DestinationRead{Status: adapters.DestinationStatus{TransactionRef: "TX1", CreditState: adapters.CreditCredited, SettlementState: adapters.SettlementSettled,
				EffectiveAt: "2026-11-11T08:00:10Z", ObservedAt: "2026-11-11T08:59:00Z"}, Provenance: prov}, nil
		},
	}
}

func sources() portread.Sources {
	mk := func(id, fact string) portread.Source {
		return portread.Source{ID: id, Fact: fact, Authority: layer.AuthAuthoritative, Limit: 300 * time.Second, Sensitivity: "S3_financial_pii", ResourceKind: "fin.transaction"}
	}
	return portread.Sources{Primary: mk("fin.src.core_ledger", "debit_posted_or_reversed"), Switch: mk("fin.src.switch", "switch_processing_result"),
		Destination: mk("fin.src.destination", "beneficiary_credited")}
}

// finalSource is the finality source of the tests that set one (finality_test.go); a reader without it asks for none.
const finalSource = "acme.src.final"

// reader is the transaction read as the composition wires it (EVD-07 slice 2): the generic reader over the connector's TransactionSource over the three ports.
func reader(p *ports, rec *recorder) *portread.TransactionReader {
	s := sources()
	return &portread.TransactionReader{Source: synthetic_tushe.TransactionSource{Primary: p, Switch: p, Destination: p, PrimaryID: s.Primary.ID, SwitchID: s.Switch.ID, DestinationID: s.Destination.ID,
		FinalityID: finalSource}, Sources: s, Rec: rec, Clock: clock.NewManual(epoch), ReadBy: "TRUST", ReadTimeout: 5 * time.Second,
		DataSource: "stand-in", Synthetic: true}
}

func run(t *testing.T, r *portread.TransactionReader) ([]layer.Item, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return r.ReadTransaction(ctx, portScope, "corr_synthetic", "TX1")
}

func status(o layer.Observation) contracts.EnumsV1FactStatus {
	return layer.AssignStatus(o.Read, o.Src, epoch)
}

func TestEveryAnswerIsRecordedWithTheSessionsScopeAndThePacksDescriptor(t *testing.T) {
	p, rec := healthy(), &recorder{}
	items, err := run(t, reader(p, rec))
	if err != nil || len(items) != 3 || len(rec.got) != 3 {
		t.Fatalf("items %d, observations %d, err %v; want 3, 3, nil", len(items), len(rec.got), err)
	}
	wantClass := []string{"AUTHORITATIVE_FOR:debit_posted_or_reversed", "AUTHORITATIVE_FOR:switch_processing_result", "AUTHORITATIVE_FOR:beneficiary_credited"}
	for i, o := range rec.got {
		if o.TenantID != "ten_aa" || o.PrincipalScope != "usr_ab12" || o.CorrelationID != "corr_synthetic" || o.SourceRecordID != "TX1" || o.ReadBy != "TRUST" ||
			o.ResourceScope != "fin.transaction:TX1" || o.Sensitivity != "S3_financial_pii" || o.AuthorityClass != wantClass[i] || o.Src.SourceLimit != 300*time.Second {
			t.Errorf("observation %d: %+v", i, o)
		}
		if o.RawHash != hash || o.DataSource != "stand-in" || !o.Synthetic || o.NoBytes || o.Payload == nil {
			t.Errorf("observation %d provenance: raw %q source %q synthetic %v nobytes %v payload %v", i, o.RawHash, o.DataSource, o.Synthetic, o.NoBytes, o.Payload != nil)
		}
		if got := status(o); got != contracts.EnumsV1FactStatusKNOWN {
			t.Errorf("observation %d (%s): status %s, want KNOWN", i, o.Source, got)
		}
	}
	for i, s := range p.scopes {
		if s != scope {
			t.Errorf("port %s was called with scope %+v, want the session's %+v unchanged (INV-12)", p.calls[i], s, scope)
		}
	}
}

func TestNothingIsKnownFromAnAnswerThatCanStillChange(t *testing.T) {
	cases := map[string]func(*ports){
		"a pending posting": func(p *ports) {
			p.ledger = func(context.Context, adapters.Scope, string) (adapters.LedgerRead, error) {
				return adapters.LedgerRead{Entries: []adapters.LedgerEntry{entry("e1", adapters.PostingPending)}, Provenance: prov}, nil
			}
		},
		"an empty answer": func(p *ports) {
			p.ledger = func(context.Context, adapters.Scope, string) (adapters.LedgerRead, error) {
				return adapters.LedgerRead{Provenance: prov}, nil
			}
		},
		"a switch success that is not terminal": func(p *ports) {
			inner := p.sw
			p.sw = func(c context.Context, s adapters.Scope, r string) (adapters.SwitchRead, error) {
				got, err := inner(c, s, r)
				got.Record.IsTerminal = false
				return got, err
			}
		},
		"a switch status that is unknown": func(p *ports) {
			inner := p.sw
			p.sw = func(c context.Context, s adapters.Scope, r string) (adapters.SwitchRead, error) {
				got, err := inner(c, s, r)
				got.Record.SemanticStatus = adapters.SwitchUnknown
				return got, err
			}
		},
		"a credit that is pending": func(p *ports) {
			inner := p.dest
			p.dest = func(c context.Context, s adapters.Scope, r string) (adapters.DestinationRead, error) {
				got, err := inner(c, s, r)
				got.Status.CreditState = adapters.CreditPending
				return got, err
			}
		},
		"a reversal that is pending (A31)": func(p *ports) {
			inner := p.dest
			p.dest = func(c context.Context, s adapters.Scope, r string) (adapters.DestinationRead, error) {
				got, err := inner(c, s, r)
				got.Status.SettlementState = adapters.SettlementReversalPending
				return got, err
			}
		},
	}
	idx := map[string]int{"a pending posting": 0, "an empty answer": 0, "a switch success that is not terminal": 1, "a switch status that is unknown": 1,
		"a credit that is pending": 2, "a reversal that is pending (A31)": 2}
	for name, mutate := range cases {
		p, rec := healthy(), &recorder{}
		mutate(p)
		if _, err := run(t, withFinality(reader(p, rec))); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := status(rec.got[idx[name]]); got != contracts.EnumsV1FactStatusUNKNOWN {
			t.Errorf("%s: status %s, want UNKNOWN", name, got)
		}
		if got := status(rec.got[3]); strings.Contains(name, "A31") && got == contracts.EnumsV1FactStatusKNOWN { // A1250, A148: a state that can still change is not KNOWN in the finality item either
			t.Errorf("%s: the finality item is KNOWN", name)
		}
	}
}

func TestACorroboratingSourceNeverConfersKnown(t *testing.T) {
	p, rec := healthy(), &recorder{}
	r := reader(p, rec)
	r.Sources.Switch.Authority = layer.AuthCorroborating
	r.Sources.Switch.Fact = "beneficiary_credited"
	if _, err := run(t, r); err != nil {
		t.Fatal(err)
	}
	if rec.got[1].AuthorityClass != "CORROBORATING_FOR:beneficiary_credited" || status(rec.got[1]) != contracts.EnumsV1FactStatusUNKNOWN {
		t.Errorf("corroborating switch: class %q status %s", rec.got[1].AuthorityClass, status(rec.got[1]))
	}
}

func TestAPortThatFailsIsAnItemNotAnErrorAndTheOtherPortsAreStillRead(t *testing.T) {
	type failure struct {
		err      error
		want     contracts.EnumsV1FactStatus
		noBytes  bool
		wantHash string
	}
	for name, f := range map[string]failure{
		"a timeout":               {&adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "TIMEOUT"}, contracts.EnumsV1FactStatusUNAVAILABLE, true, ""},
		"a 503 with a body":       {&adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "503:UNAVAILABLE", RawHash: hash}, contracts.EnumsV1FactStatusUNAVAILABLE, false, hash},
		"a refused credential":    {&adapters.ReadError{Failure: adapters.ReadUnauthorized, RawCode: "403:FORBIDDEN", RawHash: hash}, contracts.EnumsV1FactStatusUNAUTHORIZED, false, hash},
		"a record not found":      {&adapters.ReadError{Failure: adapters.ReadNotFound, RawCode: "404:NOT_FOUND", RawHash: hash}, contracts.EnumsV1FactStatusUNKNOWN, false, hash},
		"a malformed answer":      {&adapters.ReadError{Failure: adapters.ReadMalformed, RawCode: "FIN:schema", RawHash: hash}, contracts.EnumsV1FactStatusUNKNOWN, false, hash},
		"an error nobody foresaw": {errors.New("synthetic: surprise"), contracts.EnumsV1FactStatusUNKNOWN, true, ""},
	} {
		p, rec := healthy(), &recorder{}
		p.sw = func(context.Context, adapters.Scope, string) (adapters.SwitchRead, error) {
			return adapters.SwitchRead{}, f.err
		}
		items, err := run(t, reader(p, rec))
		if err != nil || len(items) != 3 {
			t.Fatalf("%s: items %d err %v; want 3 items and no error", name, len(items), err)
		}
		o := rec.got[1]
		if got := status(o); got != f.want || o.NoBytes != f.noBytes || o.RawHash != f.wantHash || o.Payload != nil {
			t.Errorf("%s: status %s nobytes %v raw %q payload %v; want %s %v %q nil", name, got, o.NoBytes, o.RawHash, o.Payload != nil, f.want, f.noBytes, f.wantHash)
		}
		if o.DataSource != "stand-in" || !o.Synthetic {
			t.Errorf("%s: a failed read must still carry the reader's synthetic label (AGENT-25), got %q %v", name, o.DataSource, o.Synthetic)
		}
		if status(rec.got[0]) != contracts.EnumsV1FactStatusKNOWN || status(rec.got[2]) != contracts.EnumsV1FactStatusKNOWN {
			t.Errorf("%s: the ports that answered were not recorded as KNOWN", name)
		}
	}
}

func TestAnAnswerThatSaysUnavailableIsUnavailableAndNeverAnEmptyAnswer(t *testing.T) {
	p, rec := healthy(), &recorder{}
	p.ledger = func(context.Context, adapters.Scope, string) (adapters.LedgerRead, error) {
		return adapters.LedgerRead{Unavailable: true, Provenance: prov}, nil
	}
	p.dest = func(context.Context, adapters.Scope, string) (adapters.DestinationRead, error) {
		return adapters.DestinationRead{Unavailable: true}, nil // no usable provenance: no hash and an explicit no-bytes
	}
	if _, err := run(t, reader(p, rec)); err != nil {
		t.Fatal(err)
	}
	if o := rec.got[0]; status(o) != contracts.EnumsV1FactStatusUNAVAILABLE || o.RawHash != hash || o.NoBytes || o.Payload != nil {
		t.Errorf("ledger: %s raw %q nobytes %v", status(o), o.RawHash, o.NoBytes)
	}
	if o := rec.got[2]; status(o) != contracts.EnumsV1FactStatusUNAVAILABLE || o.RawHash != "" || !o.NoBytes {
		t.Errorf("destination: %s raw %q nobytes %v", status(o), o.RawHash, o.NoBytes)
	}
}

func TestAnAnswerTheReaderCannotUseIsUnknownAndKeepsNoPayload(t *testing.T) {
	cases := map[string]func(*ports){
		"an unlabelled provenance": func(p *ports) {
			inner := p.ledger
			p.ledger = func(c context.Context, s adapters.Scope, r string) (adapters.LedgerRead, error) {
				got, err := inner(c, s, r)
				got.Provenance = adapters.Provenance{RawHash: hash}
				return got, err
			}
		},
		"a switch record for another transaction": func(p *ports) {
			inner := p.sw
			p.sw = func(c context.Context, s adapters.Scope, r string) (adapters.SwitchRead, error) {
				got, err := inner(c, s, r)
				got.Record.TransactionRef = "TX2"
				return got, err
			}
		},
		"a destination time that does not parse": func(p *ports) {
			inner := p.dest
			p.dest = func(c context.Context, s adapters.Scope, r string) (adapters.DestinationRead, error) {
				got, err := inner(c, s, r)
				got.Status.EffectiveAt = "yesterday"
				return got, err
			}
		},
	}
	idx := map[string]int{"an unlabelled provenance": 0, "a switch record for another transaction": 1, "a destination time that does not parse": 2}
	for name, mutate := range cases {
		p, rec := healthy(), &recorder{}
		mutate(p)
		if _, err := run(t, reader(p, rec)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if o := rec.got[idx[name]]; status(o) != contracts.EnumsV1FactStatusUNKNOWN || o.Payload != nil || o.Read.Class != layer.ReadMalformed {
			t.Errorf("%s: status %s class %s payload %v; want UNKNOWN MALFORMED nil", name, status(o), o.Read.Class, o.Payload != nil)
		}
	}
}

func TestARequestOrConfigurationTheReaderRefusesReadsNothing(t *testing.T) {
	ctxNoDeadline := context.Background()
	bad := map[string]func(*portread.TransactionReader){
		"no read timeout":                 func(r *portread.TransactionReader) { r.ReadTimeout = 0 },
		"a read_by outside the list":      func(r *portread.TransactionReader) { r.ReadBy = "EVERYONE" },
		"no recorder":                     func(r *portread.TransactionReader) { r.Rec = nil },
		"a source with no freshness":      func(r *portread.TransactionReader) { r.Sources.Switch.Limit = 0 },
		"an authoritative source no fact": func(r *portread.TransactionReader) { r.Sources.Primary.Fact = "" },
		"a resource kind with a path":     func(r *portread.TransactionReader) { r.Sources.Primary.ResourceKind = "fin/transaction" },
		"a sensitivity off the shape":     func(r *portread.TransactionReader) { r.Sources.Destination.Sensitivity = "secret" },
	}
	for name, mutate := range bad {
		p, rec := healthy(), &recorder{}
		r := reader(p, rec)
		mutate(r)
		if _, err := run(t, r); err == nil || len(p.calls) != 0 {
			t.Errorf("%s: err %v, ports called %v; want an error and no read", name, err, p.calls)
		}
	}
	reqs := map[string]struct {
		ctx      context.Context
		scope    sourceread.Scope
		corr     string
		ref      string
		wantCall bool
	}{
		"no deadline":           {ctxNoDeadline, portScope, "corr_s", "TX1", false},
		"an empty tenant":       {nil, sourceread.Scope{PrincipalID: "usr_ab12"}, "corr_s", "TX1", false},
		"an empty principal":    {nil, sourceread.Scope{TenantID: "ten_aa"}, "corr_s", "TX1", false},
		"a principal off shape": {nil, sourceread.Scope{TenantID: "ten_aa", PrincipalID: "alice"}, "corr_s", "TX1", false},
		"a reference with a /":  {nil, portScope, "corr_s", "TX/1", false},
		"an empty reference":    {nil, portScope, "corr_s", "", false},
		"a huge reference":      {nil, portScope, "corr_s", strings.Repeat("A", 65), false},
		"no correlation id":     {nil, portScope, "", "TX1", false},
	}
	for name, q := range reqs {
		p, rec := healthy(), &recorder{}
		ctx := q.ctx
		if ctx == nil {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
		}
		if _, err := reader(p, rec).ReadTransaction(ctx, q.scope, q.corr, q.ref); err == nil || len(p.calls) != 0 || len(rec.got) != 0 {
			t.Errorf("%s: err %v, ports called %v, recorded %d; want an error and no read", name, err, p.calls, len(rec.got))
		}
	}
}

func TestEachPortCallGetsItsOwnDeadlineFromConfiguration(t *testing.T) {
	p, rec := healthy(), &recorder{}
	r := reader(p, rec)
	r.ReadTimeout = 2 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	parent, _ := ctx.Deadline()
	if _, err := r.ReadTransaction(ctx, portScope, "corr_synthetic", "TX1"); err != nil {
		t.Fatal(err)
	}
	if len(p.budgets) != 3 {
		t.Fatalf("%d calls with a deadline, want 3", len(p.budgets))
	}
	for i, d := range p.budgets {
		// the call's deadline is the configured two seconds from now, so it is minutes before the caller's own (no wall clock is read here)
		if parent.Sub(d) < 9*time.Minute {
			t.Errorf("call %d: deadline %v is not within the configured 2s of the call (parent deadline %v)", i, d, parent)
		}
	}
}

func TestWhenTheRecordRefusesNothingFurtherIsRead(t *testing.T) {
	p, rec := healthy(), &recorder{fail: 1}
	items, err := run(t, reader(p, rec))
	if err == nil || len(items) != 0 {
		t.Fatalf("err %v items %d; want the Record's error and no item", err, len(items))
	}
	if len(p.calls) != 1 || p.calls[0] != "ledger" {
		t.Errorf("ports called %v after a refused Record; want only the ledger (EC-E16)", p.calls)
	}
	p, rec = healthy(), &recorder{fail: 2}
	items, err = run(t, reader(p, rec))
	if err == nil || len(items) != 1 || len(p.calls) != 2 {
		t.Errorf("second record refused: err %v items %d calls %v; want the error, the first item, and no destination read", err, len(items), p.calls)
	}
}

// A706, A692, A665 (REQ-EVD, INV-19): the ledger payload carries version_token, the maximum entry version as a decimal string, and complete.
func TestTheLedgerPayloadCarriesTheMaximumEntryVersionAsItsToken(t *testing.T) {
	ledgerPayload := func(t *testing.T, read adapters.LedgerRead) map[string]any {
		t.Helper()
		p, rec := healthy(), &recorder{}
		p.ledger = func(context.Context, adapters.Scope, string) (adapters.LedgerRead, error) { return read, nil }
		if _, err := run(t, reader(p, rec)); err != nil {
			t.Fatal(err)
		}
		m, ok := rec.got[0].Payload.(map[string]any)
		if !ok {
			t.Fatalf("the payload is %T, want a map", rec.got[0].Payload)
		}
		return m
	}
	t.Run("the maximum is numeric, not lexical", func(t *testing.T) {
		a, b, c := entry("e1", adapters.PostingPosted), entry("e2", adapters.PostingPosted), entry("e3", adapters.PostingPosted)
		a.Version, b.Version, c.Version = 3, 12, 9
		m := ledgerPayload(t, adapters.LedgerRead{Entries: []adapters.LedgerEntry{a, b, c}, Provenance: prov})
		if m["version_token"] != "12" || m["complete"] != true {
			t.Errorf("version_token %#v complete %#v; want \"12\", true", m["version_token"], m["complete"])
		}
	})
	t.Run("an empty ledger stays an absence with no token", func(t *testing.T) {
		m := ledgerPayload(t, adapters.LedgerRead{Provenance: prov})
		if tok, has := m["version_token"]; has {
			t.Errorf("empty ledger carries version_token %#v; want none (INV-19)", tok)
		}
		if m["complete"] != true {
			t.Errorf("complete %#v; an answered read is complete", m["complete"])
		}
	})
	t.Run("an unavailable read has no payload and so no token", func(t *testing.T) {
		p, rec := healthy(), &recorder{}
		p.ledger = func(context.Context, adapters.Scope, string) (adapters.LedgerRead, error) {
			return adapters.LedgerRead{Unavailable: true, Provenance: prov}, nil
		}
		if _, err := run(t, reader(p, rec)); err != nil {
			t.Fatal(err)
		}
		if rec.got[0].Payload != nil {
			t.Errorf("unavailable ledger kept payload %#v", rec.got[0].Payload)
		}
	})
}

// A switch that answered "timed out" is a known observation: the rule set's EXECUTION_OUTCOME_UNKNOWN needs the switch KNOWN with that state, and the classification only escalates (INV-07, A1254).
func TestATimedOutSwitchAnswerIsKnown(t *testing.T) {
	p, rec := healthy(), &recorder{}
	inner := p.sw
	p.sw = func(c context.Context, s adapters.Scope, r string) (adapters.SwitchRead, error) {
		got, err := inner(c, s, r)
		got.Record.SemanticStatus, got.Record.IsTerminal, got.Record.DestinationAck = adapters.SwitchTimedOut, false, false
		return got, err
	}
	if _, err := run(t, withFinality(reader(p, rec))); err != nil {
		t.Fatal(err)
	}
	if got := status(rec.got[1]); got != contracts.EnumsV1FactStatusKNOWN {
		t.Errorf("a timed-out switch answer: status %s, want KNOWN", got)
	}
}

// A1342 (v2 of the entry): the four members of the original write ride on the sealed row of the entry that holds them, each only when the source held it, and every other row is as before.
func TestTheOriginalWriteMembersRideOnTheirOwnRowOnly(t *testing.T) {
	p, rec := healthy(), &recorder{}
	failed := entry("e1", adapters.PostingPosted)
	failed.OriginalKey, failed.OriginalCorrelation, failed.OriginalCapability, failed.OriginalTarget = "idk_v1_"+strings.Repeat("ab", 32), "corr_abc123", "zz.cap.original", "zz.thing:TX1"
	partial := entry("e2", adapters.PostingPosted)
	partial.OriginalKey = failed.OriginalKey
	p.ledger = func(context.Context, adapters.Scope, string) (adapters.LedgerRead, error) {
		return adapters.LedgerRead{Entries: []adapters.LedgerEntry{failed, partial, entry("e3", adapters.PostingPosted)}, Provenance: prov}, nil
	}
	if _, err := run(t, reader(p, rec)); err != nil {
		t.Fatal(err)
	}
	payload, _ := rec.got[0].Payload.(map[string]any)
	rows, _ := payload["entries"].([]any)
	if len(rows) != 3 {
		t.Fatalf("rows %d", len(rows))
	}
	has := func(i int) []string {
		row, _ := rows[i].(map[string]any)
		var names []string
		for _, n := range []string{"original_key", "original_correlation", "original_capability", "original_target"} {
			if _, ok := row[n]; ok {
				names = append(names, n)
			}
		}
		return names
	}
	if len(has(0)) != 4 || len(has(1)) != 1 || has(1)[0] != "original_key" || len(has(2)) != 0 {
		t.Fatalf("members per row: %v %v %v", has(0), has(1), has(2))
	}
}

type versionPort struct {
	token string
	err   error
	asked []string
}

func (v *versionPort) VersionToken(_ context.Context, _ sourceread.Scope, _ sourceread.Target, subjectRef string) (string, error) {
	v.asked = append(v.asked, subjectRef)
	return v.token, v.err
}

// A1425 (GW1; REQ-RES-001, REQ-EXE-004; INV-17, INV-19): with the optional version port, the primary payload's version token is the connector's own, taken as given, and the read is complete
// only for a valid answer; no answer or an empty token gives no token and an incomplete marker, so no grant can be issued from it. Without the port the payload is as before.
func TestThePrimaryPayloadCarriesTheConnectorsTokenOnlyForAValidAnswer(t *testing.T) {
	payloadWith := func(t *testing.T, v *versionPort) map[string]any {
		t.Helper()
		p, rec := healthy(), &recorder{}
		r := reader(p, rec)
		if v != nil {
			r.Versions = v
		}
		if _, err := run(t, r); err != nil {
			t.Fatal(err)
		}
		m, ok := rec.got[0].Payload.(map[string]any)
		if !ok {
			t.Fatalf("the payload is %T, want a map", rec.got[0].Payload)
		}
		return m
	}
	t.Run("the payload carries the connector's token as given, asked for the subject", func(t *testing.T) {
		v := &versionPort{token: "opaque-Token_1:x"}
		m := payloadWith(t, v)
		if m["version_token"] != "opaque-Token_1:x" || m["complete"] != true {
			t.Errorf("version_token %#v complete %#v; want the connector's token and true", m["version_token"], m["complete"])
		}
		if len(v.asked) != 1 || v.asked[0] != sources().Primary.ResourceKind+":TX1" {
			t.Errorf("the port was asked for %v, want the pack's kind and the transaction", v.asked)
		}
	})
	t.Run("no answer gives no token and an incomplete read", func(t *testing.T) {
		m := payloadWith(t, &versionPort{err: errors.New("synthetic: the target did not answer")})
		if tok, has := m["version_token"]; has || m["complete"] != false {
			t.Errorf("version_token %#v complete %#v; want no token and false (INV-19)", tok, m["complete"])
		}
	})
	t.Run("an empty token gives no token and an incomplete read", func(t *testing.T) {
		m := payloadWith(t, &versionPort{token: ""})
		if tok, has := m["version_token"]; has || m["complete"] != false {
			t.Errorf("version_token %#v complete %#v; want no token and false (INV-19)", tok, m["complete"])
		}
	})
	t.Run("without the port the token is the maximum entry version, as before", func(t *testing.T) {
		m := payloadWith(t, nil)
		if m["version_token"] != "1" || m["complete"] != true {
			t.Errorf("version_token %#v complete %#v; want \"1\", true", m["version_token"], m["complete"])
		}
	})
}

type tenantVersions struct{ tenant, ref string }

func (v *tenantVersions) VersionToken(_ context.Context, tenant, ref string) (string, error) {
	v.tenant, v.ref = tenant, ref
	return "opaque", nil
}

func TestTheScopedVersionsAskTheConnectorAsTheSessionsTenant(t *testing.T) { // A1425; INV-12
	c := &tenantVersions{}
	tok, err := portread.ScopedVersions{Connector: c}.VersionToken(context.Background(), portScope, sourceread.Target{}, "x.thing:T1")
	if err != nil || tok != "opaque" || c.tenant != "ten_aa" || c.ref != "x.thing:T1" {
		t.Fatalf("token %q err %v tenant %q ref %q", tok, err, c.tenant, c.ref)
	}
	if _, err := (portread.ScopedVersions{}).VersionToken(context.Background(), portScope, sourceread.Target{}, "x.thing:T1"); err == nil {
		t.Error("no connector gave a token")
	}
}
