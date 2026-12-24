package chain

import (
	"errors"
	"strings"
	"testing"
)

// gw1-run-12: a Record append refused by the Appender logged only a bare error type. Each refusal names the field that refused it, a fixed word, never the value (A1310; REQ-REC-001).
func TestAnAppenderRefusalNamesItsFieldNeverItsValue(t *testing.T) {
	err := validate(Event{TenantID: "not-a-tenant-SECRET1234567"})
	if got := InvalidField(err); got != "tenant_id" {
		t.Fatalf("InvalidField = %q, want tenant_id (err %v)", got, err)
	}
	if InvalidField(errors.New("other")) != "" {
		t.Fatal("another error names a field")
	}
	if !strings.Contains(err.Error(), "SECRET") { // the error itself is unchanged; only the fixed word is for the log
		t.Fatalf("the error lost its text: %v", err)
	}
}
