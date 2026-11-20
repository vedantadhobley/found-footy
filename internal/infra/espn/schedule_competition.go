// Optional competition enrichment cannot turn a healthy fixture inventory into a failed acquisition.
package espn

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	scheduleCoreLeagueBase       = "https://sports.core.api.espn.com/v2/sports/soccer/leagues/"
	competitionMetadataLimit     = 128
	competitionMetadataBodyLimit = 64 << 10
	competitionMetadataTimeout   = 2 * time.Second
	competitionMetadataTTL       = 24 * time.Hour
	competitionMetadataRetry     = time.Minute
)

// competitionMetadataKey prevents a route/identity disagreement from poisoning a different league.
type competitionMetadataKey struct {
	slug string
	id   football.CompetitionID
}

// competitionMetadataEntry bounds cached facts and concurrent misses together;
// ready is closed after the owning caller finishes, never by a background task.
type competitionMetadataEntry struct {
	country string
	expires time.Time
	ready   chan struct{}
	failed  bool
}

// enrichCompetition uses only the verified summary route, not source-provided
// URLs. Missing enrichment is unknown, not a reason to suppress a valid match.
func (c *ScheduleClient) enrichCompetition(ctx context.Context, match *football.Match) {
	match.Competition.Country = c.competitionCountry(ctx, competitionMetadataKey{slug: match.Competition.Slug, id: match.Competition.ID})
}

// competitionCountry coalesces same-key work without holding a mutex during
// network access. Other leagues and canceled waiters remain independent.
func (c *ScheduleClient) competitionCountry(ctx context.Context, key competitionMetadataKey) string {
	for ctx.Err() == nil {
		c.competitionMu.Lock()
		entry := c.competitions[key]
		if entry != nil && entry.ready != nil {
			ready := entry.ready
			c.competitionMu.Unlock()
			select {
			case <-ready:
				continue
			case <-ctx.Done():
				return ""
			}
		}
		if entry != nil && time.Now().Before(entry.expires) {
			country := entry.country
			c.competitionMu.Unlock()
			return country
		}
		if entry == nil && len(c.competitions) >= competitionMetadataLimit {
			var oldest competitionMetadataKey
			var expiry time.Time
			now := time.Now()
			for candidate, cached := range c.competitions {
				// Capacity pressure cannot turn negative caching or an upstream
				// Retry-After into an immediate retry for another caller.
				if cached.ready == nil && (!cached.failed || !now.Before(cached.expires)) &&
					(expiry.IsZero() || cached.expires.Before(expiry)) {
					oldest, expiry = candidate, cached.expires
				}
			}
			if expiry.IsZero() {
				c.competitionMu.Unlock()
				c.ins.competitionMetadata.WithLabelValues(string(ScheduleLimit)).Inc()
				return ""
			}
			delete(c.competitions, oldest)
		}
		entry = &competitionMetadataEntry{ready: make(chan struct{})}
		c.competitions[key] = entry
		c.competitionMu.Unlock()

		callCtx, cancel := context.WithTimeout(ctx, competitionMetadataTimeout)
		country, err := c.fetchCompetitionCountry(callCtx, key)
		cancel()
		ttl, outcome := competitionMetadataTTL, "available"
		if err != nil {
			ttl, outcome = competitionMetadataRetry, string(ScheduleDocument)
			var sourceErr *ScheduleError
			if errors.As(err, &sourceErr) {
				outcome = string(sourceErr.Reason)
				ttl = max(ttl, sourceErr.RetryAfter)
			}
		} else if country == "" {
			outcome = "absent"
		}
		c.ins.competitionMetadata.WithLabelValues(outcome).Inc()
		c.competitionMu.Lock()
		entry.country, entry.expires, entry.failed = country, time.Now().Add(ttl), err != nil
		ready := entry.ready
		entry.ready = nil
		close(ready)
		c.competitionMu.Unlock()
		return country
	}
	return ""
}

// fetchCompetitionCountry requires exact source identity and an inline name.
// Absent country is valid; malformed metadata never becomes a fabricated label.
func (c *ScheduleClient) fetchCompetitionCountry(ctx context.Context, key competitionMetadataKey) (string, error) {
	if !readerLeaguePattern.MatchString(key.slug) || len(key.slug) > 64 || !readerMatchPattern.MatchString(string(key.id)) {
		return "", &ScheduleError{Reason: ScheduleInvalidRequest, Stage: "competition"}
	}
	raw, err := c.getBounded(ctx, scheduleCoreLeagueBase+key.slug+"?lang=en&region=us", "competition", competitionMetadataBodyLimit)
	if err != nil {
		return "", err
	}
	root, err := asObject(raw)
	if err != nil {
		return "", &ScheduleError{Reason: ScheduleDocument, Stage: "competition"}
	}
	id, idErr := text(root["id"])
	slug, slugErr := text(root["slug"])
	if idErr != nil || slugErr != nil || id != string(key.id) || slug != key.slug {
		return "", &ScheduleError{Reason: ScheduleConflict, Stage: "competition"}
	}
	if absent(root["country"]) {
		return "", nil
	}
	country, err := asObject(root["country"])
	if err != nil {
		return "", &ScheduleError{Reason: ScheduleDocument, Stage: "competition"}
	}
	name, err := text(country["name"])
	name = strings.TrimSpace(name)
	if err != nil || !scheduleTeamText(name) {
		return "", &ScheduleError{Reason: ScheduleDocument, Stage: "competition"}
	}
	return name, nil
}
