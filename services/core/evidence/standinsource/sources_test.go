package standinsource

// A1000, SoT 14, INV-14: the Evidence adapter's three sources are the pack's descriptors, chosen by the opaque role settings. REQ-EVD-001. The pack is SYNTHETIC.

import (
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
)

const sourcesPack = `{"evidence_sources":[
 {"source_id":"acme.src.primary","freshness_sla_seconds":300,"authoritative_for":["primary_posted"],"corroborating_for":[],"sensitivity":"S3_financial_pii"},
 {"source_id":"acme.src.switch","freshness_sla_seconds":60,"authoritative_for":[],"corroborating_for":["switch_result"],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.destination","freshness_sla_seconds":120,"authoritative_for":[],"corroborating_for":[],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.final","freshness_sla_seconds":200,"authoritative_for":["final_state"],"corroborating_for":[],"sensitivity":"S3_financial_pii"},
 {"source_id":"acme.src.case","freshness_sla_seconds":30,"authoritative_for":["case_status"],"corroborating_for":[],"sensitivity":"S3_financial_pii"},
 {"source_id":"acme.src.two","freshness_sla_seconds":10,"authoritative_for":["a","b"],"corroborating_for":[],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.mixed","freshness_sla_seconds":90,"authoritative_for":["switch_result"],"corroborating_for":["dest_posted"],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.zero","freshness_sla_seconds":0,"authoritative_for":["a"],"corroborating_for":[],"sensitivity":"S2_operational"}]}`

func roles() Roles {
	return Roles{TransactionSlot: "slot_one", ResourceKind: "acme.thing", Primary: "acme.src.primary", Switch: "acme.src.switch", Destination: "acme.src.destination",
		Finality: "acme.src.final", Case: "acme.src.case", Complaint: "acme.src.case", CaseKind: "acme.case", ComplaintKind: "acme.complaint"}
}

func TestEachRoleTakesItsDescriptorFromThePackAndTheKindFromTheRoles(t *testing.T) { // A1000, SoT 14
	got, err := SourcesFor([]byte(sourcesPack), roles())
	if err != nil {
		t.Fatal(err)
	}
	l, sw, d := got.Primary, got.Switch, got.Destination
	if l.ID != "acme.src.primary" || l.Authority != layer.AuthAuthoritative || l.Fact != "primary_posted" || l.Limit != 300*time.Second || l.Sensitivity != "S3_financial_pii" || l.ResourceKind != "acme.thing" {
		t.Errorf("primary %+v", l)
	}
	if sw.ID != "acme.src.switch" || sw.Authority != layer.AuthCorroborating || sw.Fact != "switch_result" || sw.Limit != 60*time.Second || sw.ResourceKind != "acme.thing" {
		t.Errorf("switch %+v", sw)
	}
	if d.ID != "acme.src.destination" || d.Authority != layer.AuthNone || d.Fact != "" || d.Limit != 120*time.Second {
		t.Errorf("destination %+v", d)
	}
}

func TestARoleWhoseSourceIsNotInThePackIsRefusedByTheSettingsNameNotTheValue(t *testing.T) { // A1000
	for name, mutate := range map[string]func(*Roles){
		NamePrimary:     func(r *Roles) { r.Primary = "acme.src.absent" },
		NameSwitch:      func(r *Roles) { r.Switch = "acme.src.absent" },
		NameDestination: func(r *Roles) { r.Destination = "acme.src.absent" },
		NameFinality:    func(r *Roles) { r.Finality = "acme.src.absent" },
	} {
		r := roles()
		mutate(&r)
		_, err := SourcesFor([]byte(sourcesPack), r)
		if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "acme.src.absent") {
			t.Errorf("%s: err %v; want an error that names the setting and not the id", name, err)
		}
	}
}

func TestADescriptorThatIsAmbiguousOrHasNoFreshnessLimitIsRefused(t *testing.T) { // A1000, INV-19
	for name, id := range map[string]string{"two facts": "acme.src.two", "a zero limit": "acme.src.zero"} {
		r := roles()
		r.Primary = id
		if _, err := SourcesFor([]byte(sourcesPack), r); err == nil || !strings.Contains(err.Error(), NamePrimary) {
			t.Errorf("%s: err %v; want an error that names the primary setting", name, err)
		}
	}
}

func TestAPackWithNoEvidenceSourcesOrThatIsNotJSONIsRefused(t *testing.T) { // A1000
	for _, p := range []string{``, `not json`, `{}`, `{"evidence_sources":[]}`} {
		if _, err := SourcesFor([]byte(p), roles()); err == nil {
			t.Errorf("pack %q was accepted", p)
		}
	}
}

// A1000 (INV-19; SYNTHETIC): a descriptor that is authoritative for one fact and also corroborating for another (the real pack's switch is) is read for the fact it is authoritative for. The item
// is labelled authoritative for that one fact and for nothing else, so it never claims more than the pack gives; two authoritative facts stay refused.
func TestADescriptorAuthoritativeForOneFactAndCorroboratingForAnotherIsReadForTheAuthoritativeFact(t *testing.T) {
	r := roles()
	r.Switch = "acme.src.mixed"
	got, err := SourcesFor([]byte(sourcesPack), r)
	if err != nil {
		t.Fatalf("err %v; want the source", err)
	}
	if sw := got.Switch; sw.Authority != layer.AuthAuthoritative || sw.Fact != "switch_result" || sw.Limit != 90*time.Second {
		t.Errorf("switch %+v; want authoritative for switch_result with its own limit", sw)
	}
}

func TestTheFinalityRoleTakesItsDescriptorFromThePack(t *testing.T) { // A1250 (1)
	got, err := SourcesFor([]byte(sourcesPack), roles())
	if err != nil {
		t.Fatal(err)
	}
	if s := got.Finality; s.ID != "acme.src.final" || s.Authority != layer.AuthAuthoritative || s.Fact != "final_state" || s.Limit != 200*time.Second || s.ResourceKind != "acme.thing" {
		t.Errorf("finality %+v", s)
	}
}

func TestTheCaseListSourcesTakeTheirDescriptorsFromThePackAndTheirKindsFromTheRoles(t *testing.T) { // A1250 (2)
	got, err := ListSourcesFor([]byte(sourcesPack), roles())
	if err != nil {
		t.Fatal(err)
	}
	if c := got.Subject; c.ID != "acme.src.case" || c.Fact != "case_status" || c.Limit != 30*time.Second || c.ResourceKind != "acme.case" {
		t.Errorf("case %+v", c)
	}
	if c := got.Attached; c.ID != "acme.src.case" || c.ResourceKind != "acme.complaint" {
		t.Errorf("complaint %+v", c)
	}
	for name, mutate := range map[string]func(*Roles){
		NameCase:      func(r *Roles) { r.Case = "acme.src.absent" },
		NameComplaint: func(r *Roles) { r.Complaint = "acme.src.absent" },
	} {
		r := roles()
		mutate(&r)
		if _, err := ListSourcesFor([]byte(sourcesPack), r); err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "acme.src.absent") {
			t.Errorf("%s: err %v; want an error that names the setting and not the id", name, err)
		}
	}
}

// The two lists may share a source or a kind, never both (A1250, INV-19): the port could not tell which list a read is for, and every read would come back unknown.
func TestTwoListsUnderOneNameAreRefused(t *testing.T) {
	r := roles()
	r.ComplaintKind = r.CaseKind
	if _, err := ListSourcesFor([]byte(sourcesPack), r); err == nil || !strings.Contains(err.Error(), NameCase) || !strings.Contains(err.Error(), NameComplaint) || strings.Contains(err.Error(), "acme.") {
		t.Errorf("one source and one kind: err %v; want an error that names the two settings and no value", err)
	}
	r.Complaint = "acme.src.final"
	if _, err := ListSourcesFor([]byte(sourcesPack), r); err != nil {
		t.Errorf("one kind from two sources: %v", err)
	}
}

// A1396 (GW1; REQ-EVD-001; INV-14): a pack whose subject is one record of a connector names its sources by the evidence descriptors, not by deployment roles.
func TestOneSourceIsTakenFromThePacksDescriptorByItsIdAndGivenTheKind(t *testing.T) {
	got, err := SourceOf([]byte(sourcesPack), "acme.src.switch", "acme.thing")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "acme.src.switch" || got.Authority != layer.AuthCorroborating || got.Fact != "switch_result" || got.Limit != 60*time.Second || got.ResourceKind != "acme.thing" {
		t.Errorf("got %+v", got)
	}
	for _, id := range []string{"acme.src.absent", "acme.src.two", "acme.src.zero", ""} {
		if _, err := SourceOf([]byte(sourcesPack), id, "acme.thing"); err == nil {
			t.Errorf("source %q: no error", id)
		}
	}
}
