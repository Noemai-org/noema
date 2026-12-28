// Package sealedfacts holds a pack's declaration of the facts a plan takes from sealed evidence (GW1, A1377, N3; REQ-CAP-006, INV-02, INV-14, AGENT-09): which evidence source, and for each fact the
// payload member it is read from and the form it takes. A fact is the member's own text or the lowercase hex SHA-256 of that text. Noema computes the digest; no requester, model or enterprise
// field read outside the sealed snapshot supplies one.
//
// Implements REQ-CAP-006.
//
// May import: the standard library.
//
// Must never: name a pack, a field, a source or a fact (the declaration is pack data, loaded strictly), guess (a member that is absent, not text or empty gives no fact at all),
// log or record a value, or read a clock.
package sealedfacts

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
)

// The two forms a fact takes.
const (
	FormText      = "text"
	FormSHA256Hex = "sha256_hex"
)

// ErrDeclaration is every refusal of the loader. It never carries the document.
var ErrDeclaration = errors.New("sealedfacts: the declaration is not the closed form")

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	fieldRe  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	sourceRe = regexp.MustCompile(`^[a-z][a-z0-9_.]{0,127}$`)
)

// reservedPrefix is the fact-name prefix of the sealed original's magnitude and write (A1338); a declaration never names one of those facts.
const reservedPrefix = "original_"

// Fact is one fact of a plan: its name, the payload member it is read from and its form.
type Fact struct {
	Name  string
	Field string
	Form  string
}

// Declaration is the pack's declaration: the sealed item's source and the facts read from its payload.
type Declaration struct {
	Source string
	Facts  []Fact
}

type factDoc struct {
	Name  *string `json:"name"`
	Field *string `json:"field"`
	Form  *string `json:"form"`
}

type doc struct {
	Label  *string   `json:"label"`
	Source *string   `json:"source"`
	Facts  []factDoc `json:"facts"`
}

var definedMembers = map[string]bool{"label": true, "source": true, "facts": true, "name": true, "field": true, "form": true}

// Load reads the declaration strictly: one document, every member exactly one of the defined names and none twice, a source, and at least one fact of a closed form with a unique name.
func Load(raw []byte) (Declaration, error) {
	if walk(json.NewDecoder(bytes.NewReader(raw))) != nil {
		return Declaration{}, ErrDeclaration
	}
	var d doc
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return Declaration{}, ErrDeclaration
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Declaration{}, ErrDeclaration
	}
	if d.Label == nil || d.Source == nil || !sourceRe.MatchString(*d.Source) || len(d.Facts) == 0 {
		return Declaration{}, ErrDeclaration
	}
	out := Declaration{Source: *d.Source}
	seen := map[string]bool{}
	for _, f := range d.Facts {
		if f.Name == nil || f.Field == nil || f.Form == nil || !nameRe.MatchString(*f.Name) || !fieldRe.MatchString(*f.Field) || strings.HasPrefix(*f.Name, reservedPrefix) || seen[*f.Name] {
			return Declaration{}, ErrDeclaration
		}
		if *f.Form != FormText && *f.Form != FormSHA256Hex {
			return Declaration{}, ErrDeclaration
		}
		seen[*f.Name] = true
		out.Facts = append(out.Facts, Fact{Name: *f.Name, Field: *f.Field, Form: *f.Form})
	}
	return out, nil
}

// Read gives the declared facts of one sealed payload. It gives all of them or none: a member that is absent, not text or empty gives nil and false.
func (d Declaration) Read(payload map[string]any) (map[string]string, bool) {
	out := make(map[string]string, len(d.Facts))
	for _, f := range d.Facts {
		s, ok := payload[f.Field].(string)
		if !ok || s == "" {
			return nil, false
		}
		switch f.Form {
		case FormText:
			out[f.Name] = s
		case FormSHA256Hex:
			sum := sha256.Sum256([]byte(s))
			out[f.Name] = hex.EncodeToString(sum[:])
		default:
			return nil, false
		}
	}
	return out, true
}

func walk(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for dec.More() {
		if d == '{' {
			k, err := dec.Token()
			if err != nil {
				return err
			}
			key, _ := k.(string)
			if !definedMembers[key] || seen[key] {
				return ErrDeclaration
			}
			seen[key] = true
		}
		if err := walk(dec); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}
