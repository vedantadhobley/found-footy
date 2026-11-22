// Native clip details establish exact football play binding independently of headline text.
package espn

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	mediaDetailBase      = "https://content.core.api.espn.com/v1/video/clips/"
	mediaDetailBodyLimit = 1 << 20
	mediaPlayLimit       = 128
)

// MediaDetail fetches one fixed native clip route. Responses and $refs never
// choose another endpoint; the shared client refuses redirects and bounds time.
func (c *ScheduleClient) MediaDetail(ctx context.Context, clipID string) (MediaClip, error) {
	if !readerMatchPattern.MatchString(clipID) {
		return MediaClip{}, &ScheduleError{Reason: ScheduleInvalidRequest, Stage: "media_detail"}
	}
	raw, err := c.getBounded(ctx, mediaDetailBase+clipID, "media_detail", mediaDetailBodyLimit)
	if err != nil {
		return MediaClip{}, err
	}
	return decodeMediaDetail(raw, clipID)
}

// decodeMediaDetail requires one exact clip and a native game ID. An absent or
// empty plays inventory remains unbound rather than inferred from its headline.
func decodeMediaDetail(raw []byte, clipID string) (MediaClip, error) {
	fail := func(reason ScheduleFailure) (MediaClip, error) {
		return MediaClip{}, &ScheduleError{Reason: reason, Stage: "media_detail"}
	}
	root, err := asObject(raw)
	if err != nil {
		return fail(ScheduleDocument)
	}
	count, err := number(root["resultsCount"], false)
	if err != nil || count == nil {
		return fail(ScheduleDocument)
	}
	var rows []json.RawMessage
	if absent(root["videos"]) || json.Unmarshal(root["videos"], &rows) != nil || rows == nil {
		return fail(ScheduleDocument)
	}
	if *count == 0 && len(rows) == 0 {
		return fail(ScheduleInventory)
	}
	if *count != 1 || len(rows) != 1 {
		return fail(ScheduleConflict)
	}
	o, err := asObject(rows[0])
	if err != nil {
		return fail(ScheduleDocument)
	}
	gameID, err := mediaNativeID(o["gameId"])
	if err != nil {
		return fail(ScheduleDocument)
	}
	clip, err := decodeMediaClip(rows[0], football.MatchID(gameID))
	if err != nil {
		var source *ScheduleError
		if errors.As(err, &source) {
			return fail(source.Reason)
		}
		return fail(ScheduleDocument)
	}
	if clip.ID != clipID {
		return fail(ScheduleConflict)
	}
	return clip, nil
}

// mediaPlays accepts bounded inline native identities, never remote/local refs.
func mediaPlays(raw json.RawMessage) ([]football.PlayID, error) {
	if absent(raw) {
		return nil, nil
	}
	var rows []json.RawMessage
	if json.Unmarshal(raw, &rows) != nil || rows == nil {
		return nil, &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	}
	if len(rows) > mediaPlayLimit {
		return nil, &ScheduleError{Reason: ScheduleLimit, Stage: "media"}
	}
	ids := make([]football.PlayID, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		o, err := asObject(row)
		if err != nil {
			return nil, &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
		}
		id, err := mediaNativeID(o["id"])
		if err != nil || seen[id] {
			return nil, &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
		}
		seen[id] = true
		ids = append(ids, football.PlayID(id))
	}
	return ids, nil
}
