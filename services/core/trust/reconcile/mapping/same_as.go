package mapping

// same_as.go is the comparison of the Boolean quantifier (A2313, OD-P-327; REQ-RES-004, INV-19, INV-21): `same_as` names a second selection of the same payload list (`where`) and the members that must be
// equal in both (`fields`, each with its kind). The field is set only when exactly one element is selected by the field's own `where`, exactly one by the second, they are two elements, and every named member
// is present in both, of its kind and equal. Two parts that add up are not one element, so they are not confirmed; nothing is added up, rounded or converted here.

import (
	"encoding/json"
	"errors"
	"strconv"
)

// The kinds a compared member may have. An integer is a whole number above zero in its shortest form; a string is not empty.
const (
	comparedInteger = "integer"
	comparedString  = "string"
)

type sameAsSpec struct {
	Where  map[string]string `json:"where"`
	Fields map[string]string `json:"fields"` // the member's name and its kind
}

func (s *sameAsSpec) check() error {
	if len(s.Where) == 0 || len(s.Fields) == 0 {
		return errors.New("same_as has a where naming at least one field, and fields naming at least one member and its kind")
	}
	for k, v := range s.Where {
		if k == "" || v == "" {
			return errors.New("same_as: where names a field and the value it must equal")
		}
	}
	for k, kind := range s.Fields {
		if k == "" || (kind != comparedInteger && kind != comparedString) {
			return errors.New("same_as: fields names a member and its kind, integer or string")
		}
	}
	return nil
}

// agrees reports whether the one element own selects and the one element the comparison selects agree. A list with an element that is not an object cannot show that there is only one, so it never agrees.
func (s *sameAsSpec) agrees(list []any, own map[string]string) bool {
	var left, right []int
	for i, item := range list {
		obj, ok := item.(map[string]any)
		if !ok {
			return false
		}
		if selects(own, obj) {
			left = append(left, i)
		}
		if selects(s.Where, obj) {
			right = append(right, i)
		}
	}
	if len(left) != 1 || len(right) != 1 || left[0] == right[0] {
		return false
	}
	a, _ := list[left[0]].(map[string]any)
	b, _ := list[right[0]].(map[string]any)
	for name, kind := range s.Fields {
		x, okX := compared(a[name], kind)
		y, okY := compared(b[name], kind)
		if !okX || !okY || x != y {
			return false
		}
	}
	return true
}

// selects reports whether every listed field of the element is the string it must equal.
func selects(where map[string]string, obj map[string]any) bool {
	for k, want := range where {
		if got, ok := obj[k].(string); !ok || got != want {
			return false
		}
	}
	return true
}

// compared is a member's value as the text that is compared, and whether it is a known value of the kind. A number that was decoded as a float may have been rounded, so it is not known.
func compared(v any, kind string) (string, bool) {
	if kind == comparedString {
		s, ok := v.(string)
		return s, ok && s != ""
	}
	n, ok := v.(json.Number)
	if !ok {
		return "", false
	}
	i, err := strconv.ParseInt(n.String(), 10, 64)
	return n.String(), err == nil && i > 0 && strconv.FormatInt(i, 10) == n.String()
}
