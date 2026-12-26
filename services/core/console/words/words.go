// Package words gives the console the pack's plain words for a reason (UI-08 slice 3; REQ-UI-003, REQ-CTX-007; INV-14; AGENT-13; PERD §40.1; A2044). A handoff's decision carries a reason code; the page
// never shows a code, so the words come from the pack's reason catalogue, loaded through the manifest that pins every file of the pack (platform/packload) exactly as the core loads it.
//
// A code the catalogue does not describe has no words, and a meaning that is empty, longer than 200 characters, holds a control character or a run of five digits is not used (the PlainText of
// console-common.v1): the page then says that it has no words, and never shows the code. A catalogue that says one code twice is refused whole, not resolved by choosing one.
//
// May import: platform/packload and the standard library.
//
// Must never: name a pack, a vertical or a code; return a code as words; read a file the manifest does not pin.
package words

import (
	"encoding/json"
	"errors"
	"regexp"
	"unicode"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// Words resolves reason codes.
type Words struct {
	by     map[string]string
	labels map[string]map[string]string // the pack's packet labels: kind, then code
}

type catalogue struct {
	Reasons []struct {
		Code    string `json:"code"`
		Meaning string `json:"meaning"`
	} `json:"reason_catalogue"`
}

var labelKinds = []string{"capability", "reason", "slot_status", "connector_tier", "risk_signal", "actor_kind"}

var (
	digitRun = regexp.MustCompile(`[0-9]{5}`)
	codeRe   = regexp.MustCompile(`\A[a-z][a-z0-9]*\.reason\.[a-z][a-z0-9_]*\z`)
)

const (
	maxMeaning = 200
	maxLabel   = 80 // approval-packet-view.v1: a label is at most 80 characters
)

// Load verifies the pack of the manifest and reads its reason catalogue. maxBytes bounds the manifest and each file and has no default.
func Load(dir, manifest string, maxBytes int64) (*Words, error) {
	p, err := packload.Load(dir, manifest, maxBytes)
	if err != nil {
		return nil, errors.New("words: the pack cannot be loaded")
	}
	var c catalogue
	if json.Unmarshal(p.Pack, &c) != nil {
		return nil, errors.New("words: the pack is not a pack document")
	}
	w := &Words{by: map[string]string{}, labels: map[string]map[string]string{}}
	if len(p.PacketLabels) > 0 { // the pack's packet labels file: one table of code to label for each kind the approver's view shows (the core reads the same file the same way); other members are not labels
		var doc map[string]json.RawMessage
		if json.Unmarshal(p.PacketLabels, &doc) != nil {
			return nil, errors.New("words: the packet labels are not a labels document")
		}
		for _, kind := range labelKinds {
			body, ok := doc[kind]
			if !ok {
				continue
			}
			var table map[string]string
			if json.Unmarshal(body, &table) != nil {
				return nil, errors.New("words: a table of the packet labels is not a table of labels")
			}
			for code, l := range table {
				if plain(l) && utf8.RuneCountInString(l) <= maxLabel {
					if w.labels[kind] == nil {
						w.labels[kind] = map[string]string{}
					}
					w.labels[kind][code] = l
				}
			}
		}
	}
	seen := map[string]bool{}
	for _, r := range c.Reasons {
		if !codeRe.MatchString(r.Code) || seen[r.Code] {
			return nil, errors.New("words: a code of the catalogue is not valid or is said twice")
		}
		seen[r.Code] = true
		if plain(r.Meaning) {
			w.by[r.Code] = r.Meaning
		}
	}
	return w, nil
}

func plain(s string) bool {
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > maxMeaning || digitRun.MatchString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Reason gives the plain words of a pack reason code, or false when the pack has none.
func (w *Words) Reason(code string) (string, bool) {
	if w == nil {
		return "", false
	}
	s, ok := w.by[code]
	return s, ok
}

// Label gives the pack's own packet label of a code (capability, reason, slot_status, connector_tier, risk_signal, actor_kind), or false when the pack has none. A label that is empty, longer than 80
// characters, holds a control character or a run of five digits is not used. A code is never given back as its own label.
func (w *Words) Label(kind, code string) (string, bool) {
	if w == nil {
		return "", false
	}
	l, ok := w.labels[kind][code]
	return l, ok
}
