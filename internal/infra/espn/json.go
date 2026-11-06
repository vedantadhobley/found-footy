// JSON helpers enforce bounded opaque identities, typed local references and unambiguous object fields.
package espn

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode"
)

type object map[string]json.RawMessage

// absent distinguishes explicit null/missing from a valid empty array or object.
func absent(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// asObject refuses scalars and null without reflecting source text in errors.
func asObject(raw json.RawMessage) (object, error) {
	var o object
	if err := json.Unmarshal(raw, &o); err != nil || o == nil {
		return nil, errors.New("expected object")
	}
	return o, nil
}

// text preserves a known string; malformed types are not converted to display text.
func text(raw json.RawMessage) (string, error) {
	if absent(raw) {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", errors.New("expected string")
	}
	return s, nil
}

// number accepts finite integer JSON values and explicitly permitted score strings.
func number(raw json.RawMessage, stringsAllowed bool) (*int, error) {
	if absent(raw) {
		return nil, nil
	}
	var s string
	if len(raw) > 0 && raw[0] == '"' {
		if !stringsAllowed {
			return nil, errors.New("expected integer")
		}
		var err error
		s, err = text(raw)
		if err != nil {
			return nil, err
		}
	} else {
		s = string(raw)
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return nil, errors.New("invalid nonnegative integer")
	}
	return &v, nil
}

// boolean preserves absent/null evidence instead of defaulting it to false.
func boolean(raw json.RawMessage) (*bool, error) {
	if absent(raw) {
		return nil, nil
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, errors.New("expected boolean")
	}
	return &v, nil
}

// safeID constrains diagnostics and local map keys without assuming numeric source namespaces.
func safeID(s string) bool {
	return s != "" && len(s) <= 128 && !strings.ContainsAny(s, ":/?#\\") && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) })
}

// resolve follows one typed local entity edge only. URLs, recursive references,
// reference-field overrides and mismatched target identities never resolve.
func (d *decoder) resolve(raw json.RawMessage, collection string) (object, string, error) {
	o, err := asObject(raw)
	if err != nil {
		return nil, "", err
	}
	if _, exists := o["$ref"]; exists {
		return nil, "", errors.New("network reference forbidden")
	}
	keyRaw, ref := o["$key"]
	if ref {
		id, err := text(keyRaw)
		if err != nil || !safeID(id) || len(o) != 1 {
			return nil, id, errors.New("invalid local reference")
		}
		target, err := asObject(d.entities[collection][id])
		if err != nil {
			return nil, id, errors.New("unresolved local reference")
		}
		if _, recursive := target["$key"]; recursive {
			return nil, id, errors.New("recursive reference")
		}
		if _, remote := target["$ref"]; remote {
			return nil, id, errors.New("network reference forbidden")
		}
		targetID, err := text(target["id"])
		if err != nil || targetID != id {
			return nil, id, errors.New("mismatched reference identity")
		}
		return target, id, nil
	}
	id, err := text(o["id"])
	if err != nil || !safeID(id) {
		return nil, id, errors.New("missing identity")
	}
	return o, id, nil
}

// uniqueJSON rejects duplicate fields, trailing documents and excessive nesting before typed decoding.
func uniqueJSON(data []byte) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := consumeJSON(d, 0); err != nil {
		return false
	}
	_, err := d.Token()
	return errors.Is(err, io.EOF)
}

// consumeJSON walks tokens without evaluating provider values or retaining an unbounded recursive graph.
func consumeJSON(d *json.Decoder, depth int) error {
	if depth > 64 {
		return errors.New("JSON nesting limit")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			token, err := d.Token()
			if err != nil {
				return err
			}
			key, ok := token.(string)
			if !ok || seen[key] {
				return errors.New("duplicate or invalid field")
			}
			seen[key] = true
			if err := consumeJSON(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := consumeJSON(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return errors.New("unexpected JSON delimiter")
	}
	closing, err := d.Token()
	if err != nil {
		return err
	}
	if (delimiter == '{' && closing != json.Delim('}')) || (delimiter == '[' && closing != json.Delim(']')) {
		return errors.New("mismatched JSON delimiter")
	}
	return nil
}
