package predicate

import "slices"

// alternatives is what a value known only as one of several may be.
type alternatives struct{ values []string }

// OneOf is an Enum value that is not known exactly, only that it is one of these (EXE-18, A2036): a status the pack has no word for is one of its open ones. A comparison whose answer is the same
// for every one of them has that answer; any other is an evaluation error, which the caller treats as UNKNOWN (INV-19). With no alternative no comparison has an answer. S holds the first, so a
// reader that checks a value against its declared type sees one of them.
func OneOf(values ...string) Value {
	v := Value{Kind: KindEnum, oneOf: &alternatives{values: slices.Clone(values)}}
	if len(values) > 0 {
		v.S = values[0]
	}
	return v
}

// texts is what the value may be: itself, unless it is known only as one of several.
func (v Value) texts() []string {
	if v.oneOf != nil {
		return v.oneOf.values
	}
	return []string{v.S}
}

// matchAny is whether the value equals one of the items, or an error when the answer depends on which alternative it is.
func matchAny(v Value, items []Value) (bool, *Error) {
	if v.oneOf == nil && !slices.ContainsFunc(items, func(i Value) bool { return i.oneOf != nil }) {
		return slices.ContainsFunc(items, func(i Value) bool { return equal(v, i) }), nil
	}
	yes, no := false, false
	for _, text := range v.texts() {
		one := v
		one.S, one.oneOf = text, nil
		sure, may := false, false
		for _, item := range items {
			for _, t := range item.texts() {
				other := item
				other.S, other.oneOf = t, nil
				same := equal(one, other)
				may = may || same
				sure = sure || same && len(item.texts()) == 1
			}
			if len(item.texts()) == 0 {
				may = true
			}
		}
		yes, no = yes || may, no || !sure
	}
	if yes == no { // it depends, or there is no alternative at all
		return false, fail(CodeNullOperand, "a value known only as one of several does not decide the comparison")
	}
	return yes, nil
}
