package chain_test

// ING-22 (the Architect's answer of 2 Jan 2027; A1680's rule for a new record major; REQ-AUD-006; INV-10, INV-11): record-event.v8 is signed under its own label,
// "noema/record-event/v8\n", and the database's own check holds it to that label. v6 keeps the v6 label, and v3, v4, v5 and a major 7 (which no writer admits) keep
// the existing tag. Real PostgreSQL; SYNTHETIC keys and data (AGENT-25).

import "testing"

const v8RecordEventLabel = "noema/record-event/v8\n"

func TestTheDatabaseHoldsAV8EventToTheV8Label(t *testing.T) {
	cases := []struct {
		name, version, label string
		stored               bool
	}{
		{"a v8 event under the v8 label", "8.0", v8RecordEventLabel, true},
		{"a later v8 minor under the v8 label", "8.1", v8RecordEventLabel, true},
		{"a v8 event under the existing tag", "8.0", recordEventTag, false},
		{"a v8 event under the v6 label", "8.0", v6RecordEventLabel, false},
		{"a v6 event under the v6 label (unchanged)", "6.0", v6RecordEventLabel, true},
		{"a v6 event under the v8 label", "6.0", v8RecordEventLabel, false},
		{"a v4 event under the existing tag (unchanged)", "4.6", recordEventTag, true},
		{"a v3 event under the v8 label", "3.0", v8RecordEventLabel, false},
		{"a v5 event under the existing tag (unchanged)", "5.0", recordEventTag, true},
		{"a major 80 is not major 8", "80.0", recordEventTag, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newSignedWorld(t, "ten_l8")
			id := w.register(t, "core-execution", 1)
			err := w.insertUnder(t, "ten_l8", "core-execution", c.version, c.label, id)
			if c.stored {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			wantNS001(t, err, c.name)
		})
	}
}
