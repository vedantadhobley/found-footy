// Schedule acquisition follows source team membership across competitions without owning canonical identity or reconciliation.
package espn

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	scheduleSiteBase       = "https://site.api.espn.com/apis/site/v2/sports/soccer/"
	scheduleBodyLimit      = 10 << 20
	scheduleInventoryLimit = 1000
	scheduleHydrateLimit   = 128
	scheduleTrackedLimit   = 4096
	scheduleWindowLimit    = 14 * 24 * time.Hour
)

// ScheduleFailure distinguishes bounded source failures from a usable empty inventory.
type ScheduleFailure string

const (
	ScheduleInvalidRequest ScheduleFailure = "invalid_request"
	ScheduleTransport      ScheduleFailure = "transport"
	ScheduleHTTP           ScheduleFailure = "http"
	ScheduleAccess         ScheduleFailure = "access_refused"
	ScheduleRateLimited    ScheduleFailure = "rate_limited"
	ScheduleDocument       ScheduleFailure = "invalid_document"
	ScheduleInventory      ScheduleFailure = "incomplete_inventory"
	ScheduleConflict       ScheduleFailure = "identity_conflict"
	ScheduleLimit          ScheduleFailure = "limit_exceeded"
)

// ScheduleError preserves safe status/backoff and cancellation, never source bodies or URLs.
type ScheduleError struct {
	Reason     ScheduleFailure
	Stage      string
	HTTPStatus int
	RetryAfter time.Duration
	cause      error
}

// Error contains only adapter-owned enums and numeric response status.
func (e *ScheduleError) Error() string {
	return fmt.Sprintf("espn: schedule %s at %s (HTTP %d)", e.Reason, e.Stage, e.HTTPStatus)
}

// Unwrap keeps errors.Is cancellation/deadline checks useful without exposing transport errors.
func (e *ScheduleError) Unwrap() error { return e.cause }

// ScheduleClient owns bounded HTTP acquisition and optional competition metadata
// caching; no persistence, automatic retry loops or workers run here.
type ScheduleClient struct {
	http          *http.Client
	ins           *Instruments
	competitionMu sync.Mutex
	competitions  map[competitionMetadataKey]*competitionMetadataEntry
}

// NewScheduleClient copies caller configuration, bounds deadlines and refuses redirects before any request occurs.
func NewScheduleClient(client *http.Client, ins *Instruments) (*ScheduleClient, error) {
	if ins == nil {
		return nil, &ScheduleError{Reason: ScheduleInvalidRequest, Stage: "client"}
	}
	c := http.Client{Timeout: readerHTTPTimeout}
	if client != nil {
		c = *client
		if c.Timeout <= 0 || c.Timeout > readerHTTPTimeout {
			c.Timeout = readerHTTPTimeout
		}
	}
	if c.Transport == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.MaxIdleConns, transport.MaxIdleConnsPerHost = 8, 4
		transport.IdleConnTimeout = time.Minute
		c.Transport = transport
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &ScheduleClient{http: &c, ins: ins, competitions: make(map[competitionMetadataKey]*competitionMetadataEntry)}, nil
}

// Close releases idle HTTP connections; callers cancel in-flight methods through their contexts.
func (c *ScheduleClient) Close() { c.http.CloseIdleConnections() }

// Membership returns one explicit seed-season roster, never a best-effort or guessed season.
func (c *ScheduleClient) Membership(ctx context.Context, slug string, season int) ([]football.Team, error) {
	if !readerLeaguePattern.MatchString(slug) || len(slug) > 64 || season < 1900 || season > 9999 {
		return nil, &ScheduleError{Reason: ScheduleInvalidRequest, Stage: "membership"}
	}
	query := url.Values{"season": {strconv.Itoa(season)}, "limit": {strconv.Itoa(scheduleInventoryLimit)}}
	raw, err := c.get(ctx, scheduleSiteBase+slug+"/teams?"+query.Encode(), "membership")
	if err != nil {
		return nil, err
	}
	return decodeScheduleMembership(raw, slug, season)
}

// Discover queries adjacent source dates, filters actual UTC kickoffs and native
// team IDs, then corroborates each selected match through a header-only summary.
// The whole result fails on uncertainty; callers must not replace their inventory
// or membership with failed/partial output. The maximum is seventeen date GETs
// and 128 selected-match summary GETs. Optional league enrichment is bounded
// separately and shared only within this client; it cannot reject an inventory.
func (c *ScheduleClient) Discover(ctx context.Context, from, until time.Time, tracked []football.TeamID) ([]football.Match, error) {
	if from.IsZero() || until.IsZero() || !until.After(from) || until.Sub(from) > scheduleWindowLimit || len(tracked) == 0 || len(tracked) > scheduleTrackedLimit {
		return nil, &ScheduleError{Reason: ScheduleInvalidRequest, Stage: "scoreboard"}
	}
	ids := make(map[football.TeamID]bool, len(tracked))
	for _, id := range tracked {
		if !readerMatchPattern.MatchString(string(id)) {
			return nil, &ScheduleError{Reason: ScheduleInvalidRequest, Stage: "scoreboard"}
		}
		ids[id] = true
	}
	from, until = from.UTC(), until.UTC()
	first := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	lastDay := until.Add(-time.Nanosecond)
	last := time.Date(lastDay.Year(), lastDay.Month(), lastDay.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	all := make(map[football.MatchID]scheduleBoardRow)
	for date := first; !date.After(last); date = date.AddDate(0, 0, 1) {
		query := url.Values{"dates": {date.Format("20060102")}, "limit": {strconv.Itoa(scheduleInventoryLimit)}}
		raw, err := c.get(ctx, scheduleSiteBase+"all/scoreboard?"+query.Encode(), "scoreboard")
		if err != nil {
			return nil, err
		}
		rows, err := decodeScheduleBoard(raw)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if old, exists := all[row.id]; exists {
				if old.scheduleIdentity != row.scheduleIdentity {
					return nil, &ScheduleError{Reason: ScheduleConflict, Stage: "scoreboard"}
				}
				// A slot label on either adjacent date disqualifies that side only.
				row.homePlaceholder = row.homePlaceholder || old.homePlaceholder
				row.awayPlaceholder = row.awayPlaceholder || old.awayPlaceholder
			}
			all[row.id] = row
		}
	}
	selected := make([]scheduleBoardRow, 0)
	for _, row := range all {
		// Tracked IDs can come from a cached roster or an older activity input.
		trackedTeam := (ids[row.home] && !row.homePlaceholder) || (ids[row.away] && !row.awayPlaceholder)
		if !row.kickoff.Before(from) && row.kickoff.Before(until) && trackedTeam {
			selected = append(selected, row)
		}
	}
	if len(selected) > scheduleHydrateLimit {
		return nil, &ScheduleError{Reason: ScheduleLimit, Stage: "summary"}
	}
	sort.Slice(selected, func(i, j int) bool {
		if selected[i].kickoff.Equal(selected[j].kickoff) {
			return selected[i].id < selected[j].id
		}
		return selected[i].kickoff.Before(selected[j].kickoff)
	})
	out := make([]football.Match, 0, len(selected))
	for _, row := range selected {
		query := url.Values{"event": {string(row.id)}}
		raw, err := c.get(ctx, scheduleSiteBase+"all/summary?"+query.Encode(), "summary")
		if err != nil {
			return nil, err
		}
		match, err := decodeScheduleSummary(raw, row.scheduleIdentity)
		if err != nil {
			return nil, err
		}
		// The summary corroborates IDs but can carry newer participant labels.
		if (ids[match.Home.ID] && !row.homePlaceholder && !schedulePlaceholder(match.Home.ID, match.Home.Name)) ||
			(ids[match.Away.ID] && !row.awayPlaceholder && !schedulePlaceholder(match.Away.ID, match.Away.Name)) {
			out = append(out, match)
		}
	}
	for i := range out {
		c.enrichCompetition(ctx, &out[i])
	}
	if err := ctx.Err(); err != nil {
		return nil, &ScheduleError{Reason: ScheduleTransport, Stage: "scoreboard", cause: err}
	}
	return out, nil
}

// get bounds fixed-endpoint GETs and records only fixed stage/outcome labels.
func (c *ScheduleClient) get(ctx context.Context, endpoint, stage string) ([]byte, error) {
	return c.getBounded(ctx, endpoint, stage, scheduleBodyLimit)
}

// getBounded permits smaller optional documents without weakening the ordinary
// schedule parser's fixed deadlines, response checks or HTTP instrumentation.
func (c *ScheduleClient) getBounded(ctx context.Context, endpoint, stage string, limit int64) ([]byte, error) {
	started, outcome := time.Now(), "success"
	defer func() {
		c.ins.httpRequests.WithLabelValues(stage, outcome).Inc()
		c.ins.httpDuration.WithLabelValues(stage, outcome).Observe(time.Since(started).Seconds())
	}()
	callCtx, cancel := context.WithTimeout(ctx, readerHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		outcome = string(ScheduleInvalidRequest)
		return nil, &ScheduleError{Reason: ScheduleInvalidRequest, Stage: stage}
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		outcome = string(ScheduleTransport)
		return nil, &ScheduleError{Reason: ScheduleTransport, Stage: stage, cause: scheduleCancellation(ctx, callCtx, err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		reason := ScheduleHTTP
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			reason = ScheduleAccess
		case http.StatusTooManyRequests:
			reason = ScheduleRateLimited
		}
		outcome = string(reason)
		return nil, &ScheduleError{Reason: reason, Stage: stage, HTTPStatus: resp.StatusCode, RetryAfter: min(readerRetryAfter(resp.Header.Get("Retry-After"), time.Now()), 24*time.Hour)}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		outcome = string(ScheduleTransport)
		return nil, &ScheduleError{Reason: ScheduleTransport, Stage: stage, cause: scheduleCancellation(ctx, callCtx, err)}
	}
	if int64(len(raw)) > limit || !utf8.Valid(raw) || !uniqueJSON(raw) {
		outcome = string(ScheduleDocument)
		return nil, &ScheduleError{Reason: ScheduleDocument, Stage: stage}
	}
	if _, err := asObject(raw); err != nil {
		outcome = string(ScheduleDocument)
		return nil, &ScheduleError{Reason: ScheduleDocument, Stage: stage}
	}
	return raw, nil
}

// scheduleCancellation preserves only standard context causes, never arbitrary transport diagnostics.
func scheduleCancellation(ctx, callCtx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if callCtx.Err() != nil {
		return callCtx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return nil
}
