package tripwire

// What a rule document may say beyond its shape (EXE-13; REQ-EXE-008; INV-16, AGENT-16): the grammar of an id, a window that a duration holds, and text that two readers read alike. The largest
// threshold, window and number of rules are the pack schema's (packs/schemas/tripwires.v1.json), which packcheck holds before a file is pinned; no number of a rule is repeated here.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"time"
	"unicode/utf8"
)

// IDPattern is the contract's grammar of a rule id and of a capability id.
const IDPattern = `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`

var (
	idGrammar  = regexp.MustCompile(IDPattern)
	memberName = regexp.MustCompile(`^[a-z_]+$`)
)

// windowFits says a window is not negative and is one a time.Duration holds; a longer one would wrap to another window.
func windowFits(ms int) bool { return ms >= 0 && int64(ms) <= math.MaxInt64/int64(time.Millisecond) }

// strictDocument refuses a document two readers could read differently: text that is not UTF-8, anything after the object, a member named twice, and a member name in another case (the decoder
// matches names without regard to case, so `THRESHOLD` would silently replace `threshold`).
func strictDocument(b []byte) error {
	if !utf8.Valid(b) {
		return errors.New("the text is not UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := strictValue(dec); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("there is content after the object")
	}
	return nil
}

func strictValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return errors.New("the text is not JSON")
	}
	open, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for dec.More() {
		if open == '{' {
			name, err := dec.Token()
			if err != nil {
				return errors.New("the text is not JSON")
			}
			s, _ := name.(string)
			if !memberName.MatchString(s) {
				return errors.New("a member name is not the contract's")
			}
			if seen[s] {
				return errors.New("a member is named twice")
			}
			seen[s] = true
		}
		if err := strictValue(dec); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil {
		return errors.New("the text is not JSON")
	}
	return nil
}
