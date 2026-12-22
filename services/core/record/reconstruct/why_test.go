package reconstruct

import (
	"fmt"
	"testing"
)

// gw1-run-10: a reconstruction refused as INTERNAL_SAFETY_BLOCK left no trace of which rule refused it. Why is the fixed text of that rule, never a value of the Record (AGENT-13, A1310; REQ-AUD-003).
func TestWhyNamesTheRuleThatRefusedNeverTheValue(t *testing.T) {
	err := fmt.Errorf("%w: %w", ErrUnprojectable, projErr("%s holds %q, which is not a resource reference", "resolved_target", "acct.contact:SECRET-VALUE"))
	if got, want := Why(err), "resolved_target holds %q, which is not a resource reference"; got != want {
		t.Fatalf("Why = %q, want %q", got, want)
	}
	if got := Why(fmt.Errorf("something else")); got != "" {
		t.Fatalf("Why of another error = %q, want empty", got)
	}
}
