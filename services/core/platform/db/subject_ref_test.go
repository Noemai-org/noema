package db_test

import "testing"

// TST-01, A1054, INV-31: two property runs never share a subject_ref. The sequence number and the drawn text are delimited, so a drawn run of digits cannot extend one run's number into another's.
func TestTwoRunsNeverShareASubjectRef(t *testing.T) {
	seen := map[string]string{}
	for a := int64(1); a <= 300; a++ {
		for _, drawn := range []string{"", "0", "5", "7", "12", "99", "5-x", "_"} {
			got := subjectRef("SUBJ", a, drawn)
			label := subjectRef("run", a, "/"+drawn)
			if prev, dup := seen[got]; dup {
				t.Fatalf("runs %s and %s share the subject %q", prev, label, got)
			}
			seen[got] = label
		}
	}
	if subjectRef("SUBJ", 4, "5") == subjectRef("SUBJ", 45, "") {
		t.Fatalf("run 4 drawing %q and run 45 drawing nothing are one subject", "5")
	}
}
