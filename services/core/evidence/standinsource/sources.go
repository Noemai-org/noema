package standinsource

// The three sources of the Evidence adapter's read, taken from the pack's evidence-source descriptors by the role settings (A1000; INV-14; SoT 14: nothing about a source comes from adapter
// code). The core names no role and no id: each is an opaque pack id given by a deployment setting.

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
)

// Roles are the five deployment settings of A1000, as opaque strings.
type Roles struct {
	TransactionSlot, ResourceKind string
	Primary, Switch, Destination  string // pack ids of evidence sources
}

// Names of the settings, for the errors: an error names the setting and never its value. They are the cmd/core setting names.
const (
	NamePrimary     = "NOEMA_EVIDENCE_SOURCE_PRIMARY"
	NameSwitch      = "NOEMA_EVIDENCE_SOURCE_SWITCH"
	NameDestination = "NOEMA_EVIDENCE_SOURCE_DESTINATION"
)

// SourcesFor returns the sources of the three roles, each from the descriptor its setting names, with the resource kind of the settings. An unknown id, a descriptor that is
// ambiguous about its fact, or a freshness limit that is not positive is an error that names the setting and never the value.
func SourcesFor(pack []byte, s Roles) (portread.Sources, error) {
	var f struct {
		EvidenceSources []struct {
			SourceID            string   `json:"source_id"`
			FreshnessSLASeconds int64    `json:"freshness_sla_seconds"`
			AuthoritativeFor    []string `json:"authoritative_for"`
			CorroboratingFor    []string `json:"corroborating_for"`
			Sensitivity         string   `json:"sensitivity"`
		} `json:"evidence_sources"`
	}
	if err := json.Unmarshal(pack, &f); err != nil || len(f.EvidenceSources) == 0 {
		return portread.Sources{}, errors.New("standinsource: the pack names no evidence source")
	}
	build := func(setting, id string) (portread.Source, error) {
		for _, d := range f.EvidenceSources {
			if d.SourceID != id {
				continue
			}
			out := portread.Source{ID: d.SourceID, Limit: time.Duration(d.FreshnessSLASeconds) * time.Second, Sensitivity: d.Sensitivity, ResourceKind: s.ResourceKind}
			if d.FreshnessSLASeconds <= 0 {
				return portread.Source{}, fmt.Errorf("standinsource: the source named by %s has no positive freshness limit", setting)
			}
			switch {
			case len(d.AuthoritativeFor) > 1, len(d.AuthoritativeFor) == 0 && len(d.CorroboratingFor) > 1:
				return portread.Source{}, fmt.Errorf("standinsource: the source named by %s is not for exactly one fact", setting)
			case len(d.AuthoritativeFor) == 1: // also corroborating for another fact: the item is labelled for the fact it is authoritative for and claims nothing more
				out.Authority, out.Fact = layer.AuthAuthoritative, d.AuthoritativeFor[0]
			case len(d.CorroboratingFor) == 1:
				out.Authority, out.Fact = layer.AuthCorroborating, d.CorroboratingFor[0]
			default:
				out.Authority = layer.AuthNone
			}
			return out, nil
		}
		return portread.Source{}, fmt.Errorf("standinsource: the pack has no evidence source for %s", setting)
	}
	var out portread.Sources
	var err error
	if out.Primary, err = build(NamePrimary, s.Primary); err != nil {
		return portread.Sources{}, err
	}
	if out.Switch, err = build(NameSwitch, s.Switch); err != nil {
		return portread.Sources{}, err
	}
	if out.Destination, err = build(NameDestination, s.Destination); err != nil {
		return portread.Sources{}, err
	}
	return out, nil
}
