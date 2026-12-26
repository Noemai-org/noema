package synthetic_tushe_test

// EVD-07 slice 2 (A1766, A1800, A1250, A1252, A1254, A148, A706, A1342, A1353; REQ-CTX-001, REQ-CTX-002; INV-12, INV-19, AGENT-25): the three read ports behind the generic evidence port. The
// payloads are written out in full: they are the bytes the sealed evidence held before the port, and a changed byte is a changed digest. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

const (
	tsLedger, tsSwitch, tsDest, tsFinal = "acme.src.ledger", "acme.src.switch", "acme.src.destination", "acme.src.finality"
	tsRef                               = "acme.transaction:TX1"
)

var (
	tsKey   = "idk_v1_" + strings.Repeat("0a", 32)
	tsHash  = "sha256:" + strings.Repeat("ab", 32)
	tsProv  = adapters.Provenance{RawHash: tsHash, DataSource: "stand-in", Synthetic: true}
	tsScope = sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab12"}
)

// tsPorts answers the three ports with fixed answers and keeps what it was asked.
type tsPorts struct {
	ledger adapters.LedgerRead
	sw     adapters.SwitchRead
	dest   adapters.DestinationRead
	err    error
	asked  []string
}

func (p *tsPorts) ask(port string, s adapters.Scope, ref string) {
	p.asked = append(p.asked, strings.Join([]string{port, s.TenantID, s.PrincipalID, ref}, " "))
}
func (p *tsPorts) LedgerEntries(_ context.Context, s adapters.Scope, ref string) (adapters.LedgerRead, error) {
	p.ask("ledger", s, ref)
	return p.ledger, p.err
}
func (p *tsPorts) SwitchStatus(_ context.Context, s adapters.Scope, ref string) (adapters.SwitchRead, error) {
	p.ask("switch", s, ref)
	return p.sw, p.err
}
func (p *tsPorts) DestinationStatus(_ context.Context, s adapters.Scope, ref string) (adapters.DestinationRead, error) {
	p.ask("destination", s, ref)
	return p.dest, p.err
}

func tsEntry(id, posted string, version int64, status adapters.PostingStatus) adapters.LedgerEntry {
	return adapters.LedgerEntry{EntryID: id, AccountRef: "acc_1", TransactionRef: "TX1", EntryType: adapters.EntryDebit, AmountMinor: 9007199254740991, Currency: "NGN", PostingStatus: status,
		PostedAt: posted, Version: version}
}

func sound() *tsPorts {
	second := tsEntry("e2", "2026-11-11T08:00:05+01:00", 11, adapters.PostingPosted)
	second.OriginalKey, second.OriginalCorrelation, second.OriginalCapability, second.OriginalTarget, second.Finality = tsKey, "corr_11", "acme.cap.x", "acme.transaction:TX0", adapters.FinalityIrrevocable
	first := tsEntry("e1", "2026-11-11T08:00:00Z", 9, adapters.PostingPosted)
	first.Finality = "SOMETHING_ELSE" // not one of the three words: the same as none (A1353)
	return &tsPorts{ledger: adapters.LedgerRead{Entries: []adapters.LedgerEntry{second, first}, Provenance: tsProv},
		sw: adapters.SwitchRead{Record: adapters.SwitchRecord{SwitchRef: "sw_1", TransactionRef: "TX1", RawCode: "0<0>&", RawCodeLabel: adapters.LabelSynthetic, SemanticStatus: adapters.SwitchSuccess,
			IsTerminal: true, DestinationAck: true, ReceivedAt: "2026-11-11T08:00:05Z", RawPayloadHash: tsHash}, Provenance: tsProv},
		dest: adapters.DestinationRead{Status: adapters.DestinationStatus{TransactionRef: "TX1", CreditState: adapters.CreditCredited, SettlementState: adapters.SettlementSettled,
			EffectiveAt: "2026-11-11T08:00:10Z", ObservedAt: "2026-11-11T08:59:00Z"}, Provenance: tsProv}}
}

func tsSource(p *tsPorts) synthetic_tushe.TransactionSource {
	return synthetic_tushe.TransactionSource{Primary: p, Switch: p, Destination: p, PrimaryID: tsLedger, SwitchID: tsSwitch, DestinationID: tsDest, FinalityID: tsFinal}
}

func tsReq(fills ...string) sourceread.Request {
	return sourceread.Request{Target: sourceread.Target{Source: fills[0], ResourceKind: "acme.transaction"}, SubjectRef: tsRef, Fills: fills}
}

var tsReads = [][]string{{tsLedger}, {tsSwitch}, {tsDest, tsFinal}}

func TestTheTransactionSourceGivesTheSameBytesAsBeforeThePort(t *testing.T) {
	p := sound()
	for i, want := range []struct {
		body string
		at   time.Time
	}{
		{`{"complete":true,"entries":[{"account_ref":"acc_1","amount_minor":9007199254740991,"currency":"NGN","entry_id":"e1","entry_type":"DEBIT","posted_at":"2026-11-11T08:00:00Z",` +
			`"posting_status":"POSTED","version":9},{"account_ref":"acc_1","amount_minor":9007199254740991,"currency":"NGN","entry_id":"e2","entry_type":"DEBIT","finality":"IRREVOCABLE",` +
			`"original_capability":"acme.cap.x","original_correlation":"corr_11","original_key":"` + tsKey + `","original_target":"acme.transaction:TX0","posted_at":"2026-11-11T08:00:05+01:00",` +
			`"posting_status":"POSTED","version":11}],"transaction_ref":"TX1","version_token":"11"}`, time.Date(2026, 11, 11, 8, 0, 0, 0, time.UTC)},
		{`{"destination_ack":true,"is_terminal":true,"raw_code":"0<0>&","raw_code_label":"SYNTHETIC","raw_payload_hash":"` + tsHash +
			`","received_at":"2026-11-11T08:00:05Z","semantic_status":"SUCCESS","switch_ref":"sw_1","transaction_ref":"TX1"}`, time.Date(2026, 11, 11, 8, 0, 5, 0, time.UTC)},
		{`{"credit_state":"CREDITED","effective_at":"2026-11-11T08:00:10Z","observed_at":"2026-11-11T08:59:00Z","settlement_state":"SETTLED","transaction_ref":"TX1"}`,
			time.Date(2026, 11, 11, 8, 0, 10, 0, time.UTC)},
	} {
		req := tsReq(tsReads[i]...)
		ans, err := tsSource(p).Read(t.Context(), tsScope, req)
		if err != nil || sourceread.Check(req, ans) != nil {
			t.Fatalf("%v: %v, %v", tsReads[i], err, sourceread.Check(req, ans))
		}
		if (ans.Provenance != sourceread.Provenance{RawHash: tsHash, DataSource: "stand-in", Synthetic: true}) {
			t.Errorf("%v: provenance %+v", tsReads[i], ans.Provenance)
		}
		for _, o := range ans.Observations {
			got, err := crypto.CanonicalJSON(o.Payload)
			if err != nil || string(got) != want.body {
				t.Errorf("%s:\n got %s (%v)\nwant %s", o.Source, got, err, want.body)
			}
			if !o.Final || !o.Complete || !o.EffectiveAt.Equal(want.at) {
				t.Errorf("%s: final %v, complete %v, at %v", o.Source, o.Final, o.Complete, o.EffectiveAt)
			}
		}
	}
	if want := []string{"ledger ten_aa usr_ab12 TX1", "switch ten_aa usr_ab12 TX1", "destination ten_aa usr_ab12 TX1"}; !reflect.DeepEqual(p.asked, want) {
		t.Errorf("asked %q, want one read each with the session's scope (INV-12, A1250)", p.asked)
	}
}

func finals(t *testing.T, p *tsPorts, fills ...string) []bool {
	t.Helper()
	ans, err := tsSource(p).Read(t.Context(), tsScope, tsReq(fills...))
	if err != nil {
		t.Fatalf("%v: %v", fills, err)
	}
	var out []bool
	for _, o := range ans.Observations {
		out = append(out, o.Final)
	}
	return out
}

// Final is this connector's judgement, state by state (A148, A1254): what can still change is not final, whatever flag stands beside it.
func TestWhatCanStillChangeIsNotFinal(t *testing.T) {
	for _, c := range []struct {
		status    adapters.SwitchSemanticStatus
		terminal  bool
		wantFinal bool
	}{{adapters.SwitchSuccess, true, true}, {adapters.SwitchSuccess, false, false}, {adapters.SwitchAccepted, true, true}, {adapters.SwitchAccepted, false, false}, {adapters.SwitchRejected, true, true},
		{adapters.SwitchTimedOut, false, true}, {adapters.SwitchUnknown, true, false}, {adapters.SwitchPending, false, false}, {adapters.SwitchPending, true, false}} {
		p := sound()
		p.sw.Record.SemanticStatus, p.sw.Record.IsTerminal = c.status, c.terminal
		if got := finals(t, p, tsSwitch); !reflect.DeepEqual(got, []bool{c.wantFinal}) {
			t.Errorf("switch %s, terminal %v: final %v, want %v", c.status, c.terminal, got, c.wantFinal)
		}
	}
	settled := map[adapters.SettlementState]bool{adapters.SettlementNotRequired: true, adapters.SettlementSettled: true, adapters.SettlementFailed: true, adapters.SettlementReversed: true,
		adapters.SettlementPending: false, adapters.SettlementReversalPending: false, adapters.SettlementUnknown: false}
	credited := map[adapters.CreditState]bool{adapters.CreditNotApplicable: true, adapters.CreditCredited: true, adapters.CreditNotCredited: true, adapters.CreditPending: false, adapters.CreditUnknown: false}
	for ss, sf := range settled {
		for cs, cf := range credited {
			p := sound()
			p.dest.Status.SettlementState, p.dest.Status.CreditState = ss, cs
			if got, want := finals(t, p, tsDest, tsFinal), []bool{sf && cf, sf}; !reflect.DeepEqual(got, want) {
				t.Errorf("%s, %s: final %v, want %v", cs, ss, got, want)
			}
		}
	}
	p := sound()
	p.ledger.Entries = append(p.ledger.Entries, tsEntry("e3", "2026-11-11T09:00:00Z", 1, adapters.PostingPending))
	if got := finals(t, p, tsLedger); got[0] {
		t.Error("a ledger with a pending posting is final")
	}
}

// An empty ledger is an absence, never a fact (INV-19): not final, no time of its own, no token.
func TestAnEmptyLedgerIsNoFact(t *testing.T) {
	p := sound()
	p.ledger.Entries = nil
	ans, err := tsSource(p).Read(t.Context(), tsScope, tsReq(tsLedger))
	if err != nil || len(ans.Observations) != 1 {
		t.Fatalf("%+v, %v", ans, err)
	}
	o := ans.Observations[0]
	if got, _ := crypto.CanonicalJSON(o.Payload); o.Final || !o.Complete || !o.EffectiveAt.IsZero() || string(got) != `{"complete":true,"entries":[],"transaction_ref":"TX1"}` {
		t.Errorf("%+v %s", o, got)
	}
}

func TestAnAnswerThatCannotBeUsedIsAFailureWithTheHashOfItsBytes(t *testing.T) {
	broken := adapters.Provenance{RawHash: tsHash} // no label: its hash vouches for nothing
	for name, c := range map[string]struct {
		edit    func(*tsPorts)
		failure sourceread.ReadFailure
		hash    string
	}{
		"unavailable": {func(p *tsPorts) { p.ledger.Unavailable, p.sw.Unavailable, p.dest.Unavailable = true, true, true }, sourceread.FailureUnavailable, tsHash},
		"unavailable and not labelled": {func(p *tsPorts) {
			p.ledger, p.sw, p.dest = adapters.LedgerRead{Unavailable: true, Provenance: broken}, adapters.SwitchRead{Unavailable: true, Provenance: broken}, adapters.DestinationRead{Unavailable: true, Provenance: broken}
		}, sourceread.FailureUnavailable, ""},
		"a time that does not parse": {func(p *tsPorts) {
			p.ledger.Entries[0].PostedAt, p.sw.Record.ReceivedAt, p.dest.Status.EffectiveAt = "yesterday", "yesterday", "yesterday"
		}, sourceread.FailureMalformed, tsHash},
		"a word that is not in the list": {func(p *tsPorts) {
			p.ledger.Entries[0].EntryType, p.sw.Record.SemanticStatus, p.dest.Status.CreditState = "GIFT", "FINE", "FINE"
		}, sourceread.FailureMalformed, tsHash},
	} {
		for _, fills := range tsReads {
			p := sound()
			c.edit(p)
			_, err := tsSource(p).Read(t.Context(), tsScope, tsReq(fills...))
			if re := sourceread.ErrorOf(err); re == nil || re.Failure != c.failure || re.RawHash != c.hash {
				t.Errorf("%s, %v: %v (%+v)", name, fills, err, re)
			}
		}
	}
	p := sound()
	p.ledger.Entries[1].TransactionRef, p.sw.Record.TransactionRef, p.dest.Status.TransactionRef = "TX2", "TX2", "TX2"
	for _, fills := range tsReads {
		if _, err := tsSource(p).Read(t.Context(), tsScope, tsReq(fills...)); sourceread.ErrorOf(err) == nil || sourceread.ErrorOf(err).Failure != sourceread.FailureMalformed {
			t.Errorf("another transaction's record, %v: %v", fills, err)
		}
	}
	p = sound()
	p.err = &adapters.ReadError{Failure: adapters.ReadNotFound, RawHash: tsHash}
	for _, fills := range tsReads {
		if _, err := tsSource(p).Read(t.Context(), tsScope, tsReq(fills...)); !errors.Is(err, p.err) {
			t.Errorf("%v: %v, want the port's own error", fills, err)
		}
	}
}

func TestARequestThisSourceCannotAnswerReachesNoPort(t *testing.T) {
	for name, c := range map[string]struct {
		scope sourceread.Scope
		req   sourceread.Request
		cut   func(*synthetic_tushe.TransactionSource)
	}{
		"no tenant":                       {scope: sourceread.Scope{PrincipalID: "usr_ab12"}, req: tsReq(tsLedger)},
		"no principal":                    {scope: sourceread.Scope{TenantID: "ten_aa"}, req: tsReq(tsLedger)},
		"another source":                  {scope: tsScope, req: tsReq("acme.src.other")},
		"a subject of another kind":       {scope: tsScope, req: sourceread.Request{Target: sourceread.Target{Source: tsLedger, ResourceKind: "acme.transaction"}, SubjectRef: "acme.other:TX1", Fills: []string{tsLedger}}},
		"the ledger filling two":          {scope: tsScope, req: tsReq(tsLedger, tsSwitch)},
		"the switch filling another":      {scope: tsScope, req: sourceread.Request{Target: sourceread.Target{Source: tsSwitch, ResourceKind: "acme.transaction"}, SubjectRef: tsRef, Fills: []string{tsFinal}}},
		"the destination filling another": {scope: tsScope, req: tsReq(tsDest, tsLedger)},
		"no finality source":              {scope: tsScope, req: tsReq(tsDest, tsFinal), cut: func(s *synthetic_tushe.TransactionSource) { s.FinalityID = "" }},
		"no ledger port":                  {scope: tsScope, req: tsReq(tsLedger), cut: func(s *synthetic_tushe.TransactionSource) { s.Primary = nil }},
	} {
		p := sound()
		s := tsSource(p)
		if c.cut != nil {
			c.cut(&s)
		}
		_, err := s.Read(t.Context(), c.scope, c.req)
		if re := sourceread.ErrorOf(err); re == nil || re.Failure != sourceread.FailureInvalid || len(p.asked) != 0 {
			t.Errorf("%s: %v, asked %q", name, err, p.asked)
		}
	}
}
