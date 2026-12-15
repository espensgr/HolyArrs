package readers

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// jsonRow is one entry, with the objects above it for "^name" paths.
type jsonRow struct {
	up []any // up[0] is the entry itself, up[1] the object one list above, ...
}

func jsonRows(raw []byte, path []string) ([]row, error) {
	top, read := decodeLoose(raw)
	if !read {
		return nil, ErrNotList
	}
	if m, isObj := top.(map[string]any); isObj {
		if _, has := m[path[0]]; !has && path[0] != "*" {
			return nil, ErrNotList // an error answer, not an empty list
		}
	}
	var out []row
	ok := walk(top, path, nil, &out)
	if !ok {
		return nil, ErrNotList
	}
	return out, nil
}

// walk follows the items path; "*" goes into every entry of a list or object.
// It reports whether the path existed, so an empty list is not an error.
func walk(v any, path []string, up []any, out *[]row) bool {
	if len(path) == 0 {
		// The path ends at the list: every entry is a row.
		x, ok := v.([]any)
		if !ok {
			return v == nil // a site that writes null for "no results"
		}
		for _, e := range x {
			*out = append(*out, jsonRow{up: append([]any{e}, up...)})
		}
		return true
	}
	seg := path[0]
	if seg == "*" {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				walkInto(e, path[1:], v, up, out)
			}
			return true
		case map[string]any:
			for _, k := range sortedKeys(x) {
				walkInto(x[k], path[1:], v, up, out)
			}
			return true
		}
		return false
	}
	next, ok := step(v, seg)
	if !ok {
		// A missing last key means no results (YTS leaves "movies" out);
		// anything else missing means this is not the answer we expect.
		_, isObj := v.(map[string]any)
		return isObj
	}
	return walk(next, path[1:], up, out)
}

func walkInto(e any, rest []string, _ any, up []any, out *[]row) {
	if len(rest) == 0 {
		*out = append(*out, jsonRow{up: append([]any{e}, up...)})
		return
	}
	walk(e, rest, append([]any{e}, up...), out)
}

func step(v any, seg string) (any, bool) {
	switch x := v.(type) {
	case map[string]any:
		n, ok := x[seg]
		return n, ok
	case []any:
		i, err := strconv.Atoi(seg)
		if err != nil || i < 0 || i >= len(x) {
			return nil, false
		}
		return x[i], true
	}
	return nil, false
}

func (r jsonRow) get(path, _ string) (string, bool) {
	lvl := 0
	for strings.HasPrefix(path, "^") {
		path, lvl = path[1:], lvl+1
	}
	if lvl >= len(r.up) {
		return "", false
	}
	v := r.up[lvl]
	if path != "" && path != "." {
		for _, seg := range strings.Split(path, ".") {
			var ok bool
			if v, ok = step(v, seg); !ok {
				return "", false
			}
		}
	}
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		return strconv.FormatBool(x), true
	case nil:
		return "", false
	}
	return "", false
}

// decodeLoose reads one JSON value. Some sites (TorrentDay) escape an
// apostrophe as \' the way PHP's addslashes does, which strict JSON refuses.
// Only when the strict read fails and the answer holds \' is it read again
// with those escapes dropped, so a valid answer is never changed.
func decodeLoose(raw []byte) (any, bool) {
	if v, err := decodeStrict(raw); err == nil {
		return v, true
	}
	if !bytes.Contains(raw, []byte(`\'`)) {
		return nil, false
	}
	v, err := decodeStrict(dropApostropheEscapes(raw))
	return v, err == nil
}

func decodeStrict(raw []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}

// dropApostropheEscapes removes the backslash of \' inside strings. A
// backslash always takes the next byte with it, so \\' (an escaped
// backslash followed by a plain apostrophe) is copied as it is.
func dropApostropheEscapes(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	inStr := false
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if !inStr {
			inStr = b == '"'
			out = append(out, b)
			continue
		}
		switch {
		case b == '"':
			inStr = false
		case b == '\\' && i+1 < len(raw):
			i++
			if raw[i] != '\'' {
				out = append(out, b)
			}
			b = raw[i]
		}
		out = append(out, b)
	}
	return out
}
