// Discovery pairs bounded public inventories without changing canonical identities.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	discoveryBodyLimit = 10 << 20
	boardTTL           = 10 * time.Minute
	summaryTTL         = 24 * time.Hour
	identityTolerance  = 15 * time.Minute
	espnSiteBase       = "https://site.api.espn.com/apis/site/v2/sports/soccer/"
	maxSummaryRequests = 64
)

var sourceIDPattern = regexp.MustCompile(`^[1-9][0-9]{0,11}$`)
var sourceLeaguePattern = regexp.MustCompile(`^[a-z][a-z0-9]{1,15}(\.[a-z0-9_]{1,32}){1,3}$`)

// ErrDiscoveryAccessRestricted stops the campaign instead of bypassing a denial.
var ErrDiscoveryAccessRestricted = errors.New("discovery access restricted")

// DiscoveryHTTPError retains actionable status/timing, never response bodies.
type DiscoveryHTTPError struct {
	StatusCode int
	RetryAfter time.Duration
	Source     string
}

// Error exposes only fixed source names and the numeric response status.
func (e *DiscoveryHTTPError) Error() string {
	return fmt.Sprintf("%s discovery HTTP %d", e.Source, e.StatusCode)
}

// Unwrap distinguishes denied access from transient or missing inventory.
func (e *DiscoveryHTTPError) Unwrap() error {
	if e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden {
		return ErrDiscoveryAccessRestricted
	}
	return nil
}

// Team and League are existing Found Footy public identities, not ESPN IDs.
type Team struct {
	ID   int64
	Name string
}

type League struct {
	ID   int64
	Name string
}

// FoundFixture preserves the source identity and current kickoff unchanged.
type FoundFixture struct {
	ID      int64
	Kickoff time.Time
	Home    Team
	Away    Team
	League  League
	State   string
}

// Pair is an explicit recording input; the recorder independently preflights it.
type Pair struct {
	Fixture             FoundFixture
	EventID, LeagueSlug string
	ESPNHome, ESPNAway  string
}

// DiscoveryGap keeps skipped coverage visible with a stable reason code.
type DiscoveryGap struct {
	FixtureID int64
	Reason    string
}

// DiscoveryResult separates verified pairs from unknown or ambiguous coverage.
type DiscoveryResult struct {
	Pairs []Pair
	Gaps  []DiscoveryGap
}

type sourceIdentity struct {
	ID, Home, Away string
	Kickoff        time.Time
}

type boardEntry struct {
	at     time.Time
	rows   []sourceIdentity
	reason string
	err    error
}

type summaryEntry struct {
	at       time.Time
	board    sourceIdentity
	identity sourceIdentity
	slug     string
	reason   string
	err      error
}

// Discovery caches only compact public identities; callers serialize cycles.
type Discovery struct {
	foundAPI  string
	client    *http.Client
	now       func() time.Time
	boards    map[string]boardEntry
	summaries map[string]summaryEntry
}

// NewDiscovery refuses credential-bearing bases and all redirects, including
// redirects to login pages or provider-supplied alternative endpoints.
func NewDiscovery(foundAPI string, client *http.Client) (*Discovery, error) {
	u, err := url.Parse(foundAPI)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("invalid Found Footy discovery base")
	}
	c := http.Client{Timeout: 15 * time.Second}
	if client != nil {
		c = *client
		if c.Timeout == 0 || c.Timeout > 15*time.Second {
			c.Timeout = 15 * time.Second
		}
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Discovery{foundAPI: strings.TrimRight(foundAPI, "/"), client: &c, now: time.Now, boards: make(map[string]boardEntry), summaries: make(map[string]summaryEntry)}, nil
}

// Discover reads a fresh Found Footy snapshot, then matches only eligible
// kickoff times in [from, until). Adjacent date boards cover ESPN's non-UTC
// discovery dates. Missing/ambiguous coverage never becomes an inferred pair.
func (d *Discovery) Discover(ctx context.Context, from, until time.Time) (DiscoveryResult, error) {
	out := DiscoveryResult{Pairs: []Pair{}, Gaps: []DiscoveryGap{}}
	if !until.After(from) || until.Sub(from) > 14*24*time.Hour {
		return out, errors.New("invalid discovery kickoff window")
	}
	var fixtures []FoundFixture
	if err := d.get(ctx, d.foundAPI+"/api/v1/fixtures", "found_footy", &fixtures); err != nil {
		return out, err
	}
	if fixtures == nil || len(fixtures) > 10000 {
		return out, errors.New("found footy discovery inventory exceeds bound")
	}
	now := d.now()
	for key, entry := range d.boards {
		if now.Sub(entry.at) >= boardTTL {
			delete(d.boards, key)
		}
	}
	for key, entry := range d.summaries {
		if now.Sub(entry.at) >= summaryTTL {
			delete(d.summaries, key)
		}
	}
	sort.Slice(fixtures, func(i, j int) bool {
		if fixtures[i].Kickoff.Equal(fixtures[j].Kickoff) {
			return fixtures[i].ID < fixtures[j].ID
		}
		return fixtures[i].Kickoff.Before(fixtures[j].Kickoff)
	})
	foundCounts := make(map[int64]int)
	for _, f := range fixtures {
		if f.State != "completed" && !f.Kickoff.Before(from) && f.Kickoff.Before(until) {
			foundCounts[f.ID]++
		}
	}
	seen := make(map[int64]bool)
	dates := make(map[string]bool)
	summaryRequests := 0
	for _, f := range fixtures {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if f.State == "completed" || f.Kickoff.Before(from) || !f.Kickoff.Before(until) {
			continue
		}
		gap := func(reason string) { out.Gaps = append(out.Gaps, DiscoveryGap{f.ID, reason}) }
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		if foundCounts[f.ID] > 1 {
			gap("duplicate_found_fixture")
			continue
		}
		if f.ID <= 0 || f.Home.ID <= 0 || f.Away.ID <= 0 || f.Home.ID == f.Away.ID || f.Kickoff.IsZero() || !validName(f.Home.Name) || !validName(f.Away.Name) || (f.State != "active" && f.State != "staging") {
			gap("invalid_found_identity")
			continue
		}
		expectedSlug, mapped := competitionSlugs[f.League.ID]
		if !mapped {
			gap("competition_unmapped")
			continue
		}
		candidates := make(map[string]sourceIdentity)
		blocked := ""
		for offset := -1; offset <= 1; offset++ {
			date := f.Kickoff.UTC().AddDate(0, 0, offset).Format("20060102")
			if !dates[date] && len(dates) >= 16 {
				blocked = "scoreboard_date_budget_exhausted"
				continue
			}
			dates[date] = true
			board := d.board(ctx, date, now)
			if stopDiscovery(board.err) {
				return out, board.err
			}
			if board.reason != "" {
				blocked = board.reason
				continue
			}
			for _, row := range board.rows {
				if row.Kickoff.Sub(f.Kickoff).Abs() <= identityTolerance && sameTeamName(f.Home.Name, row.Home) && sameTeamName(f.Away.Name, row.Away) {
					if previous, exists := candidates[row.ID]; exists && previous != row {
						blocked = "conflicting_espn_event_identity"
					}
					candidates[row.ID] = row
				}
			}
		}
		if blocked != "" {
			gap(blocked)
			continue
		}
		var verified []Pair
		reason := "espn_event_not_matched"
		unverifiedCandidate := false
		candidateIDs := make([]string, 0, len(candidates))
		for id := range candidates {
			candidateIDs = append(candidateIDs, id)
		}
		sort.Strings(candidateIDs)
		for _, id := range candidateIDs {
			s := d.summary(ctx, candidates[id], now, &summaryRequests)
			if stopDiscovery(s.err) {
				return out, s.err
			}
			if s.reason != "" {
				reason = s.reason
				unverifiedCandidate = true
				continue
			}
			if s.slug != expectedSlug {
				reason = "competition_mismatch"
				continue
			}
			if s.identity.Kickoff.Sub(f.Kickoff).Abs() > identityTolerance || !sameTeamName(f.Home.Name, s.identity.Home) || !sameTeamName(f.Away.Name, s.identity.Away) {
				reason = "espn_summary_identity_changed"
				unverifiedCandidate = true
				continue
			}
			verified = append(verified, Pair{Fixture: f, EventID: id, LeagueSlug: s.slug, ESPNHome: s.identity.Home, ESPNAway: s.identity.Away})
		}
		if unverifiedCandidate {
			gap(reason)
			continue
		}
		switch len(verified) {
		case 0:
			gap(reason)
		case 1:
			out.Pairs = append(out.Pairs, verified[0])
		default:
			gap("ambiguous_espn_pair")
		}
	}
	// One ESPN identity cannot silently stand for two canonical fixtures.
	owners := make(map[string]int)
	for _, p := range out.Pairs {
		owners[p.EventID]++
	}
	pairs := out.Pairs[:0]
	for _, p := range out.Pairs {
		if owners[p.EventID] != 1 {
			out.Gaps = append(out.Gaps, DiscoveryGap{p.Fixture.ID, "ambiguous_found_pair"})
		} else {
			pairs = append(pairs, p)
		}
	}
	out.Pairs = pairs
	return out, nil
}

type competitor struct {
	HomeAway string `json:"homeAway"`
	Team     struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
		Name        string `json:"name"`
	} `json:"team"`
}

type competition struct {
	ID          string       `json:"id"`
	Date        string       `json:"date"`
	Competitors []competitor `json:"competitors"`
}

// board bounds even failed refreshes, so repeated coordinator ticks cannot
// amplify an unavailable endpoint. A full limit-sized board is not complete.
func (d *Discovery) board(ctx context.Context, date string, now time.Time) boardEntry {
	if cached, ok := d.boards[date]; ok && now.Sub(cached.at) < boardTTL {
		return cached
	}
	entry := boardEntry{at: now}
	var raw struct {
		Count, PageCount, Total int
		Events                  []struct {
			ID           string        `json:"id"`
			Competitions []competition `json:"competitions"`
		} `json:"events"`
	}
	entry.err = d.get(ctx, espnSiteBase+"all/scoreboard?dates="+date+"&limit=1000", "espn", &raw)
	if entry.err != nil {
		entry.reason = "espn_scoreboard_unavailable"
	} else if raw.Events == nil {
		entry.reason = "espn_scoreboard_inventory_missing"
	} else if len(raw.Events) >= 1000 || raw.Count > len(raw.Events) || raw.Total > len(raw.Events) || raw.PageCount > 1 {
		entry.reason = "espn_scoreboard_truncated"
	} else {
		for _, e := range raw.Events {
			if len(e.Competitions) != 1 {
				continue
			}
			if row, ok := parseIdentity(e.ID, e.Competitions[0]); ok {
				entry.rows = append(entry.rows, row)
			}
		}
	}
	d.boards[date] = entry
	return entry
}

// summary resolves the real competition slug and corroborates source identity.
// A changed board identity invalidates the 24-hour identity cache immediately.
func (d *Discovery) summary(ctx context.Context, board sourceIdentity, now time.Time, requests *int) summaryEntry {
	if cached, ok := d.summaries[board.ID]; ok && cached.board == board && now.Sub(cached.at) < summaryTTL && ((cached.err == nil && cached.reason == "") || now.Sub(cached.at) < boardTTL) {
		return cached
	}
	entry := summaryEntry{at: now, board: board}
	if *requests >= maxSummaryRequests {
		entry.reason = "espn_summary_budget_exhausted"
		return entry
	}
	(*requests)++
	var raw struct {
		Header struct {
			ID     string `json:"id"`
			League struct {
				Slug string `json:"slug"`
			} `json:"league"`
			Competitions []competition `json:"competitions"`
		} `json:"header"`
	}
	entry.err = d.get(ctx, espnSiteBase+"all/summary?event="+board.ID, "espn", &raw)
	if entry.err != nil {
		entry.reason = "espn_summary_unavailable"
	} else if raw.Header.ID != board.ID || len(raw.Header.Competitions) != 1 || !sourceLeaguePattern.MatchString(raw.Header.League.Slug) {
		entry.reason = "espn_summary_invalid_identity"
	} else if identity, ok := parseIdentity(raw.Header.ID, raw.Header.Competitions[0]); !ok || identity.Home != board.Home || identity.Away != board.Away || identity.Kickoff.Sub(board.Kickoff).Abs() > identityTolerance {
		entry.reason = "espn_summary_identity_changed"
	} else {
		entry.identity, entry.slug = identity, raw.Header.League.Slug
	}
	d.summaries[board.ID] = entry
	return entry
}

// parseIdentity accepts one exact home/away competition, never a source URL.
func parseIdentity(id string, c competition) (sourceIdentity, bool) {
	identity := sourceIdentity{ID: id}
	if !sourceIDPattern.MatchString(id) || c.ID != id || len(c.Competitors) != 2 {
		return identity, false
	}
	var err error
	identity.Kickoff, err = time.Parse(time.RFC3339, c.Date)
	if err != nil {
		identity.Kickoff, err = time.Parse("2006-01-02T15:04Z07:00", c.Date)
	}
	if err != nil {
		return identity, false
	}
	identity.Kickoff = identity.Kickoff.UTC()
	ids := make(map[string]bool)
	for _, side := range c.Competitors {
		name := side.Team.DisplayName
		if name == "" {
			name = side.Team.Name
		}
		if !validName(name) || !sourceIDPattern.MatchString(side.Team.ID) || ids[side.Team.ID] {
			return identity, false
		}
		ids[side.Team.ID] = true
		switch side.HomeAway {
		case "home":
			identity.Home = name
		case "away":
			identity.Away = name
		default:
			return identity, false
		}
	}
	return identity, identity.Home != "" && identity.Away != ""
}

// get refuses partial, oversized or trailing documents and honors denied access.
func (d *Discovery) get(ctx context.Context, address, source string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return errors.New("invalid discovery request")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "found-footy-provider-evaluation/2026-10-30")
	response, err := d.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New(source + " discovery transport failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		retry := time.Duration(0)
		if seconds, err := strconv.ParseInt(response.Header.Get("Retry-After"), 10, 32); err == nil && seconds > 0 {
			retry = min(time.Duration(seconds)*time.Second, 24*time.Hour)
		} else if until, err := http.ParseTime(response.Header.Get("Retry-After")); err == nil && until.After(d.now()) {
			retry = min(until.Sub(d.now()), 24*time.Hour)
		}
		return &DiscoveryHTTPError{StatusCode: response.StatusCode, RetryAfter: retry, Source: source}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, discoveryBodyLimit+1))
	if err != nil || len(body) > discoveryBodyLimit {
		return errors.New(source + " discovery body invalid or exceeds bound")
	}
	if err := json.Unmarshal(body, out); err != nil {
		return errors.New(source + " discovery JSON invalid")
	}
	return nil
}

// stopDiscovery makes access denials and quota feedback campaign-wide signals.
func stopDiscovery(err error) bool {
	var status *DiscoveryHTTPError
	return errors.Is(err, ErrDiscoveryAccessRestricted) || (errors.As(err, &status) && status.StatusCode == http.StatusTooManyRequests)
}

// validName caps retained public strings and excludes control-character input.
func validName(name string) bool {
	if namedKey(name) == "" || len(name) > 256 {
		return false
	}
	for _, c := range name {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

// namedKey changes case and punctuation only; it never removes club tokens,
// folds accents, expands abbreviations or guesses city/team equivalence.
func namedKey(name string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(name), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsNumber(c) }), " ")
}

// sameTeamName allows only benign normalization or reviewed one-way aliases.
func sameTeamName(found, espn string) bool {
	f, e := namedKey(found), namedKey(espn)
	return f != "" && e != "" && (f == e || reviewedTeamAliases[f] == e)
}

// Competition slugs were checked against ESPN's public catalog on October 30.
// Turkish/Canadian cups are deliberately absent rather than invented mappings.
var competitionSlugs = map[int64]string{
	2: "uefa.champions", 3: "uefa.europa", 848: "uefa.europa.conf",
	39: "eng.1", 45: "eng.fa", 48: "eng.league_cup",
	61: "fra.1", 66: "fra.coupe_de_france", 78: "ger.1", 81: "ger.dfb_pokal",
	135: "ita.1", 137: "ita.coppa_italia", 140: "esp.1", 143: "esp.copa_del_rey",
	203: "tur.1", 253: "usa.1", 257: "usa.open",
}

// These exact cross-source spellings were reviewed from the October 30–November
// 1 public boards and existing Found Footy fixtures, not generated by fuzzy rules.
var reviewedTeamAliases = map[string]string{
	"le havre": "le havre ac", "rennes": "stade rennais", "fsv mainz 05": "mainz",
	"erzurumspor fk": "erzurum bb", "atletico madrid": "atlético madrid", "rizespor": "caykur rizespor",
	"fc schalke 04": "schalke 04", "bournemouth": "afc bournemouth", "leeds": "leeds united",
	"coventry": "coventry city", "ipswich": "ipswich town", "brighton": "brighton hove albion",
	"tottenham": "tottenham hotspur", "malaga": "málaga", "alaves": "alavés",
	"charlotte": "charlotte fc", "dc united": "d c united", "cf montreal": "cf montréal",
	"st louis city": "st louis city sc", "san diego": "san diego fc", "los angeles galaxy": "la galaxy",
	"austin": "austin fc", "chicago fire": "chicago fire fc", "inter": "internazionale",
	"1899 hoffenheim": "tsg hoffenheim", "bayern münchen": "bayern munich", "estac troyes": "troyes",
	"fenerbahçe": "fenerbahce", "göztepe": "goztepe", "amed": "amed sfk", "eyüpspor": "eyupspor",
	"başakşehir": "istanbul basaksehir", "kasımpaşa": "kasimpasa", "beşiktaş": "besiktas",
	"union berlin": "1 fc union berlin", "1 fc köln": "fc cologne", "hamburger sv": "hamburg sv",
	"auxerre": "aj auxerre", "monaco": "as monaco", "seattle sounders": "seattle sounders fc",
	"new york red bulls": "red bull new york",
}
