// Package notices reads what a delivered notice names: the source it says it is from, its id and the subject it is about (OUT-04; REQ-API-008, REQ-CTX-007; INV-12, INV-14, INV-19, INV-20; EC-S21). A notice
// is a hint to read the source again and never a fact: nothing a payload says is returned but the one member the source's configuration names as its reference. The tenant is the configured one of the source,
// so a notice cannot choose it.
//
// May import: the standard library, internal/contracts, evidence/noticerelay. Must never: write, decide, or return a payload's value, whatever it says.
package notices

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/noticerelay"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// Relay is the relay's client; Settings are its settings.
type (
	Relay    = noticerelay.Client
	Settings = noticerelay.Config
	Delivery = noticerelay.Delivery
)

// NewRelay makes the client.
func NewRelay(s Settings) (*Relay, error) { return noticerelay.New(s) }

// The failures of a pull.
var (
	ErrTooLarge = noticerelay.ErrTooLarge
	ErrRefused  = noticerelay.ErrRefused
	ErrAnswer   = noticerelay.ErrAnswer
)

// ErrSources: the sources' configuration cannot be used.
var ErrSources = errors.New("notices: the sources need, each once, a source, a tenant, the payload member that holds the reference and the kind of the subject")

// Source binds one source to one tenant, and says where its notices name their subject. It is deployment configuration: no source, member or kind is named in code.
type Source struct {
	Source        string `json:"source"`
	TenantID      string `json:"tenant_id"`
	SubjectMember string `json:"subject_member"`
	SubjectKind   string `json:"subject_kind"`
}

// Sources are the configured sources by their id.
type Sources map[string]Source

var (
	sourceRe  = regexp.MustCompile(`\A[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+\z`)
	tenantRe  = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	memberRe  = regexp.MustCompile(`\A[a-z][a-z0-9_]{0,63}\z`)
	kindRe    = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*\z`)
	refRe     = regexp.MustCompile(`\A[A-Za-z0-9_.-]{1,64}\z`)
	eventIDRe = regexp.MustCompile(`\A[\x21-\x7e]{1,128}\z`) // the contract's length; a character no store or log can hold as it is has no place in an id
	typeRe    = regexp.MustCompile(`\A[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*\z`)
	versionRe = regexp.MustCompile(`\A1\.[0-9]+\z`)
)

// ReadSources reads the configuration: an object with one list, `sources`. An unknown member, a repeat or an empty list is refused.
func ReadSources(raw []byte) (Sources, error) {
	var doc struct {
		Sources []Source `json:"sources"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&doc) != nil || len(doc.Sources) == 0 {
		return nil, ErrSources
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, ErrSources
	}
	out := Sources{}
	for _, s := range doc.Sources {
		if _, twice := out[s.Source]; twice || !sourceRe.MatchString(s.Source) || !tenantRe.MatchString(s.TenantID) || !memberRe.MatchString(s.SubjectMember) || !kindRe.MatchString(s.SubjectKind) {
			return nil, ErrSources
		}
		out[s.Source] = s
	}
	return out, nil
}

// Notice is what a delivery names.
type Notice struct {
	TenantID   string
	Source     string
	EventID    string
	EventType  string
	OccurredAt time.Time
	SubjectRef string
	BodyHash   string
}

// Misfit says why a delivery was not taken. It is a fixed word, never a value of the delivery.
type Misfit string

// The misfits.
const (
	NotTheContract Misfit = "NOT_THE_CONTRACT"
	UnknownSource  Misfit = "UNKNOWN_SOURCE"
	NoReference    Misfit = "NO_REFERENCE"
)

// Read gives the notice of a delivery, or the reason it is none. A misfit is not an error of the caller: it is counted and the next delivery is read.
func (s Sources) Read(d Delivery) (Notice, Misfit) {
	var e contracts.InboundEventV1
	if json.Unmarshal(d.Body, &e) != nil || !versionRe.MatchString(string(e.SchemaVersion)) || !eventIDRe.MatchString(e.EventId) || !typeRe.MatchString(e.EventType) {
		return Notice{}, NotTheContract
	}
	at, err := time.Parse(time.RFC3339, string(e.OccurredAt))
	if err != nil || e.Payload == nil {
		return Notice{}, NotTheContract
	}
	b, ok := s[string(e.Source)]
	if !ok {
		return Notice{}, UnknownSource
	}
	var ref string
	if json.Unmarshal(e.Payload[b.SubjectMember], &ref) != nil || !refRe.MatchString(ref) {
		return Notice{}, NoReference
	}
	return Notice{TenantID: b.TenantID, Source: b.Source, EventID: e.EventId, EventType: e.EventType, OccurredAt: at.UTC(), SubjectRef: b.SubjectKind + ":" + ref, BodyHash: d.Hash}, ""
}
