package notices

import (
	"errors"

	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/noticerelay"
)

type (
	Relay    = noticerelay.Client
	Settings = noticerelay.Config
	Delivery = noticerelay.Delivery
)

func NewRelay(s Settings) (_ *Relay, _ error) { return }

var (
	ErrTooLarge = noticerelay.ErrTooLarge
	ErrRefused  = noticerelay.ErrRefused
	ErrAnswer   = noticerelay.ErrAnswer
)

var ErrSources = errors.New("notices: the sources need, each once, a source, a tenant, the payload member that holds the reference and the kind of the subject")

type Source struct {
	Source        string `json:"source"`
	TenantID      string `json:"tenant_id"`
	SubjectMember string `json:"subject_member"`
	SubjectKind   string `json:"subject_kind"`
}

type Sources map[string]Source

var (
	sourceRe  = regexp.MustCompile(`\A[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+\z`)
	tenantRe  = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	memberRe  = regexp.MustCompile(`\A[a-z][a-z0-9_]{0,63}\z`)
	kindRe    = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*\z`)
	refRe     = regexp.MustCompile(`\A[A-Za-z0-9_.-]{1,64}\z`)
	eventIDRe = regexp.MustCompile(`\A[\x21-\x7e]{1,128}\z`)
	typeRe    = regexp.MustCompile(`\A[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*\z`)
	versionRe = regexp.MustCompile(`\A1\.[0-9]+\z`)
)

func ReadSources(raw []byte) (_ Sources, _ error) { return }

type Notice struct {
	TenantID   string
	Source     string
	EventID    string
	EventType  string
	OccurredAt time.Time
	SubjectRef string
	BodyHash   string
}

type Misfit string

const (
	NotTheContract Misfit = "NOT_THE_CONTRACT"
	UnknownSource  Misfit = "UNKNOWN_SOURCE"
	NoReference    Misfit = "NO_REFERENCE"
)

func (s Sources) Read(d Delivery) (_ Notice, _ Misfit) { return }
