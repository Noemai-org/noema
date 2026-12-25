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

// strictMessage is strictJSON for one JSON-RPC message, except inside the value of params.arguments: that value is the tool call's arguments, forwarded to the core
// byte for byte, and it is the core's to refuse (A1682; the core refuses a repeated member, A1490 D3 step 4, and records it). The message itself, every other member
// and the member names of params, arguments included, are held strict, so a repeated arguments member is still refused before any tool is chosen.
func strictMessage(b []byte) error {
	if !json.Valid(b) {
		return errNotStrict
	}
	masked := b
	for _, span := range argumentsSpans(b) {
		masked = append(append(append([]byte(nil), masked[:span[0]]...), "null"...), masked[span[1]:]...)
	}
	return strictJSON(masked)
}

// argumentsSpans are the byte spans of every value of params.arguments in a syntactically valid message, last first, so each can be replaced in turn. A message that
// is not an object, or whose params is not an object, has none.
func argumentsSpans(b []byte) [][2]int {
	var spans [][2]int
	for _, params := range memberValues(b, 0, "params") {
		spans = append(spans, memberValues(b[params[0]:params[1]], params[0], "arguments")...)
	}
	return spans
}

// memberValues are the spans, offset by base and last first, of every value of the member name in the JSON object b; nil when b is not an object.
func memberValues(b []byte, base int, name string) [][2]int {
	dec := json.NewDecoder(bytes.NewReader(b))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil
	}
	var spans [][2]int
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil
		}
		if key == name {
			end := base + int(dec.InputOffset())
			spans = append([][2]int{{end - len(raw), end}}, spans...)
		}
	}
	return spans
}
