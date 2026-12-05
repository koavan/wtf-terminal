package apiclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// A step in a filter path: a key, an index, or every element.
type step struct {
	key   string
	index int
	isKey bool
	all   bool
}

// parsePath reads a path like .items[0].name, .items[].id or
// .["a key"].x. The leading dot is optional; "." alone is the whole value.
func parsePath(path string) ([]step, error) {
	p := strings.TrimSpace(path)
	var out []step
	for i := 0; i < len(p); {
		switch c := p[i]; {
		case c == '.':
			i++
			if i < len(p) && p[i] == '[' {
				continue
			}
			j := i
			for j < len(p) && p[j] != '.' && p[j] != '[' {
				j++
			}
			if j == i {
				if i == len(p) && len(out) == 0 {
					return nil, nil // "."
				}
				return nil, fmt.Errorf("a key is missing after the dot at %d", i)
			}
			out = append(out, step{key: p[i:j], isKey: true})
			i = j
		case c == '[':
			j := strings.IndexByte(p[i:], ']')
			if strings.HasPrefix(p[i:], `["`) {
				// A quoted key may hold ] and dots.
				k := strings.Index(p[i+2:], `"]`)
				if k < 0 {
					return nil, errors.New(`a ["key"] isn't closed`)
				}
				var key string
				if err := json.Unmarshal([]byte(p[i+1:i+2+k+1]), &key); err != nil {
					return nil, fmt.Errorf("bad quoted key %s", p[i+1:i+2+k+1])
				}
				out = append(out, step{key: key, isKey: true})
				i += 2 + k + 2
				continue
			}
			if j < 0 {
				return nil, errors.New("a [ isn't closed")
			}
			inner := strings.TrimSpace(p[i+1 : i+j])
			switch inner {
			case "", "*":
				out = append(out, step{all: true})
			default:
				n, err := strconv.Atoi(inner)
				if err != nil {
					return nil, fmt.Errorf("[%s] isn't an index: use [0], [-1], [] or [\"key\"]", inner)
				}
				out = append(out, step{index: n})
			}
			i += j + 1
		default:
			if i == 0 {
				// "items[0]" without the leading dot.
				p = "." + p
				continue
			}
			return nil, fmt.Errorf("unexpected %q at %d", c, i)
		}
	}
	return out, nil
}

// FilterJSON picks part of a JSON document by a path (see parsePath) and
// indents it, keeping key order and numbers as they were. After [] each
// later step applies to every element, and the results come as an array.
func FilterJSON(data []byte, path string) (string, error) {
	steps, err := parsePath(path)
	if err != nil {
		return "", err
	}
	if !json.Valid(data) {
		return "", errors.New("the response isn't JSON")
	}
	vals := []json.RawMessage{bytes.TrimSpace(data)}
	many := false
	where := ""
	for _, s := range steps {
		var next []json.RawMessage
		for _, v := range vals {
			got, err := apply(v, s, many, where)
			if err != nil {
				return "", err
			}
			next = append(next, got...)
		}
		vals = next
		if s.all {
			many = true
			where += "[]"
		} else if s.isKey {
			where += "." + s.key
		} else {
			where += fmt.Sprintf("[%d]", s.index)
		}
	}
	var out []byte
	if many {
		out = []byte("[")
		for i, v := range vals {
			if i > 0 {
				out = append(out, ',')
			}
			out = append(out, v...)
		}
		out = append(out, ']')
	} else {
		out = vals[0]
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, out, "", "  "); err != nil {
		return "", err
	}
	return buf.String(), nil
}

var null = json.RawMessage("null")

// apply takes one step into a value. Under [] (lenient), a missing key or
// index is null rather than an error, as in jq.
func apply(v json.RawMessage, s step, lenient bool, where string) ([]json.RawMessage, error) {
	at := where
	if at == "" {
		at = "the document"
	}
	kind := kindOf(v)
	switch {
	case s.all:
		switch kind {
		case "an array":
			var a []json.RawMessage
			if err := json.Unmarshal(v, &a); err != nil {
				return nil, err
			}
			return a, nil
		case "an object":
			// Every value, in the order they came.
			return objectValues(v)
		}
		if lenient {
			return nil, nil
		}
		return nil, fmt.Errorf("[] needs an array or object; %s is %s", at, kind)
	case s.isKey:
		if kind != "an object" {
			if lenient {
				return []json.RawMessage{null}, nil
			}
			return nil, fmt.Errorf("no key %q: %s is %s, not an object", s.key, at, kind)
		}
		var o map[string]json.RawMessage
		if err := json.Unmarshal(v, &o); err != nil {
			return nil, err
		}
		got, ok := o[s.key]
		if !ok {
			if lenient {
				return []json.RawMessage{null}, nil
			}
			return nil, fmt.Errorf("no key %q in %s", s.key, at)
		}
		return []json.RawMessage{got}, nil
	default:
		if kind != "an array" {
			if lenient {
				return []json.RawMessage{null}, nil
			}
			return nil, fmt.Errorf("no [%d]: %s is %s, not an array", s.index, at, kind)
		}
		var a []json.RawMessage
		if err := json.Unmarshal(v, &a); err != nil {
			return nil, err
		}
		i := s.index
		if i < 0 {
			i += len(a)
		}
		if i < 0 || i >= len(a) {
			if lenient {
				return []json.RawMessage{null}, nil
			}
			return nil, fmt.Errorf("no [%d]: %s has %d item(s)", s.index, at, len(a))
		}
		return []json.RawMessage{a[i]}, nil
	}
}

func kindOf(v json.RawMessage) string {
	t := bytes.TrimSpace(v)
	if len(t) == 0 {
		return "empty"
	}
	switch t[0] {
	case '{':
		return "an object"
	case '[':
		return "an array"
	case '"':
		return "a string"
	case 't', 'f':
		return "a boolean"
	case 'n':
		return "null"
	}
	return "a number"
}

// objectValues is an object's values in document order.
func objectValues(v json.RawMessage) ([]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(v))
	if _, err := dec.Token(); err != nil { // {
		return nil, err
	}
	var out []json.RawMessage
	for dec.More() {
		if _, err := dec.Token(); err != nil { // key
			return nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, nil
}
