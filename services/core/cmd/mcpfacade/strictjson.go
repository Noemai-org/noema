package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"
)

var errNotStrict = errors.New("mcpfacade: not one strict JSON value")

// strictJSON accepts exactly one JSON value in valid UTF-8 in which no object repeats a member, at any depth (A1490 D3 step 4). encoding/json keeps the last of two
// repeated members silently; refusing them means the facade, the core and any reader of the request all see the same arguments. It walks iteratively, so its depth is
// bounded by the body bound and not by the call stack.
func strictJSON(b []byte) error {
	if !utf8.Valid(b) || !json.Valid(b) {
		return errNotStrict
	}
	type frame struct {
		object  bool
		wantKey bool
		keys    map[string]bool
	}
	var stack []*frame
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	done := false
	for !done {
		tok, err := dec.Token()
		if err != nil {
			return errNotStrict
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if top != nil && top.object && top.wantKey {
			if d, ok := tok.(json.Delim); ok && d == '}' {
				stack = stack[:len(stack)-1]
			} else {
				key, ok := tok.(string)
				if !ok || top.keys[key] {
					return errNotStrict
				}
				top.keys[key] = true
				top.wantKey = false
				continue
			}
		} else if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{':
				stack = append(stack, &frame{object: true, wantKey: true, keys: map[string]bool{}})
				continue
			case '[':
				stack = append(stack, &frame{})
				continue
			default:
				stack = stack[:len(stack)-1]
			}
		}
		// A value is complete: a scalar, or a container just closed.
		if len(stack) == 0 {
			done = true
		} else if p := stack[len(stack)-1]; p.object {
			p.wantKey = true
		}
	}
	if _, err := dec.Token(); err != io.EOF {
		return errNotStrict
	}
	return nil
}
