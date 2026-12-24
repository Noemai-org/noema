package server

import (
	"strings"
	"testing"
)

// SYNTHETIC. A886 (REQ-CAP-007; INV-33, INV-37): find_effect and apply name the grant's subject, as action-connector.v1 requires.

const other = "tel.bundle:BND-3004"

// onOther is the probe apply moved to the other failed bundle in every place, with the same key.
func onOther() string {
	return strings.NewReplacer(`"BND-3001"`, `"BND-3004"`, ref, other, "150000", "50000").Replace(applyBody())
}

func TestApplyAndFindEffectNeedAWellFormedSubjectRef(t *testing.T) {
	run, bench := newServer(t)
	member := `"subject_ref":"` + ref + `",`
	for name, body := range map[string]string{
		"missing":   strings.Replace(applyBody(), member, "", 1),
		"null":      strings.Replace(applyBody(), member, `"subject_ref":null,`, 1),
		"malformed": strings.Replace(applyBody(), member, `"subject_ref":"BND-3001",`, 1),
	} {
		if body == applyBody() {
			t.Fatalf("%s: the request was not changed", name)
		}
		if c, out, _ := do(t, run, "POST", "/v1/apply", writeCred, body); c != 400 {
			t.Errorf("apply, %s: %d %v", name, c, out)
		}
	}
	for _, p := range []string{"/v1/effects/" + key, effectPath(key, ""), effectPath(key, "BND-3001")} {
		if c, out, _ := do(t, run, "GET", p, readCred, ""); c != 400 {
			t.Errorf("%s: %d %v", p, c, out)
		}
	}
	if effects, _ := truthOf(t, bench); effects != 0 {
		t.Fatalf("a refused request wrote: %d", effects)
	}
}

func TestApplyRefusesParametersThatNameAnotherSubjectThanTheGrant(t *testing.T) {
	run, bench := newServer(t)
	post(t, bench, "lying_ack", `{}`) // a refused apply must not reach a fault
	for _, granted := range []string{other, "tel.subscriber:BND-3001", "fin.bundle:BND-3001"} {
		body := strings.Replace(applyBody(), `"subject_ref":"`+ref+`"`, `"subject_ref":"`+granted+`"`, 1)
		if c, out, _ := do(t, run, "POST", "/v1/apply", writeCred, body); c != 200 || out["result"] != "REFUSED" || out["code"] != "SUBJECT_MISMATCH" {
			t.Errorf("granted %s: %d %v", granted, c, out)
		}
	}
	if effects, rec := truthOf(t, bench); effects != 0 || rec["_version"] != "v1" || listed(t, bench)["fp-lying_ack-0"] != 0 {
		t.Fatalf("a mismatch wrote or fired: %d %v", effects, rec)
	}
}

func TestAKeyPresentedForAnotherSubjectIsRefusedAndNeverADuplicate(t *testing.T) {
	run, bench := newServer(t)
	if c, out, _ := do(t, run, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || out["result"] != "APPLIED" {
		t.Fatalf("%d %v", c, out)
	}
	grantOnly := strings.Replace(applyBody(), `"subject_ref":"`+ref+`"`, `"subject_ref":"`+other+`"`, 1)
	for name, want := range map[string][2]string{"the grant names another": {grantOnly, "SUBJECT_MISMATCH"}, "all of it names another": {onOther(), "IDEMPOTENCY_CONFLICT"}} {
		if c, out, _ := do(t, run, "POST", "/v1/apply", writeCred, want[0]); c != 200 || out["result"] != "REFUSED" || out["code"] != want[1] {
			t.Errorf("%s: %d %v", name, c, out)
		}
	}
	if effects, _ := truthOf(t, bench); effects != 1 {
		t.Fatalf("effects: %d", effects)
	}
	// The status read never calls another subject's effect found, and never absent either.
	for _, asked := range []string{other, "tel.subscriber:BND-3001"} {
		if c, out, _ := do(t, run, "GET", effectPath(key, asked), readCred, ""); c != 409 || out["result"] != nil {
			t.Errorf("asked for %s: %d %v", asked, c, out)
		}
	}
	if _, out, _ := do(t, run, "GET", effectPath(key, ref), readCred, ""); out["result"] != "FOUND" {
		t.Fatalf("its own subject: %v", out)
	}
}
