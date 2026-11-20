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
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, errors.New("invalid nonnegative integer")
	}
	var v int
	var err error
	if raw[0] == '"' {
		if !stringsAllowed {
			return nil, errors.New("expected integer")
		}
		var s string
		s, err = text(raw)
		if err != nil {
			return nil, err
		}
		v, err = strconv.Atoi(s)
	} else {
		v, err = jsonInteger(raw)
	}
	if err != nil || v < 0 {
		return nil, errors.New("invalid nonnegative integer")
	}
	return &v, nil
}

// jsonInteger normalizes an exact integral JSON number without rounding or
// constructing powers of ten from an untrusted exponent. ESPN may emit 2.0
// for a shootout total; fractional values and out-of-range integers stay invalid.
func jsonInteger(raw json.RawMessage) (int, error) {
	invalid := errors.New("invalid nonnegative integer")
	if !json.Valid(raw) || len(raw) == 0 || (raw[0] != '-' && (raw[0] < '0' || raw[0] > '9')) {
		return 0, invalid
	}
	s := string(raw)
	negative := s[0] == '-'
	if negative {
		s = s[1:]
	}
	var exponentText string
	if at := strings.IndexAny(s, "eE"); at >= 0 {
		s, exponentText = s[:at], s[at+1:]
	}
	var fractionalPlaces int64
	if at := strings.IndexByte(s, '.'); at >= 0 {
		fractionalPlaces = int64(len(s) - at - 1)
		s = s[:at] + s[at+1:]
	}
	digits := strings.TrimLeft(s, "0")
	if digits == "" {
		return 0, nil
	}
	if negative {
		return 0, invalid
	}
	var exponent int64
	if exponentText != "" {
		var err error
		exponent, err = strconv.ParseInt(exponentText, 10, 64)
		if err != nil {
			return 0, invalid
		}
	}
	trailingZeroes := len(digits) - len(strings.TrimRight(digits, "0"))
	if exponent < fractionalPlaces-int64(trailingZeroes) {
		return 0, invalid
	}
	shift := exponent - fractionalPlaces
	if shift < 0 {
		digits = digits[:len(digits)+int(shift)]
	} else {
		maxDigits := len(strconv.Itoa(int(^uint(0) >> 1)))
		if shift > int64(maxDigits-len(digits)) {
			return 0, invalid
		}
		digits += strings.Repeat("0", int(shift))
	}
	return strconv.Atoi(digits)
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
