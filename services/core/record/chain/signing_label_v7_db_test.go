package chain_test

// TRU-14, A2411, R17 (REQ-AUD-006; INV-10, INV-11): record-event.v7 is signed under its own label, "noema/record-event/v7\n", and the database's own check holds it to that label. Real PostgreSQL;
// SYNTHETIC keys and data (AGENT-25).

import "testing"

const v7RecordEventLabel = "noema/record-event/v7\n"

func TestTheDatabaseHoldsAV7EventToTheV7Label(t *testing.T) {
	cases := []struct {
		name, version, label string
		stored               bool
	}{
		{"a v7 event under the v7 label", "7.0", v7RecordEventLabel, true},
		{"a later v7 minor under the v7 label", "7.1", v7RecordEventLabel, true},
		{"a v7 event under the existing tag", "7.0", recordEventTag, false},
		{"a v7 event under the v6 label", "7.0", v6RecordEventLabel, false},
		{"a v7 event under the v8 label", "7.0", v8RecordEventLabel, false},
		{"a v6 event under the v7 label", "6.0", v7RecordEventLabel, false},
		{"a v8 event under the v8 label (unchanged)", "8.0", v8RecordEventLabel, true},
		{"a v4 event under the existing tag (unchanged)", "4.6", recordEventTag, true},
		{"a v3 event under the v7 label", "3.0", v7RecordEventLabel, false},
		{"a major 70 is not major 7", "70.0", recordEventTag, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newSignedWorld(t, "ten_l7")
			id := w.register(t, "core-execution", 1)
			err := w.insertUnder(t, "ten_l7", "core-execution", c.version, c.label, id)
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
