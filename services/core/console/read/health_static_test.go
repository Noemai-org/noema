package read

// UI-08 console slice 6 (REQ-UI-003, REQ-SEC-004; INV-03, INV-25; A1903): the System health read is six calls of the migrations' functions (the four of 0233, the verification result of 0240 and its voided count of 0241) and nothing else: no write verb, no table named, no
// string built from a value. A source scan, because a query that names a table would work only by a privilege the console login must not hold, and a write would work by none.

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestTheHealthReadCallsOnlyTheSixFunctionsOfTheMigrations(t *testing.T) {
	src, err := os.ReadFile("health.go")
	if err != nil {
		t.Fatal(err)
	}
	queries := regexp.MustCompile("`(SELECT[^`]*)`").FindAllStringSubmatch(string(src), -1)
	if len(queries) != 6 {
		t.Fatalf("health.go holds %d queries, want the migrations' 6", len(queries))
	}
	allowed := regexp.MustCompile(`\ASELECT (console_health_acknowledged_t\(\)|[a-z_, ]+ FROM console_health_(connectors|failovers|keys|verification|anchor_voided)_t\(\))\z`)
	for _, q := range queries {
		if !allowed.MatchString(q[1]) {
			t.Errorf("a query that is not one call of a console_health function: %s", q[1])
		}
	}
	upper := strings.ToUpper(string(src))
	for _, verb := range []string{"INSERT ", "UPDATE ", "DELETE ", "TRUNCATE ", "CREATE ", "ALTER ", "DROP ", "GRANT ", "COPY ", "SET ROLE", "SET SESSION"} {
		if strings.Contains(upper, verb) {
			t.Errorf("health.go holds %q", verb)
		}
	}
	if strings.Contains(string(src), "fmt.Sprintf") || strings.Contains(string(src), `" +`) {
		t.Error("a query is built from a value")
	}
}
