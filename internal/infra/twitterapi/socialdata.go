// SocialData wire translation reuses the reviewed X-search page and media contract.
package twitterapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

const (
	socialDataOrigin = "https://api.socialdata.tools"
	socialDataPath   = "/twitter/search"
)

// socialDataWirePage requires explicit inventory and cursor evidence. A missing
// cursor must not silently turn an incomplete provider response into exhaustion.
type socialDataWirePage struct {
	Tweets     json.RawMessage `json:"tweets"`
	NextCursor json.RawMessage `json:"next_cursor"`
	Status     *string         `json:"status"`
	Success    *bool           `json:"success"`
	Error      json.RawMessage `json:"error"`
	Errors     json.RawMessage `json:"errors"`
}

// socialDataWireTweet uses string identity and root media only. Numeric IDs,
// quoted posts and retweets never supply replacement identity or video evidence.
type socialDataWireTweet struct {
	ID        string        `json:"id_str"`
	Text      *string       `json:"full_text"`
	CreatedAt string        `json:"tweet_created_at"`
	Entities  *wireEntities `json:"entities"`
}

// socialDataRequest leaves validation, admission and retries to the common
// client while confining its bearer credential to the fixed reviewed origin.
func socialDataRequest(ctx context.Context, key, query, cursor string) (*http.Request, error) {
	params := url.Values{"query": {query}, "type": {"Latest"}, "cursor": {cursor}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, socialDataOrigin+socialDataPath+"?"+params.Encode(), nil)
	if err != nil {
		return nil, &APIError{Class: ClassInvalidRequest}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// decodeSocialDataPage translates the provider's observed root-media shape,
// then applies the same cursor, identity and rendition checks as TwitterAPI.io.
func decodeSocialDataPage(body []byte, requestedCursor string) (Page, error) {
	var raw socialDataWirePage
	if err := json.Unmarshal(body, &raw); err != nil ||
		len(raw.Tweets) == 0 || string(raw.Tweets) == "null" || len(raw.NextCursor) == 0 ||
		(raw.Status != nil && *raw.Status != "success" && *raw.Status != "ok") ||
		(raw.Success != nil && !*raw.Success) || semanticError(raw.Error) || semanticError(raw.Errors) {
		return Page{}, errInvalidPage
	}
	var rawTweets []socialDataWireTweet
	if err := json.Unmarshal(raw.Tweets, &rawTweets); err != nil || rawTweets == nil {
		return Page{}, errInvalidPage
	}
	var cursor *string
	if err := json.Unmarshal(raw.NextCursor, &cursor); err != nil {
		return Page{}, errInvalidPage
	}
	nextCursor := ""
	if cursor != nil {
		nextCursor = *cursor
	}
	tweets := make([]wireTweet, len(rawTweets))
	for index, tweet := range rawTweets {
		tweets[index] = wireTweet{ID: tweet.ID, Text: tweet.Text, CreatedAt: tweet.CreatedAt, Extended: tweet.Entities}
	}
	return normalizePage(tweets, nextCursor != "", nextCursor, requestedCursor)
}
