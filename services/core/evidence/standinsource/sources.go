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

// Roles are the deployment settings of A1000 and A1250, as opaque strings. Finality names the source of the item made from the destination's answer; Case and Complaint name the sources of the two case lists
// (they may name one source) and CaseKind and ComplaintKind are the resource kinds the lists are recorded under.
type Roles struct {
	TransactionSlot, ResourceKind string
	Primary, Switch, Destination  string // pack ids of evidence sources
	Finality, Case, Complaint     string // pack ids of evidence sources
	CaseKind, ComplaintKind       string
	// PrimaryRead, SwitchRead and DestinationRead are the pack's read capabilities whose circuits guard the three roles' reads (CAP-01, A1580). Empty, no source names one.
	PrimaryRead, SwitchRead, DestinationRead string
}

// Names of the settings, for the errors: an error names the setting and never its value. They are the cmd/core setting names.
const (
	NamePrimary     = "NOEMA_EVIDENCE_SOURCE_PRIMARY"
	NameSwitch      = "NOEMA_EVIDENCE_SOURCE_SWITCH"
	NameDestination = "NOEMA_EVIDENCE_SOURCE_DESTINATION"
	NameFinality    = "NOEMA_EVIDENCE_SOURCE_FINALITY"
	NameCase        = "NOEMA_EVIDENCE_SOURCE_CASE"
	NameComplaint   = "NOEMA_EVIDENCE_SOURCE_COMPLAINT"
)

// SourcesFor returns the sources of the three roles, each from the descriptor its setting names, with the resource kind of the settings. An unknown id, a descriptor that is
// ambiguous about its fact, or a freshness limit that is not positive is an error that names the setting and never the value.
func SourcesFor(pack []byte, s Roles) (portread.Sources, error) {
	build, err := builder(pack)
	if err != nil {
		return portread.Sources{}, err
	}
	var out portread.Sources
	if out.Primary, err = build(NamePrimary, s.Primary, s.ResourceKind); err != nil {
		return portread.Sources{}, err
	}
	if out.Switch, err = build(NameSwitch, s.Switch, s.ResourceKind); err != nil {
		return portread.Sources{}, err
	}
	if out.Destination, err = build(NameDestination, s.Destination, s.ResourceKind); err != nil {
		return portread.Sources{}, err
	}
	if out.Finality, err = build(NameFinality, s.Finality, s.ResourceKind); err != nil {
		return portread.Sources{}, err
	}
	out.Primary.ReadCapability, out.Switch.ReadCapability, out.Destination.ReadCapability = s.PrimaryRead, s.SwitchRead, s.DestinationRead
	return out, nil
}

// CaseSourcesFor returns the two case-list sources from the descriptors the case and complaint settings name, each with its own resource kind (A1250). Errors name the setting, never the value.
func CaseSourcesFor(pack []byte, s Roles) (portread.CaseSources, error) {
	build, err := builder(pack)
	if err != nil {
		return portread.CaseSources{}, err
	}
	var out portread.CaseSources
	if out.Case, err = build(NameCase, s.Case, s.CaseKind); err != nil {
		return portread.CaseSources{}, err
	}
	if out.Complaint, err = build(NameComplaint, s.Complaint, s.ComplaintKind); err != nil {
		return portread.CaseSources{}, err
	}
	return out, nil
}

// builder reads the pack's descriptors once and returns the function that makes a Source from one of them.
func builder(pack []byte) (func(setting, id, kind string) (portread.Source, error), error) {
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
		return nil, errors.New("standinsource: the pack names no evidence source")
	}
	return func(setting, id, kind string) (portread.Source, error) {
		for _, d := range f.EvidenceSources {
			if d.SourceID != id {
				continue
			}
			out := portread.Source{ID: d.SourceID, Limit: time.Duration(d.FreshnessSLASeconds) * time.Second, Sensitivity: d.Sensitivity, ResourceKind: kind}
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
	}, nil
}

// SourceOf returns the source of one evidence descriptor of the pack by its id, with the resource kind given (A1396). It is for a pack whose subject is one record of a connector, which names its
// sources by its descriptors and not by deployment roles. An unknown id, an ambiguous fact or a freshness limit that is not positive is an error that names no value.
func SourceOf(pack []byte, id, kind string) (portread.Source, error) {
	build, err := builder(pack)
	if err != nil {
		return portread.Source{}, err
	}
	return build("the descriptor", id, kind)
}
