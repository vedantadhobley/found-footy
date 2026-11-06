// Reader payload regressions use small synthetic envelopes and never call upstream services.
package espn

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// readerTestEnvelope creates the observed inner envelope without embedding private source data.
func readerTestEnvelope(t *testing.T, raw string, compression int) string {
	t.Helper()
	var payload any = json.RawMessage(raw)
	if compression == 1 {
		var compressed bytes.Buffer
		writer := zlib.NewWriter(&compressed)
		if _, err := writer.Write([]byte(raw)); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		payload = base64.StdEncoding.EncodeToString(compressed.Bytes())
	}
	envelope, err := json.Marshal(map[string]any{"~c": compression, "pl": payload})
	if err != nil {
		t.Fatal(err)
	}
	return string(envelope)
}

// TestReaderPatchRFC6902 preserves all six operations, escapes and large integer identities.
func TestReaderPatchRFC6902(t *testing.T) {
	document := []byte(`{"id":9007199254740993,"a":{"n":1},"list":[1,2,3],"a/b":{"~key":9},"gone":true}`)
	before := bytes.Clone(document)
	patch := []byte(`[
		{"op":"test","path":"/id","value":9007199254740993},
		{"op":"copy","from":"/a","path":"/b"},
		{"op":"replace","path":"/a/n","value":2},
		{"op":"move","from":"/list/0","path":"/list/2"},
		{"op":"add","path":"/list/-","value":4},
		{"op":"replace","path":"/a~1b/~0key","value":8},
		{"op":"remove","path":"/gone"},
		{"op":"test","path":"/b/n","value":1}
	]`)
	got, err := applyReaderPatch(document, patch)
	if err != nil || !json.Valid(got) {
		t.Fatalf("valid patch failed: %v", err)
	}
	var state struct {
		ID   json.Number `json:"id"`
		A, B struct{ N int }
		List []int
		Gone *bool
	}
	if err := json.Unmarshal(got, &state); err != nil || state.ID != "9007199254740993" ||
		state.A.N != 2 || state.B.N != 1 || fmt.Sprint(state.List) != "[2 3 1 4]" || state.Gone != nil {
		t.Fatalf("patch lost precision or operation semantics: %v %s", err, got)
	}
	if !bytes.Equal(document, before) || !bytes.Contains(got, []byte(`"~key":8`)) {
		t.Fatal("patch changed prior bytes or mishandled pointer escapes")
	}
	if _, err := applyReaderPatch(document, []byte(`[{"op":"test","path":"/id","value":9007199254740992}]`)); err == nil {
		t.Fatal("distinct large integer passed test")
	}
	if got, err := applyReaderPatch(document, []byte(`[]`)); err != nil || !bytes.Equal(got, document) {
		t.Fatalf("explicit empty patch failed: %v", err)
	}
	if got, err := applyReaderPatch(document, []byte(`[{"op":"replace","path":"","value":{"replacement":true}}]`)); err != nil || string(got) != `{"replacement":true}` {
		t.Fatalf("object root replacement failed: %v", err)
	}
}

// TestReaderPatchRejectsMalformedAndNonObjectState protects the prior complete document atomically.
func TestReaderPatchRejectsMalformedAndNonObjectState(t *testing.T) {
	document := []byte(`{"a":[1,2],"n":1}`)
	before := bytes.Clone(document)
	tests := map[string]string{
		"missing":             ``,
		"null":                `null`,
		"object":              `{}`,
		"null operation":      `[null]`,
		"missing operation":   `[{"path":"/n","value":2}]`,
		"unsupported":         `[{"op":"merge","path":"/n","value":2}]`,
		"missing path":        `[{"op":"replace","value":2}]`,
		"null path":           `[{"op":"replace","path":null,"value":2}]`,
		"relative path":       `[{"op":"replace","path":"n","value":2}]`,
		"bad escape":          `[{"op":"replace","path":"/~2","value":2}]`,
		"unfinished escape":   `[{"op":"replace","path":"/~","value":2}]`,
		"missing value":       `[{"op":"replace","path":"/n"}]`,
		"missing copy source": `[{"op":"copy","path":"/b"}]`,
		"null move source":    `[{"op":"move","from":null,"path":"/b"}]`,
		"negative index":      `[{"op":"remove","path":"/a/-1"}]`,
		"out of bounds":       `[{"op":"remove","path":"/a/2"}]`,
		"bad descendant move": `[{"op":"move","from":"/a","path":"/a/0/child"}]`,
		"scalar root":         `[{"op":"replace","path":"","value":1}]`,
		"array root":          `[{"op":"replace","path":"","value":[]}]`,
		"null root":           `[{"op":"replace","path":"","value":null}]`,
		"duplicate fields":    `[{"op":"replace","op":"remove","path":"/n","value":2}]`,
		"duplicate value":     `[{"op":"replace","path":"/n","value":{"x":1,"x":2}}]`,
		"trailing document":   `[] []`,
		"partial failure":     `[{"op":"replace","path":"/n","value":2},{"op":"remove","path":"/PRIVATE_TOKEN"}]`,
	}
	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := applyReaderPatch(document, []byte(raw))
			if err != errReaderPatch || got != nil || !bytes.Equal(document, before) {
				t.Fatalf("invalid patch altered state or exposed a library error: %v", err)
			}
		})
	}
	for _, invalid := range [][]byte{nil, []byte(`null`), []byte(`[]`), []byte(`{"n":1,"n":2}`), {'{', '"', 0xff, '"', ':', '1', '}'}} {
		if got, err := applyReaderPatch(invalid, []byte(`[]`)); err != errReaderPatch || got != nil {
			t.Fatal("invalid prior document accepted")
		}
	}
}

// TestReaderPatchBounds limits path work, copied bytes, JSON depth and final document size.
func TestReaderPatchBounds(t *testing.T) {
	for name, raw := range map[string][]byte{
		"operations": []byte("[" + strings.Repeat(`{"op":"test","path":"","value":{}},`, readerMaxPatchOperations) + `{"op":"test","path":"","value":{}}]`),
		"path bytes": []byte(fmt.Sprintf(`[{"op":"add","path":%q,"value":0}]`, "/"+strings.Repeat("x", readerMaxPointerBytes))),
		"path depth": []byte(fmt.Sprintf(`[{"op":"add","path":%q,"value":0}]`, strings.Repeat("/x", readerMaxPointerDepth+1))),
		"JSON depth": []byte(`[{"op":"add","path":"/n","value":` + strings.Repeat("[", 66) + "0" + strings.Repeat("]", 66) + `}]`),
		"patch size": bytes.Repeat([]byte(" "), maxDocumentBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := applyReaderPatch([]byte(`{}`), raw); err != errReaderPatch || got != nil {
				t.Fatal("resource bound not enforced")
			}
		})
	}
	large, err := json.Marshal(map[string]string{"large": strings.Repeat("x", maxDocumentBytes/2)})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := applyReaderPatch(large, []byte(`[{"op":"copy","from":"/large","path":"/other"}]`)); err != errReaderPatch || got != nil {
		t.Fatal("final document exceeded size bound")
	}
	chunk, err := json.Marshal(map[string]string{"large": strings.Repeat("x", maxDocumentBytes/4+1)})
	if err != nil {
		t.Fatal(err)
	}
	work := "[" + strings.Repeat(`{"op":"copy","from":"/large","path":"/tmp"},{"op":"remove","path":"/tmp"},`, 3) + `{"op":"copy","from":"/large","path":"/tmp"}]`
	if got, err := applyReaderPatch(chunk, []byte(work)); err != errReaderPatch || got != nil {
		t.Fatal("cumulative copy growth exceeded its bound despite a small final state")
	}
	if _, err := applyReaderPatch(bytes.Repeat([]byte(" "), maxDocumentBytes+1), []byte(`[]`)); err != errReaderPatch {
		t.Fatal("oversized prior document accepted")
	}
}

// TestReaderPayloadObservedForms accepts raw/string pl and bounded zlib without new wire formats.
func TestReaderPayloadObservedForms(t *testing.T) {
	patch := `[{"op":"replace","path":"/id","value":9007199254740993}]`
	for name, payload := range map[string]string{
		"raw":                 `{"pl":` + patch + `}`,
		"uncompressed marker": readerTestEnvelope(t, patch, 0),
		"string":              fmt.Sprintf(`{"pl":%q}`, patch),
		"compressed":          readerTestEnvelope(t, patch, 1),
		"explicit empty":      `{"pl":[]}`,
		"empty string array":  `{"pl":"[]"}`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := decodeReaderPayload(payload)
			want := patch
			if strings.HasPrefix(name, "empty") || name == "explicit empty" {
				want = `[]`
			}
			if err != nil || string(got) != want {
				t.Fatalf("observed envelope failed: %v", err)
			}
		})
	}
}

// TestReaderPayloadFailuresAreExplicit rejects the prior missing-pl bug and malformed compression.
func TestReaderPayloadFailuresAreExplicit(t *testing.T) {
	for name, payload := range map[string]string{
		"empty":              ``,
		"object":             `{}`,
		"direct array":       `[]`,
		"null":               `null`,
		"missing pl":         `{"ts":123}`,
		"null pl":            `{"pl":null}`,
		"empty pl":           `{"pl":""}`,
		"whitespace pl":      `{"pl":"  "}`,
		"object pl":          `{"pl":{}}`,
		"scalar pl":          `{"pl":1}`,
		"string object pl":   `{"pl":"{}"}`,
		"null compression":   `{"~c":null,"pl":[]}`,
		"string compression": `{"~c":"1","pl":"[]"}`,
		"bool compression":   `{"~c":true,"pl":[]}`,
		"float compression":  `{"~c":1.0,"pl":"[]"}`,
		"other compression":  `{"~c":2,"pl":"[]"}`,
		"bad base64":         `{"~c":1,"pl":"PRIVATE_TOKEN"}`,
		"bad zlib":           `{"~c":1,"pl":"W10="}`,
		"compressed raw":     `{"~c":1,"pl":[]}`,
		"duplicate field":    `{"pl":[],"pl":[]}`,
		"duplicate string":   `{"pl":"[{\"op\":\"add\",\"op\":\"remove\",\"path\":\"/n\"}]"}`,
		"trailing JSON":      `{"pl":[]} {}`,
		"invalid UTF8":       string([]byte{'{', '"', 0xff, '"', ':', '1', '}'}),
		"frame size":         strings.Repeat(" ", readerMaxFrameBytes+1),
		"inflation":          readerTestEnvelope(t, strings.Repeat(" ", maxDocumentBytes+1), 1),
		"inflated object":    readerTestEnvelope(t, `{}`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := decodeReaderPayload(payload); err != errReaderPayload || got != nil {
				t.Fatalf("invalid payload accepted or source error leaked: %v", err)
			}
		})
	}
	var compressedEnvelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(readerTestEnvelope(t, `[]`, 1)), &compressedEnvelope); err != nil {
		t.Fatal(err)
	}
	var encoded string
	if err := json.Unmarshal(compressedEnvelope["pl"], &encoded); err != nil {
		t.Fatal(err)
	}
	compressed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range [][]byte{compressed[:len(compressed)-1], append(bytes.Clone(compressed), 'x')} {
		payload := fmt.Sprintf(`{"~c":1,"pl":%q}`, base64.StdEncoding.EncodeToString(body))
		if got, err := decodeReaderPayload(payload); err != errReaderPayload || got != nil {
			t.Fatal("truncated or trailing compressed data accepted")
		}
	}
}

// readerTestCDN constructs a synthetic observed replacement directive with a fixed target.
func readerTestCDN(target string) string {
	return fmt.Sprintf(`{"useCDN":true,"edgeUrl":%q}`, target)
}

// TestReaderCheckpointDirectiveForms keeps target version distinct from the wire MID.
func TestReaderCheckpointDirectiveForms(t *testing.T) {
	const topic = "gp-soccer-ger.1-12345"
	target := readerCheckpointURL(topic, 710)
	for _, test := range []struct {
		name, payload string
		outer         bool
		wire, want    int64
		cdn           bool
	}{
		{"inner", readerTestCDN(target), false, 711, 710, true},
		{"outer", fmt.Sprintf(`{"edgeUrl":%q}`, target), true, 711, 710, true},
		{"outer with false inner", fmt.Sprintf(`{"useCDN":false,"edgeUrl":%q}`, target), true, 711, 710, true},
		{"same version", readerTestCDN(target), false, 710, 710, true},
		{"maximum", readerTestCDN(readerCheckpointURL(topic, readerMaxCheckpointMID)), false, readerMaxCheckpointMID, readerMaxCheckpointMID, true},
		{"raw pl", `{"pl":[]}`, false, 711, 0, false},
		{"string pl", `{"pl":"[]"}`, false, 711, 0, false},
		{"false", `{"useCDN":false,"pl":[]}`, false, 711, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			version, cdn, err := readerCheckpointVersion(test.payload, test.outer, topic, test.wire)
			if err != nil || version != test.want || cdn != test.cdn {
				t.Fatalf("wrong directive result: version=%d CDN=%v error=%v", version, cdn, err)
			}
		})
	}
}

// TestReaderCheckpointRejectsUnsafeTargets ensures no untrusted URL reaches the fetch path.
func TestReaderCheckpointRejectsUnsafeTargets(t *testing.T) {
	const topic = "gp-soccer-ger.1-12345"
	valid := readerCheckpointURL(topic, 710)
	for name, target := range map[string]string{
		"http":              strings.Replace(valid, "https:", "http:", 1),
		"host alias":        strings.Replace(valid, "fcast.espncdn.com", "fcast.espncdn.com.evil.invalid", 1),
		"host case":         strings.Replace(valid, "fcast.espncdn.com", "FCAST.espncdn.com", 1),
		"port":              strings.Replace(valid, "fcast.espncdn.com", "fcast.espncdn.com:443", 1),
		"credentials":       strings.Replace(valid, "https://", "https://user@", 1),
		"query":             valid + "?PRIVATE_TOKEN",
		"empty query":       valid + "?",
		"fragment":          valid + "#PRIVATE_TOKEN",
		"other topic":       readerCheckpointURL("gp-soccer-eng.1-12345", 710),
		"dot segment":       strings.Replace(valid, "/message/", "/ignored/../message/", 1),
		"escaped version":   strings.Replace(valid, "/710/", "/%37%31%30/", 1),
		"escaped topic":     strings.Replace(valid, "ger.1", "ger%2e1", 1),
		"leading zero":      strings.Replace(valid, "/710/", "/0710/", 1),
		"plus version":      strings.Replace(valid, "/710/", "/+710/", 1),
		"decimal version":   strings.Replace(valid, "/710/", "/710.0/", 1),
		"zero version":      readerCheckpointURL(topic, 0),
		"negative version":  readerCheckpointURL(topic, -1),
		"future version":    readerCheckpointURL(topic, 712),
		"excess version":    readerCheckpointURL(topic, readerMaxCheckpointMID+1),
		"trailing slash":    valid + "/",
		"trailing space":    valid + " ",
		"relative protocol": strings.TrimPrefix(valid, "https:"),
	} {
		t.Run(name, func(t *testing.T) {
			version, cdn, err := readerCheckpointVersion(readerTestCDN(target), false, topic, 711)
			if err != errReaderCheckpoint || version != 0 || cdn {
				t.Fatalf("unsafe target accepted or source error leaked: %v", err)
			}
		})
	}
	for _, payload := range []string{
		`{"useCDN":true}`, `{"useCDN":true,"edgeUrl":null}`, `{"useCDN":true,"edgeUrl":710}`,
		`{"useCDN":null}`, `{"useCDN":"true"}`, `{"useCDN":1}`, `{"useCDN":true,"useCDN":false}`,
		`{"edgeUrl":`, `{}`, `null`, `[]`,
	} {
		if version, cdn, err := readerCheckpointVersion(payload, true, topic, 711); err != errReaderCheckpoint || version != 0 || cdn {
			t.Fatal("malformed or missing directive accepted")
		}
	}
	for _, wire := range []int64{0, -1, readerMaxCheckpointMID + 1} {
		if _, _, err := readerCheckpointVersion(readerTestCDN(valid), false, topic, wire); err != errReaderCheckpoint {
			t.Fatal("invalid wire version accepted")
		}
	}
	unsafeTopic := "gp-soccer-../other"
	if _, _, err := readerCheckpointVersion(readerTestCDN(readerCheckpointURL(unsafeTopic, 710)), false, unsafeTopic, 711); err != errReaderCheckpoint {
		t.Fatal("URL syntax accepted in a caller-provided topic")
	}
}
