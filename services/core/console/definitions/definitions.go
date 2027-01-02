// Package definitions serves the one definitions file of the console's metrics in plain words (UI-08 CONSOLE-5; REQ-UI-003; A1903). The file is docs/design/console-metrics.v1.json; the process cannot read a
// path outside its module, so it embeds the extract that tools/contracts/console_definitions.py writes from it and a test holds exactly equal (tools/contracts/test_console_definitions.py). Every figure of
// the dashboard and the analytics carries the id of its definition, and the page links to it by that id.
//
// May import: the standard library and internal/contracts.
//
// Must never: serve a table or column name, a source or a file reference; be edited by hand (the extract is generated).
package definitions

import (
	_ "embed"
	"encoding/json"
	"errors"
	"regexp"
	"sort"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

//go:embed definitions.v1.json
var extract []byte

// Item is one metric as the extract holds it.
type Item struct {
	MetricID      string  `json:"metric_id"`
	Name          string  `json:"name"`
	Section       string  `json:"section"`
	Definition    string  `json:"definition"`
	Computability string  `json:"computability"`
	Numerator     *string `json:"numerator"`
	Denominator   *string `json:"denominator"`
}

// Set is every definition, by id.
type Set struct {
	items []Item
	by    map[string]Item
}

var idRe = regexp.MustCompile(`\A[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+\z`)

// Load reads the embedded extract and refuses one that says an id twice, an id of another shape or a definition the contract would refuse.
func Load() (*Set, error) {
	var doc struct {
		SchemaVersion string `json:"schema_version"`
		Items         []Item `json:"items"`
	}
	if err := json.Unmarshal(extract, &doc); err != nil || doc.SchemaVersion != "1.0" || len(doc.Items) == 0 {
		return nil, errors.New("definitions: the embedded extract is not valid")
	}
	s := &Set{by: map[string]Item{}}
	for _, it := range doc.Items {
		if !idRe.MatchString(it.MetricID) {
			return nil, errors.New("definitions: a metric id is not valid")
		}
		if _, dup := s.by[it.MetricID]; dup {
			return nil, errors.New("definitions: a metric id is said twice")
		}
		s.by[it.MetricID] = it
		s.items = append(s.items, it)
	}
	if _, err := s.Response(); err != nil {
		return nil, errors.New("definitions: the extract does not fit its contract")
	}
	return s, nil
}

// Get gives one definition.
func (s *Set) Get(id string) (Item, bool) { it, ok := s.by[id]; return it, ok }

// IDs lists every metric id, in order.
func (s *Set) IDs() []string {
	out := make([]string, 0, len(s.items))
	for _, it := range s.items {
		out = append(out, it.MetricID)
	}
	sort.Strings(out)
	return out
}

// Response is console-definitions.v1: id, name, section, definition and computability of each metric, and no formula, source or file reference.
func (s *Set) Response() (map[string]any, error) {
	items := make([]map[string]any, 0, len(s.items))
	for _, it := range s.items {
		items = append(items, map[string]any{"metric_id": it.MetricID, "name": it.Name, "section": it.Section, "definition": it.Definition, "computability": it.Computability})
	}
	body := map[string]any{"schema_version": "1.0", "items": items}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &contracts.ConsoleDefinitionsV1{}); err != nil {
		return nil, err
	}
	return body, nil
}
