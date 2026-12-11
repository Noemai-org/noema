// Package neutralpack loads the neutral synthetic example pack (A1074, D8) for unit tests. SYNTHETIC. It imports no real pack.
package neutralpack

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Pack is the fixture's shape: opaque names only.
type Pack struct {
	Label        string   `json:"label"`
	Archetypes   []string `json:"archetypes"`
	Units        []string `json:"units"`
	Capabilities []struct {
		Cap       string `json:"cap"`
		Archetype string `json:"archetype"`
		MinTier   int    `json:"min_tier"`
	} `json:"capabilities"`
	Parties []struct {
		PartyRef string `json:"party_ref"`
		Role     string `json:"role"`
	} `json:"parties"`
	Subjects []struct {
		SubjectRef string `json:"subject_ref"`
		Kind       string `json:"kind"`
	} `json:"subjects"`
	SourceRecords []struct {
		Source     string `json:"source"`
		RecordRef  string `json:"record_ref"`
		SubjectRef string `json:"subject_ref"`
		Magnitude  int64  `json:"magnitude"`
		Unit       string `json:"unit"`
	} `json:"source_records"`
}

func dir() string {
	_, f, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(f), "..", "..", "..", "testdata", "neutralpack")
}

// Raw returns the fixture bytes.
func Raw() ([]byte, error) { return os.ReadFile(filepath.Join(dir(), "pack.json")) }

// Load reads and decodes the fixture; it refuses one that does not say SYNTHETIC or that fails the term scan.
func Load() (*Pack, error) {
	raw, err := Raw()
	if err != nil {
		return nil, err
	}
	if bad, err := Scan(raw); err != nil {
		return nil, err
	} else if len(bad) > 0 {
		return nil, fmt.Errorf("neutralpack: forbidden terms in fixture: %v", bad)
	}
	var p Pack
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if p.Label != "SYNTHETIC" {
		return nil, fmt.Errorf("neutralpack: label must be SYNTHETIC, got %q", p.Label)
	}
	return &p, nil
}

type terms struct {
	Words    []string `json:"words"`
	Patterns []string `json:"patterns"`
}

// Scan returns every forbidden word or pattern found in doc (case-insensitive, whole words).
func Scan(doc []byte) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(dir(), "forbidden_terms.json"))
	if err != nil {
		return nil, err
	}
	var t terms
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	text := string(doc)
	var found []string
	for _, w := range t.Words {
		if regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(w) + `\b`).MatchString(text) {
			found = append(found, w)
		}
	}
	for _, p := range t.Patterns {
		if regexp.MustCompile(`(?i)` + p).MatchString(text) {
			found = append(found, strings.TrimSpace(p))
		}
	}
	return found, nil
}
