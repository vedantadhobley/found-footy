// Schedule wire decoding keeps membership, oriented fixture identity and summary metadata separate from incident inventories.
package espn

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// scheduleIdentity contains only corroborated identity/schedule fields, not volatile scores or clock.
type scheduleIdentity struct {
	id          football.MatchID
	competition football.CompetitionID
	home, away  football.TeamID
	kickoff     time.Time
	season      int
}

// schedulePage rejects source truncation without guessing undocumented pagination semantics.
type schedulePage struct {
	Count     *int `json:"count"`
	Total     *int `json:"total"`
	PageCount *int `json:"pageCount"`
	PageIndex *int `json:"pageIndex"`
}

// complete accepts only one explicitly bounded inventory; missing metadata does not erase the cap.
func (p schedulePage) complete(size int) bool {
	if size >= scheduleInventoryLimit {
		return false
	}
	for _, total := range []*int{p.Count, p.Total} {
		if total != nil && (*total < 0 || *total != size) {
			return false
		}
	}
	return (p.PageCount == nil || *p.PageCount == 1) && (p.PageIndex == nil || *p.PageIndex == 1)
}

// scheduleTeamText accepts usable display names without rewriting vendor spellings.
func scheduleTeamText(value string) bool {
	return strings.TrimSpace(value) != "" && len(value) <= 256 && !strings.ContainsFunc(value, unicode.IsControl)
}

// decodeScheduleMembership requires one named seed-season and unique numeric source participants.
func decodeScheduleMembership(raw []byte, slug string, season int) ([]football.Team, error) {
	var wire struct {
		schedulePage
		Sports []struct {
			ID      string `json:"id"`
			Slug    string `json:"slug"`
			Leagues []struct {
				ID     string `json:"id"`
				Slug   string `json:"slug"`
				Season struct {
					Year int `json:"year"`
				} `json:"season"`
				Teams []struct {
					Team struct {
						ID          string `json:"id"`
						DisplayName string `json:"displayName"`
					} `json:"team"`
				} `json:"teams"`
			} `json:"leagues"`
		} `json:"sports"`
	}
	if json.Unmarshal(raw, &wire) != nil || len(wire.Sports) != 1 || wire.Sports[0].ID != "600" || wire.Sports[0].Slug != "soccer" || len(wire.Sports[0].Leagues) != 1 {
		return nil, &ScheduleError{Reason: ScheduleDocument, Stage: "membership"}
	}
	league := wire.Sports[0].Leagues[0]
	if !readerMatchPattern.MatchString(league.ID) || league.Slug != slug || league.Season.Year != season || len(league.Teams) == 0 || !wire.complete(len(league.Teams)) {
		return nil, &ScheduleError{Reason: ScheduleInventory, Stage: "membership"}
	}
	out := make([]football.Team, 0, len(league.Teams))
	seen := make(map[football.TeamID]bool, len(league.Teams))
	for _, item := range league.Teams {
		team := football.Team{ID: football.TeamID(item.Team.ID), Name: item.Team.DisplayName}
		if !readerMatchPattern.MatchString(string(team.ID)) || !scheduleTeamText(team.Name) || seen[team.ID] {
			return nil, &ScheduleError{Reason: ScheduleInventory, Stage: "membership"}
		}
		seen[team.ID] = true
		out = append(out, team)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// decodeScheduleBoard refuses malformed rows even when they would not match the tracked set.
func decodeScheduleBoard(raw []byte) ([]scheduleIdentity, error) {
	var wire struct {
		schedulePage
		Events []struct {
			ID     string `json:"id"`
			UID    string `json:"uid"`
			Date   string `json:"date"`
			Season struct {
				Year int `json:"year"`
			} `json:"season"`
			Competitions []struct {
				ID          string `json:"id"`
				Date        string `json:"date"`
				Competitors []struct {
					ID       string `json:"id"`
					HomeAway string `json:"homeAway"`
					Team     struct {
						ID          string `json:"id"`
						DisplayName string `json:"displayName"`
					} `json:"team"`
				} `json:"competitors"`
			} `json:"competitions"`
		} `json:"events"`
	}
	if json.Unmarshal(raw, &wire) != nil {
		return nil, &ScheduleError{Reason: ScheduleDocument, Stage: "scoreboard"}
	}
	if wire.Events == nil || !wire.complete(len(wire.Events)) {
		return nil, &ScheduleError{Reason: ScheduleInventory, Stage: "scoreboard"}
	}
	out := make([]scheduleIdentity, 0, len(wire.Events))
	seen := make(map[string]bool, len(wire.Events))
	for _, event := range wire.Events {
		uid := strings.Split(event.UID, "~")
		if !readerMatchPattern.MatchString(event.ID) || len(event.Competitions) != 1 || len(uid) != 3 || uid[0] != "s:600" || uid[2] != "e:"+event.ID || !strings.HasPrefix(uid[1], "l:") || !readerMatchPattern.MatchString(strings.TrimPrefix(uid[1], "l:")) || event.Season.Year <= 0 {
			return nil, &ScheduleError{Reason: ScheduleInventory, Stage: "scoreboard"}
		}
		if seen[event.ID] {
			return nil, &ScheduleError{Reason: ScheduleConflict, Stage: "scoreboard"}
		}
		seen[event.ID] = true
		competition := event.Competitions[0]
		if competition.ID != event.ID || len(competition.Competitors) != 2 {
			return nil, &ScheduleError{Reason: ScheduleInventory, Stage: "scoreboard"}
		}
		kickoff, err := scheduleDate(competition.Date)
		if err != nil {
			return nil, &ScheduleError{Reason: ScheduleInventory, Stage: "scoreboard"}
		}
		if event.Date != "" {
			eventDate, err := scheduleDate(event.Date)
			if err != nil || !eventDate.Equal(kickoff) {
				return nil, &ScheduleError{Reason: ScheduleConflict, Stage: "scoreboard"}
			}
		}
		row := scheduleIdentity{id: football.MatchID(event.ID), competition: football.CompetitionID(strings.TrimPrefix(uid[1], "l:")), kickoff: kickoff, season: event.Season.Year}
		for _, competitor := range competition.Competitors {
			if !readerMatchPattern.MatchString(competitor.ID) || competitor.ID != competitor.Team.ID || !scheduleTeamText(competitor.Team.DisplayName) {
				return nil, &ScheduleError{Reason: ScheduleInventory, Stage: "scoreboard"}
			}
			switch competitor.HomeAway {
			case "home":
				if row.home != "" {
					return nil, &ScheduleError{Reason: ScheduleConflict, Stage: "scoreboard"}
				}
				row.home = football.TeamID(competitor.Team.ID)
			case "away":
				if row.away != "" {
					return nil, &ScheduleError{Reason: ScheduleConflict, Stage: "scoreboard"}
				}
				row.away = football.TeamID(competitor.Team.ID)
			default:
				return nil, &ScheduleError{Reason: ScheduleInventory, Stage: "scoreboard"}
			}
		}
		if row.home == "" || row.away == "" || row.home == row.away {
			return nil, &ScheduleError{Reason: ScheduleConflict, Stage: "scoreboard"}
		}
		out = append(out, row)
	}
	return out, nil
}

// scheduleDate accepts retained ESPN timestamp formats and normalizes their explicit offsets to UTC.
func scheduleDate(value string) (time.Time, error) {
	kickoff, err := time.Parse(time.RFC3339, value)
	if err != nil {
		kickoff, err = time.Parse("2006-01-02T15:04Z07:00", value)
	}
	return kickoff.UTC(), err
}

// decodeScheduleSummary decodes only the verified header; no incident data enters a schedule result.
func decodeScheduleSummary(raw []byte, expected scheduleIdentity) (football.Match, error) {
	root, err := asObject(raw)
	if err != nil {
		return football.Match{}, &ScheduleError{Reason: ScheduleDocument, Stage: "summary"}
	}
	d := decoder{root: root}
	match, err := d.decodeMatch()
	if err != nil {
		return football.Match{}, &ScheduleError{Reason: ScheduleDocument, Stage: "summary"}
	}
	if match.Ref.ID != expected.id || match.Competition.ID != expected.competition || match.Home.ID != expected.home || match.Away.ID != expected.away || !match.Kickoff.Equal(expected.kickoff) || (match.Competition.Season != nil && *match.Competition.Season != expected.season) {
		return football.Match{}, &ScheduleError{Reason: ScheduleConflict, Stage: "summary"}
	}
	if !scheduleFinalPeriodCoherent(root["header"], match) {
		return football.Match{}, &ScheduleError{Reason: ScheduleInventory, Stage: "summary"}
	}
	if match.Competition.Season == nil {
		season := expected.season
		match.Competition.Season = &season
	}
	match.Kickoff = match.Kickoff.UTC()
	if !readerLeaguePattern.MatchString(match.Competition.Slug) || len(match.Competition.Slug) > 64 || !scheduleTeamText(match.Competition.Name) || !scheduleTeamText(match.Home.Name) || !scheduleTeamText(match.Away.Name) {
		return football.Match{}, &ScheduleError{Reason: ScheduleInventory, Stage: "summary"}
	}
	if match.Validate() != nil {
		return football.Match{}, &ScheduleError{Reason: ScheduleDocument, Stage: "summary"}
	}
	return match, nil
}

// scheduleFinalPeriodCoherent refuses subtype loss until the normalized contract
// can carry final stage independently from source clock-period availability.
func scheduleFinalPeriodCoherent(raw json.RawMessage, match football.Match) bool {
	var header struct {
		Competitions []struct {
			ID     string `json:"id"`
			Status struct {
				Type struct {
					Name string `json:"name"`
				} `json:"type"`
			} `json:"status"`
		} `json:"competitions"`
	}
	if json.Unmarshal(raw, &header) != nil {
		return false
	}
	for _, competition := range header.Competitions {
		if competition.ID != string(match.Ref.ID) {
			continue
		}
		switch competition.Status.Type.Name {
		case "STATUS_FINAL_AET":
			return match.Clock.Period == football.PeriodExtraFirst || match.Clock.Period == football.PeriodExtraSecond
		case "STATUS_FINAL_PEN":
			return match.Clock.Period == football.PeriodShootout
		default:
			return true
		}
	}
	return false
}
