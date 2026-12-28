package notices_test

// OUT-04 (REQ-API-008, REQ-CTX-007; INV-12, INV-14, INV-19; EC-S21): what a notice names, bound to its source's own configuration. All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/notices"
)

const config = `{"sources":[{"source":"syn.src.one","tenant_id":"ten_aa","subject_member":"thing_ref","subject_kind":"syn.thing"},{"source":"syn.src.two","tenant_id":"ten_bb","subject_member":"item","subject_kind":"syn.other"}]}`

const body = `{"schema_version":"1.0","source":"syn.src.one","event_id":"evt-1","delivery_id":"d1","sequence":4,"event_type":"thing.changed","occurred_at":"2026-12-09T09:00:00+01:00","payload":{"thing_ref":"A-1","tenant_id":"ten_bb","state":"DONE"}}`

func TestOUT04ANoticeNamesItsSubjectAndItsSourceNamesTheTenant(t *testing.T) {
	s, err := notices.ReadSources([]byte(config))
	if err != nil {
		t.Fatal(err)
	}
	got, misfit := s.Read(notices.Delivery{Body: []byte(body), Hash: "sha256:x"})
	want := notices.Notice{TenantID: "ten_aa", Source: "syn.src.one", EventID: "evt-1", EventType: "thing.changed", OccurredAt: time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC), SubjectRef: "syn.thing:A-1", BodyHash: "sha256:x"}
	if misfit != "" || got != want {
		t.Errorf("%+v, %q; want %+v", got, misfit, want)
	}
}

func TestOUT04AMisfitIsNamedByAFixedWord(t *testing.T) {
	s, err := notices.ReadSources([]byte(config))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		from, to string
		want     notices.Misfit
	}{
		{body, ``, notices.NotTheContract}, {body, `[]`, notices.NotTheContract}, {body, body + body, notices.NotTheContract},
		{`"sequence":4`, `"stranger":4`, notices.NotTheContract},
		{`"schema_version":"1.0"`, `"schema_version":"2.0"`, notices.NotTheContract},
		{`"evt-1"`, `""`, notices.NotTheContract}, {`"evt-1"`, `"a b"`, notices.NotTheContract}, {`"evt-1"`, `"a\u0000"`, notices.NotTheContract}, {`"evt-1"`, `"` + strings.Repeat("e", 129) + `"`, notices.NotTheContract},
		{`"thing.changed"`, `"Thing changed"`, notices.NotTheContract},
		{`2026-12-09T09:00:00+01:00`, `2026-12-09`, notices.NotTheContract},
		{`"syn.src.one"`, `"syn.src.three"`, notices.UnknownSource},
		{`"syn.src.one"`, `"syn.src.two"`, notices.NoReference}, // bound to a member this body has not
		{`"A-1"`, `17`, notices.NoReference}, {`"A-1"`, `null`, notices.NoReference}, {`"A-1"`, `""`, notices.NoReference}, {`"A-1"`, `"a:b"`, notices.NoReference}, {`"A-1"`, `"` + strings.Repeat("a", 65) + `"`, notices.NoReference},
	} {
		b := strings.Replace(body, tc.from, tc.to, 1)
		if got, misfit := s.Read(notices.Delivery{Body: []byte(b)}); misfit != tc.want || got != (notices.Notice{}) {
			t.Errorf("%s to %.40s: %+v, %q; want %q", tc.from, tc.to, got, misfit, tc.want)
		}
	}
	if _, misfit := s.Read(notices.Delivery{Body: []byte(strings.Replace(body, `"evt-1"`, `"`+strings.Repeat("e", 128)+`"`, 1))}); misfit != "" {
		t.Errorf("the longest id: %q", misfit)
	}
}

func TestOUT04SourcesAreBoundOnceAndWhole(t *testing.T) {
	for _, tc := range [][2]string{
		{config, ``}, {config, `{}`}, {config, `{"sources":[]}`}, {config, config + "{}"}, {`"source":"syn.src.two"`, `"source":"syn.src.one"`}, {`"source":"syn.src.two"`, `"source":"two"`},
		{`"tenant_id":"ten_bb"`, `"tenant_id":""`}, {`"subject_member":"item"`, `"subject_member":""`}, {`"subject_kind":"syn.other"`, `"subject_kind":"other"`}, {`"subject_member":"item"`, `"subject_member":"item","extra":1`},
	} {
		if s, err := notices.ReadSources([]byte(strings.Replace(config, tc[0], tc[1], 1))); !errors.Is(err, notices.ErrSources) || s != nil {
			t.Errorf("%s: %v, %v", tc[1], s, err)
		}
	}
}
