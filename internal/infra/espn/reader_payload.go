// Reader payload helpers apply bounded patches and validate fixed-origin checkpoint directives.
package espn

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	jsonpatch "github.com/evanphx/json-patch/v5"
)

const (
	readerMaxPatchOperations = 20000
	readerMaxPointerBytes    = 4096
	readerMaxPointerDepth    = 128
	readerMaxCheckpointMID   = int64(999999999999)
)

var (
	errReaderPatch      = errors.New("espn reader: invalid patch")
	errReaderPayload    = errors.New("espn reader: invalid patch payload")
	errReaderCheckpoint = errors.New("espn reader: invalid checkpoint directive")
)

// applyReaderPatch never mutates the prior document or returns partial state on
// failure. Raw JSON nodes retain integer precision throughout RFC6902 handling.
func applyReaderPatch(document, raw []byte) (json.RawMessage, error) {
	if !readerObject(document) || len(raw) == 0 || len(raw) > maxDocumentBytes ||
		!utf8.Valid(raw) || !uniqueJSON(raw) || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		return nil, errReaderPatch
	}
	var operations []object
	if json.Unmarshal(raw, &operations) != nil || operations == nil || len(operations) > readerMaxPatchOperations {
		return nil, errReaderPatch
	}
	for _, operation := range operations {
		var kind string
		if operation == nil || json.Unmarshal(operation["op"], &kind) != nil {
			return nil, errReaderPatch
		}
		switch kind {
		case "add", "replace", "test":
			if _, exists := operation["value"]; !exists {
				return nil, errReaderPatch
			}
		case "remove", "move", "copy":
		default:
			return nil, errReaderPatch
		}
		if !readerPointer(operation["path"]) {
			return nil, errReaderPatch
		}
		if (kind == "move" || kind == "copy") && !readerPointer(operation["from"]) {
			return nil, errReaderPatch
		}
	}
	patch, err := jsonpatch.DecodePatch(raw)
	if err != nil {
		return nil, errReaderPatch
	}
	result, err := patch.ApplyWithOptions(document, &jsonpatch.ApplyOptions{
		SupportNegativeIndices:   false,
		AccumulatedCopySizeLimit: maxDocumentBytes,
	})
	if err != nil || !readerObject(result) {
		return nil, errReaderPatch
	}
	return result, nil
}

// readerPointer accepts RFC6901 escapes without allowing unbounded path work.
func readerPointer(raw json.RawMessage) bool {
	if absent(raw) {
		return false
	}
	var path string
	if json.Unmarshal(raw, &path) != nil || len(path) > readerMaxPointerBytes ||
		strings.Count(path, "/") > readerMaxPointerDepth || (path != "" && path[0] != '/') {
		return false
	}
	for index := 0; index < len(path); index++ {
		if path[index] == '~' {
			index++
			if index >= len(path) || (path[index] != '0' && path[index] != '1') {
				return false
			}
		}
	}
	return true
}

// readerObject establishes the strict bounded root shared by checkpoints and patches.
func readerObject(raw []byte) bool {
	if len(raw) == 0 || len(raw) > maxDocumentBytes || !utf8.Valid(raw) || !uniqueJSON(raw) {
		return false
	}
	_, err := asObject(raw)
	return err == nil
}

// decodeReaderPayload accepts only the observed inner envelope: an array or
// JSON-string pl, optionally base64/zlib compressed with the numeric marker 1.
func decodeReaderPayload(payload string) ([]byte, error) {
	if len(payload) == 0 || len(payload) > readerMaxFrameBytes || !utf8.ValidString(payload) || !uniqueJSON([]byte(payload)) {
		return nil, errReaderPayload
	}
	envelope, err := asObject([]byte(payload))
	if err != nil || absent(envelope["pl"]) {
		return nil, errReaderPayload
	}
	compression := 0
	if marker, exists := envelope["~c"]; exists {
		if absent(marker) || json.Unmarshal(marker, &compression) != nil || (compression != 0 && compression != 1) {
			return nil, errReaderPayload
		}
	}
	var raw []byte
	if compression == 0 {
		part := bytes.TrimSpace(envelope["pl"])
		if len(part) > 0 && part[0] == '"' {
			var decoded string
			if json.Unmarshal(part, &decoded) != nil {
				return nil, errReaderPayload
			}
			raw = []byte(decoded)
		} else {
			raw = part
		}
	} else {
		var encoded string
		if json.Unmarshal(envelope["pl"], &encoded) != nil || encoded == "" {
			return nil, errReaderPayload
		}
		compressed, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil {
			return nil, errReaderPayload
		}
		source := bytes.NewReader(compressed)
		inflater, err := zlib.NewReader(source)
		if err != nil {
			return nil, errReaderPayload
		}
		raw, err = io.ReadAll(io.LimitReader(inflater, maxDocumentBytes+1))
		closeErr := inflater.Close()
		if err != nil || closeErr != nil || source.Len() != 0 {
			return nil, errReaderPayload
		}
	}
	if len(raw) == 0 || len(raw) > maxDocumentBytes || !utf8.Valid(raw) || !uniqueJSON(raw) ||
		!bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		return nil, errReaderPayload
	}
	return raw, nil
}

// readerCheckpointVersion returns only a validated same-topic target version.
// The caller reconstructs the URL; the source URL is never a fetch destination.
func readerCheckpointVersion(payload string, useCDN bool, topic string, wireMID int64) (int64, bool, error) {
	if len(payload) > readerMaxFrameBytes || !utf8.ValidString(payload) || !uniqueJSON([]byte(payload)) {
		return 0, false, errReaderCheckpoint
	}
	fields, err := asObject([]byte(payload))
	if err != nil {
		if useCDN {
			return 0, false, errReaderCheckpoint
		}
		return 0, false, nil
	}
	if marker, exists := fields["useCDN"]; exists {
		var flag bool
		if absent(marker) || json.Unmarshal(marker, &flag) != nil {
			return 0, false, errReaderCheckpoint
		}
		useCDN = useCDN || flag
	}
	if !useCDN {
		return 0, false, nil
	}
	var target string
	if json.Unmarshal(fields["edgeUrl"], &target) != nil || !readerCheckpointTopic(topic) ||
		wireMID < 1 || wireMID > readerMaxCheckpointMID {
		return 0, false, errReaderCheckpoint
	}
	prefix := readerCheckpointBase + topic + "/message/"
	if !strings.HasPrefix(target, prefix) || !strings.HasSuffix(target, "/checkpoint") {
		return 0, false, errReaderCheckpoint
	}
	versionText := strings.TrimSuffix(strings.TrimPrefix(target, prefix), "/checkpoint")
	version, err := strconv.ParseInt(versionText, 10, 64)
	if err != nil || version < 1 || version > readerMaxCheckpointMID || version > wireMID ||
		strconv.FormatInt(version, 10) != versionText || target != readerCheckpointURL(topic, version) {
		return 0, false, errReaderCheckpoint
	}
	return version, true, nil
}

// readerCheckpointTopic excludes URL syntax even if a caller bypasses topic construction.
func readerCheckpointTopic(topic string) bool {
	if len(topic) > 128 || !strings.HasPrefix(topic, "gp-soccer-") || len(topic) <= len("gp-soccer-") {
		return false
	}
	for _, character := range topic {
		switch {
		case character >= 'a' && character <= 'z', character >= '0' && character <= '9', character == '.', character == '-', character == '_':
		default:
			return false
		}
	}
	return true
}
