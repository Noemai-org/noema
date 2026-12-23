package metrics

// partial.go: a counter that counts only part of what its gate means (OBS-06; A1790(a); REQ-OBS-001; SoT 38.3 and 49; AGENT-21). Its sample stays, because a count is a count, but its HELP
// line begins "PARTIAL: " and the note, so a zero on it is never read as a clean claim. A counter with no source is NO SOURCE (nosource.go) and that outranks PARTIAL while it has no count.

import (
	"errors"
	"sort"
	"strings"
)

// PartialPrefix begins the HELP text of a counter that counts only part of what its gate means.
const PartialPrefix = "PARTIAL: "

// MarkPartial marks a registered counter (labelled or not) as partial, with the note its HELP line leads with. A note must say what is not counted. Marking again replaces the note.
func (r *Registry) MarkPartial(name, note string) error {
	if strings.TrimSpace(note) == "" {
		return errors.New("metrics: a partial counter needs a note that says what it does not count")
	}
	if strings.ContainsAny(note, "\n\r") {
		return errors.New("metrics: a partial note is one line")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.counter(name); err != nil {
		return err
	}
	r.partial[name] = note
	return nil
}

// Partial lists the counters that are marked partial, sorted.
func (r *Registry) Partial() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.partial))
	for n := range r.partial {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// writeFamily writes one family. A partial counter's HELP line leads with its note; every other line is the family's own.
func (r *Registry) writeFamily(sb *strings.Builder, f family) {
	r.mu.Lock()
	note, ok := r.partial[f.name()]
	r.mu.Unlock()
	if !ok {
		f.write(sb)
		return
	}
	c, isCounter := f.(counted)
	if !isCounter {
		f.write(sb)
		return
	}
	var one strings.Builder
	f.write(&one)
	own := "# HELP " + f.name() + " " + c.helpText() + "\n"
	text := one.String()
	if strings.HasPrefix(text, own) {
		text = "# HELP " + f.name() + " " + PartialPrefix + note + " " + c.helpText() + "\n" + strings.TrimPrefix(text, own)
	}
	sb.WriteString(text)
}
