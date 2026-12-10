package standinsource

// A1000, SoT 14, INV-14: the Evidence adapter's three sources are the pack's descriptors, chosen by the opaque role settings. REQ-EVD-001. The pack is SYNTHETIC.

import (
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
)

const sourcesPack = `{"evidence_sources":[
 {"source_id":"acme.src.ledger","freshness_sla_seconds":300,"authoritative_for":["debit_posted"],"corroborating_for":[],"sensitivity":"S3_financial_pii"},
 {"source_id":"acme.src.switch","freshness_sla_seconds":60,"authoritative_for":[],"corroborating_for":["switch_result"],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.destination","freshness_sla_seconds":120,"authoritative_for":[],"corroborating_for":[],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.two","freshness_sla_seconds":10,"authoritative_for":["a","b"],"corroborating_for":[],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.mixed","freshness_sla_seconds":90,"authoritative_for":["switch_result"],"corroborating_for":["credited"],"sensitivity":"S2_operational"},
 {"source_id":"acme.src.zero","freshness_sla_seconds":0,"authoritative_for":["a"],"corroborating_for":[],"sensitivity":"S2_operational"}]}`

func roles() Roles {
	return Roles{TransactionSlot: "slot_one", ResourceKind: "acme.thing", Ledger: "acme.src.ledger", Switch: "acme.src.switch", Destination: "acme.src.destination"}
}

func TestEachRoleTakesItsDescriptorFromThePackAndTheKindFromTheRoles(t *testing.T) { // A1000, SoT 14
	got, err := SourcesFor([]byte(sourcesPack), roles())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d sources, want 3", len(got))
	}
	l, sw, d := got[0], got[1], got[2]
	if l.ID != "acme.src.ledger" || l.Authority != layer.AuthAuthoritative || l.Fact != "debit_posted" || l.Limit != 300*time.Second || l.Sensitivity != "S3_financial_pii" || l.ResourceKind != "acme.thing" {
		t.Errorf("ledger %+v", l)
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
		NameLedger:      func(r *Roles) { r.Ledger = "acme.src.absent" },
		NameSwitch:      func(r *Roles) { r.Switch = "acme.src.absent" },
		NameDestination: func(r *Roles) { r.Destination = "acme.src.absent" },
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
		r.Ledger = id
		if _, err := SourcesFor([]byte(sourcesPack), r); err == nil || !strings.Contains(err.Error(), NameLedger) {
			t.Errorf("%s: err %v; want an error that names the ledger setting", name, err)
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
	if sw := got[1]; sw.Authority != layer.AuthAuthoritative || sw.Fact != "switch_result" || sw.Limit != 90*time.Second {
		t.Errorf("switch %+v; want authoritative for switch_result with its own limit", sw)
	}
}
