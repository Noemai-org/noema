package main

// A2222 (AGENT-25, INV-12): the registry of SYNTHETIC people is read strictly. A document that is wrong in any way is refused whole; the service never guesses who a person is.

import (
	"fmt"
	"strings"
	"testing"
)

func TestTheRegistryIsReadStrictlyAndRefusedWholeWhenWrongInAnyWay(t *testing.T) {
	ok, err := ParseUsers([]byte(registry))
	if err != nil || ok.Label != "SYNTHETIC" || len(ok.Tenants) != 2 || ok.Tenants[tenantA]["usr_ops1"].AMR[1] != "otp" {
		t.Fatalf("%v %+v", err, ok)
	}
	person := func(sub string) string {
		return fmt.Sprintf(`"%s":{"name":"n","active":true,"groups":["ops"],"amr":["pwd"]}`, sub)
	}
	doc := func(label, tenants string) string { return `{"label":"` + label + `","tenants":{` + tenants + `}}` }
	many := make([]string, 0, 300)
	for i := 0; i < 300; i++ {
		many = append(many, fmt.Sprintf(`"usr_p%d":{"name":"n%d","active":true,"groups":["ops"],"amr":["pwd"]}`, i, i))
	}
	for name, raw := range map[string]string{
		"empty":                           ``,
		"not an object":                   `[]`,
		"trailing data":                   doc("SYNTHETIC", "") + ` {}`,
		"no label":                        `{"tenants":{}}`,
		"another label":                   doc("REAL", ""),
		"a lower case label":              doc("synthetic", ""),
		"an unknown member":               `{"label":"SYNTHETIC","tenants":{},"x":1}`,
		"an unknown member of a person":   doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","active":true,"groups":["ops"],"amr":["pwd"],"password":"x"}}`),
		"a subject that is not a usr_ id": doc("SYNTHETIC", `"ten_a":{`+person("alice")+`}`),
		"a subject with a colon":          doc("SYNTHETIC", `"ten_a":{`+person("usr_a:b")+`}`),
		"a tenant that is empty":          doc("SYNTHETIC", `"":{`+person("usr_a1")+`}`),
		"a tenant with a space":           doc("SYNTHETIC", `"ten a":{`+person("usr_a1")+`}`),
		"a tenant that is long":           doc("SYNTHETIC", `"`+strings.Repeat("t", 65)+`":{`+person("usr_a1")+`}`),
		"active as a string":              doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","active":"true","groups":["ops"],"amr":["pwd"]}}`),
		"no active":                       doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","groups":["ops"],"amr":["pwd"]}}`),
		"no name":                         doc("SYNTHETIC", `"ten_a":{"usr_a1":{"active":true,"groups":["ops"],"amr":["pwd"]}}`),
		"a name with markup":              doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"<b>","active":true,"groups":["ops"],"amr":["pwd"]}}`),
		"a long name":                     doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"`+strings.Repeat("n", 65)+`","active":true,"groups":["ops"],"amr":["pwd"]}}`),
		"no groups":                       doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","active":true,"groups":[],"amr":["pwd"]}}`),
		"an empty group":                  doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","active":true,"groups":[""],"amr":["pwd"]}}`),
		"too many groups":                 doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","active":true,"groups":["`+strings.Repeat(`a","`, 21)+`a"],"amr":["pwd"]}}`),
		"no amr":                          doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","active":true,"groups":["ops"],"amr":[]}}`),
		"an amr that is not a method":     doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","active":true,"groups":["ops"],"amr":["Password"]}}`),
		"an amr given twice":              doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"n","active":true,"groups":["ops"],"amr":["pwd","pwd"]}}`),
		"two names the same":              doc("SYNTHETIC", `"ten_a":{"usr_a1":{"name":"same","active":true,"groups":["ops"],"amr":["pwd"]},"usr_a2":{"name":"same","active":true,"groups":["ops"],"amr":["pwd"]}}`),
		"the same subject twice":          doc("SYNTHETIC", `"ten_a":{`+person("usr_a1")+`,`+person("usr_a1")+`}`),
		"the same tenant twice":           doc("SYNTHETIC", `"ten_a":{`+person("usr_a1")+`},"ten_a":{`+person("usr_a2")+`}`),
		"too many people":                 doc("SYNTHETIC", `"ten_a":{`+strings.Join(many, ",")+`}`),
		"a document over its bound":       doc("SYNTHETIC", `"ten_a":{`+person("usr_a1")+`}`) + strings.Repeat(" ", 1<<20),
	} {
		if _, err := ParseUsers([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := LoadUsers(t.TempDir() + "/missing.json"); err == nil {
		t.Error("a missing file was read")
	}
}
