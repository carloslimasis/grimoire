package humblebundle

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// Humble's site (rebuilt on Next.js in November 2026) no longer has a JSON
// API. Page data travels as a React Server Components "flight" payload:
// either the whole response body (when the request carries `RSC: 1`) or
// inline in the HTML as a series of `self.__next_f.push([1,"…"])` calls.
// This file turns that payload into plain decoded JSON values so the rest of
// the package can search them for the keys it needs. See ADR-0006.
//
// The approach follows smbl64/humble-cli (MIT), reimplemented here.

const nextPushMarker = "self.__next_f.push([1,"

// extractNextPayload concatenates the inline flight chunks of an HTML page.
// Each chunk is a JSON string literal, so it is decoded with encoding/json to
// undo the escaping.
func extractNextPayload(html string) string {
	var b strings.Builder
	i := 0
	for {
		off := strings.Index(html[i:], nextPushMarker)
		if off < 0 {
			break
		}
		start := i + off + len(nextPushMarker)
		dec := json.NewDecoder(strings.NewReader(html[start:]))
		var chunk string
		if err := dec.Decode(&chunk); err != nil {
			i = start
			continue
		}
		b.WriteString(chunk)
		i = start + int(dec.InputOffset())
	}
	return b.String()
}

// parseFlight decodes flight rows into JSON values. A row is either
// "<id>:<json>" on one line, or "<id>:T<hex byte length>,<text>" for a text
// chunk, which may span lines and has no trailing newline. Rows that are not
// JSON (module references such as `1:I[…]`) are skipped.
func parseFlight(payload string) []any {
	data := []byte(payload)
	var values []any
	for i := 0; i < len(data); {
		if data[i] == '\n' {
			i++
			continue
		}
		colon := bytes.IndexByte(data[i:], ':')
		if colon < 0 {
			break
		}
		start := i + colon + 1

		if start < len(data) && data[start] == 'T' {
			comma := bytes.IndexByte(data[start:], ',')
			if comma < 0 {
				break
			}
			comma += start
			n, err := strconv.ParseInt(string(data[start+1:comma]), 16, 64)
			if err != nil {
				break
			}
			end := min(comma+1+int(n), len(data))
			values = append(values, string(data[comma+1:end]))
			i = end
			continue
		}

		var raw []byte
		if nl := bytes.IndexByte(data[start:], '\n'); nl < 0 {
			raw, i = data[start:], len(data)
		} else {
			raw, i = data[start:start+nl], start+nl
		}
		raw = bytes.ReplaceAll(raw, []byte(`"$undefined"`), []byte("null"))
		var v any
		if err := json.Unmarshal(raw, &v); err == nil {
			values = append(values, v)
		}
	}
	return values
}

// findMaps walks every decoded value and returns each object that has key.
// Objects are visited in no particular order (Go map iteration), so callers
// that may see several matches must pick one by content, not position.
func findMaps(values []any, key string) []map[string]any {
	var out []map[string]any
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			if _, ok := t[key]; ok {
				out = append(out, t)
			}
			for _, child := range t {
				walk(child)
			}
		case []any:
			for _, child := range t {
				walk(child)
			}
		}
	}
	for _, v := range values {
		walk(v)
	}
	return out
}

// findMap returns the first object that has key, or nil.
func findMap(values []any, key string) map[string]any {
	if found := findMaps(values, key); len(found) > 0 {
		return found[0]
	}
	return nil
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
