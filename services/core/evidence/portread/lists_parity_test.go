package portread_test

// EVD-07 slice 4: the reader over the generic port records what the reader over the adapter-typed ports records, item for item and byte for byte, and names the same epoch (INV-19, INV-21;
// REQ-CTX-001). Both read the same fakes; caseLister says what the connector's side of the port has to do. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

type caseLister struct {
	kind  string // of the first list; the other is the second
	cases adapters.Case
	notes adapters.CaseRecords
}

func instant(texts ...string) (latest time.Time) {
	for _, s := range texts {
		at, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return time.Time{}
		}
		if at.After(latest) {
			latest = at
		}
	}
	return latest
}

func (l caseLister) List(ctx context.Context, s sourceread.Scope, q sourceread.ListRequest) (sourceread.List, error) {
	row := func(v map[string]any) json.RawMessage {
		b, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		return b
	}
	label := func(h string) sourceread.Provenance {
		return sourceread.Provenance{RawHash: h, DataSource: "stand-in", Synthetic: true}
	}
	if q.Target.ResourceKind == l.kind {
		p, err := l.cases.FindCases(ctx, adapters.CaseQuery{TenantID: s.TenantID, PrincipalID: s.PrincipalID, TransactionRef: q.SubjectRef})
		if err != nil {
			return sourceread.List{}, err
		}
		out := sourceread.List{Provenance: label(p.RawHash), Complete: p.Complete, NextCursor: p.NextCursor}
		for _, c := range p.Items {
			out.Records = append(out.Records, sourceread.Listed{ID: c.CaseID, SubjectRef: c.TransactionRef, TenantID: c.TenantID, PrincipalID: c.PrincipalID, Status: c.Status, Epoch: c.Epoch, At: instant(c.CreatedAt),
				Row: row(map[string]any{"case_id": c.CaseID, "reference": c.Reference, "status": c.Status, "owner_queue": c.OwnerQueue, "priority": c.Priority, "transaction_ref": c.TransactionRef,
					"reason_code": c.ReasonCode, "created_by_intent": c.CreatedByIntent, "epoch": c.Epoch, "created_at": c.CreatedAt})})
		}
		return out, nil
	}
	p, err := l.notes.FindComplaints(ctx, adapters.RecordQuery{TenantID: s.TenantID, CaseID: q.SubjectRef})
	if err != nil {
		return sourceread.List{}, err
	}
	out := sourceread.List{Provenance: label(p.RawHash), Complete: p.Complete, NextCursor: p.NextCursor}
	for _, c := range p.Items {
		out.Records = append(out.Records, sourceread.Listed{ID: c.ComplaintRef, SubjectRef: c.CaseID, TenantID: c.TenantID, At: instant(c.ClockStartedAt, c.LoggedAt),
			Row: row(map[string]any{"complaint_ref": c.ComplaintRef, "case_id": c.CaseID, "logged_at": c.LoggedAt, "clock_started_at": c.ClockStartedAt})})
	}
	return out, nil
}

// generic is the same reader over the generic port, with a recorder of its own.
func (g *csRig) generic() (*portread.ListReader, *recorder) {
	rec := &recorder{}
	return &portread.ListReader{Source: caseLister{g.r.CaseSources.Case.ResourceKind, g.cases, g.records}, Sources: portread.ListSources{Subject: g.r.CaseSources.Case, Attached: g.r.CaseSources.Complaint}, Rec: rec, Clock: g.r.Clock,
		ReadBy: g.r.ReadBy, ReadTimeout: g.r.ReadTimeout, MaxPayloadBytes: g.r.MaxPayloadBytes, DataSource: g.r.DataSource, Synthetic: g.r.Synthetic, SubjectKind: g.r.SubjectKind}, rec
}

func shown(o layer.Observation) string {
	body := "none"
	if o.Payload != nil {
		b, err := crypto.CanonicalJSON(o.Payload) // the bytes the Builder seals
		if err != nil {
			return "not canonical: " + err.Error()
		}
		body = string(b)
	}
	o.Payload = nil
	return fmt.Sprintf("%+v %s", o, body)
}

func TestTheGenericReaderRecordsAndNamesWhatTheTypedOneDoes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		pick := func(name string, usual string, others ...string) string { // mostly the usual value, so that most lists are usable
			if rapid.IntRange(0, 11).Draw(t, name+"?") > 0 {
				return usual
			}
			return rapid.SampledFrom(others).Draw(t, name)
		}
		var cases []adapters.CaseRecord
		for i := range rapid.IntRange(0, 4).Draw(t, "cases") {
			c := csCase(pick("id", fmt.Sprintf("c%d", 9-i), "c9", "", "c 1"))
			c.TenantID, c.PrincipalID, c.TransactionRef = pick("tenant", "ten_aa", "ten_bb"), pick("principal", "usr_ab12", "usr_zz99", ""), pick("ref", "TX1", "TX2", "")
			c.Status = pick("status", rapid.SampledFrom([]string{"OPEN", "ROUTED", "CLOSED", "Done"}).Draw(t, "word"), "")
			c.CreatedAt = pick("at", rapid.SampledFrom([]string{"2026-11-11T08:00:00Z", "2026-11-11T10:00:00+01:00", "2026-11-12T00:00:00.5Z"}).Draw(t, "time"), "soon", "2026-11-11T08:00:00")
			c.Epoch, c.Reference = rapid.SampledFrom([]int64{0, 1, 2, 7, 1<<31 - 2, 1<<31 - 1, -3}).Draw(t, "epoch"), rapid.SampledFrom([]string{"R-1", "a <b> & \"c\"", "é\u2028"}).Draw(t, "text")
			cases = append(cases, c)
		}
		page := csCasePage(pick("whole", "y", "n") == "y", cases...)
		page.NextCursor = pick("cursor", page.NextCursor, "", "x")
		page.RawHash = pick("hash", hash, "", "nope")
		notes := map[string]adapters.ComplaintPage{}
		for _, c := range cases {
			p := csComplaintPage(pick("notes whole", "y", "n") == "y")
			for i := range rapid.IntRange(0, 3).Draw(t, "notes") {
				n := csComplaint(pick("note", fmt.Sprintf("cmp_%d", 5-i), "cmp_5", ""), pick("of", c.CaseID, "c0"))
				n.TenantID, n.LoggedAt, n.ClockStartedAt = pick("note tenant", "ten_aa", "ten_bb"), pick("logged", n.LoggedAt, "soon", "2026-12-01T00:00:00Z"), pick("started", n.ClockStartedAt, "", "2026-12-02T00:00:00Z")
				p.Items = append(p.Items, n)
			}
			notes[c.CaseID] = p
		}
		failed := pick("fails", "", "cases", "notes")
		g := csNew()
		g.r.MaxPayloadBytes = rapid.SampledFrom([]int{1 << 20, 1 << 20, 300, 60}).Draw(t, "limit")
		g.cases.find = func(adapters.CaseQuery) (adapters.CasePage, error) {
			if failed == "cases" {
				return adapters.CasePage{}, &adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "503", RawHash: hash}
			}
			return page, nil
		}
		g.records.find = func(q adapters.RecordQuery) (adapters.ComplaintPage, error) {
			if failed == "notes" {
				return adapters.ComplaintPage{}, &adapters.ReadError{Failure: adapters.ReadUnavailable, RawCode: "TIMEOUT"}
			}
			return notes[q.CaseID], nil
		}
		mine, rec := g.generic()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_, wantErr := g.r.ReadCases(ctx, scope, "corr_synthetic", "TX1")
		_, gotErr := mine.ReadLists(ctx, sourceread.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}, "corr_synthetic", "TX1")
		if wantErr != nil || gotErr != nil || len(rec.got) != len(g.rec.got) {
			t.Fatalf("recorded %d (%v), the typed reader %d (%v)", len(rec.got), gotErr, len(g.rec.got), wantErr)
		}
		for i := range rec.got {
			if got, want := shown(rec.got[i]), shown(g.rec.got[i]); got != want {
				t.Fatalf("item %d:\n got %s\nwant %s", i, got, want)
			}
		}
		for _, declared := range [][]string{nil, {}, {"Done", "CLOSED"}} {
			typed, other := g.r, mine
			if declared != nil {
				typed, other = typed.WithTerminalStatuses(declared), other.WithTerminalStatuses(declared)
			}
			want, wantErr := typed.NextEpoch(ctx, scope, "TX1")
			got, gotErr := other.NextEpoch(ctx, sourceread.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}, "TX1")
			if got != want || gotErr != wantErr {
				t.Fatalf("statuses %q: epoch %d (%v), the typed reader %d (%v)", declared, got, gotErr, want, wantErr)
			}
		}
	})
}
