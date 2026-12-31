package sandbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

// The ten sections an operation contract declares (design v4.3 section 7.2). An operation with a missing section is not offered to agents.
func ContractSections() []string {
	return []string{"meaning", "authority", "target", "values", "consequence", "yes", "effect", "acting", "proof", "text"}
}

// The four classes of text (design v4.3 section 8.3). A field no class covers fails.
var textClasses = map[string]bool{"action_value": true, "annotation": true, "display": true, "external_content": true}

// ContractResult is what the validator found. It names every missing section, every action-bearing field with no class, and every field with a class that does not exist.
type ContractResult struct {
	OK           bool     `json:"ok"`
	Missing      []string `json:"missing"`
	Unclassified []string `json:"unclassified"`
	BadClass     []string `json:"bad_class"`
}

var ErrNotAnObject = errors.New("sandbox: an operation contract is one JSON object")

// ParseContract reads one JSON object and refuses a repeated member at any depth.
func ParseContract(b []byte) (map[string]any, error) {
	if err := rejectRepeats(b); err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, ErrNotAnObject
	}
	return m, nil
}

func rejectRepeats(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	var walk func() error
	walk = func() error {
		t, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return err
				}
				key, _ := k.(string)
				if seen[key] {
					return fmt.Errorf("sandbox: member %q is repeated", key)
				}
				seen[key] = true
				if err := walk(); err != nil {
					return err
				}
			}
		case '[':
			for d.More() {
				if err := walk(); err != nil {
					return err
				}
			}
		}
		_, err = d.Token()
		return err
	}
	if err := walk(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("sandbox: text after the JSON value")
	}
	return nil
}

// ValidateOperationContract checks the ten sections and the text classification. It reads doc and changes nothing in it.
func ValidateOperationContract(doc map[string]any) ContractResult {
	r := ContractResult{Missing: []string{}, Unclassified: []string{}, BadClass: []string{}}
	for _, s := range ContractSections() {
		if _, ok := doc[s].(map[string]any); !ok {
			r.Missing = append(r.Missing, s)
		}
	}
	classes := map[string]any{}
	if t, ok := doc["text"].(map[string]any); ok {
		if c, ok := t["classes"].(map[string]any); ok {
			classes = c
		}
	}
	if v, ok := doc["values"].(map[string]any); ok {
		if fs, ok := v["fields"].([]any); ok {
			for _, f := range fs {
				name, _ := f.(string)
				if _, ok := classes[name]; !ok {
					r.Unclassified = append(r.Unclassified, name)
				}
			}
		}
	}
	for name, c := range classes {
		if cs, _ := c.(string); !textClasses[cs] {
			r.BadClass = append(r.BadClass, name)
		}
	}
	sort.Strings(r.Unclassified)
	sort.Strings(r.BadClass)
	r.OK = len(r.Missing) == 0 && len(r.Unclassified) == 0 && len(r.BadClass) == 0
	return r
}
