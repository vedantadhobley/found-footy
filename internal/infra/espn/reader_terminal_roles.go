// Terminal recovery joins missing summary participant roles by ESPN play and athlete identity, never by list position.
package espn

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const maxTerminalRoleLookups = 12

// decodeTerminalSummary keeps native documents on the ordinary decoder path.
// Some site summaries omit every participant role. Only that specific gap
// warrants additional traffic, and only for the same final match.
func (r *Reader) decodeTerminalSummary(ctx context.Context, topic ReaderTopic, raw []byte) (Result, error) {
	result, err := Decode(raw)
	m := result.Observation.Match
	if err != nil || !terminalSummaryMatches(topic, m) || m.Competition.Season == nil ||
		result.IssuesTruncated || len(result.Issues) == 0 || len(result.Issues) > maxTerminalRoleLookups {
		return result, err
	}
	missing := make(map[string]bool)
	for _, issue := range result.Issues {
		id := string(issue.PlayID)
		if issue.Reason != ReasonActor || !readerMatchPattern.MatchString(id) || missing[id] {
			return result, nil
		}
		missing[id] = true
	}
	root, _ := asObject(raw) // Decode already validated the document.
	var plays []object
	if json.Unmarshal(root["keyEvents"], &plays) != nil {
		return result, nil
	}
	league := scheduleCoreLeagueBase + topic.League
	match := string(topic.MatchID)
	base := league + "/events/" + match + "/competitions/" + match + "/plays/"
	season := league + "/seasons/" + strconv.Itoa(*m.Competition.Season)
	for _, play := range plays {
		id, _ := text(play["id"])
		if !missing[id] {
			continue
		}
		rows := unlabeledParticipants(play, season)
		if len(rows) == 0 {
			return result, nil
		}
		endpoint := base + id
		detail, err := r.readHTTP(ctx, endpoint+"?lang=en&region=us", "terminal_roles", 64<<10)
		if err != nil {
			return Result{}, err
		}
		if !joinTerminalRoles(play, rows, detail, endpoint, season, m) {
			return result, nil
		}
		delete(missing, id)
	}
	if len(missing) != 0 {
		return result, nil
	}
	root["keyEvents"], err = json.Marshal(plays)
	if err != nil {
		return result, err
	}
	enriched, err := json.Marshal(root)
	if err != nil {
		return result, err
	}
	return Decode(enriched)
}

// unlabeledParticipants refuses mixed, contradictory or repeated identities.
// The keys are expected Core references, not addresses to fetch.
func unlabeledParticipants(play object, season string) map[string]object {
	var rows []object
	if json.Unmarshal(play["participants"], &rows) != nil || len(rows) > maxInventoryItems {
		return nil
	}
	out := make(map[string]object, len(rows))
	for _, row := range rows {
		athlete, _ := asObject(row["athlete"])
		id, _ := text(athlete["id"])
		key := season + "/athletes/" + id
		if !readerMatchPattern.MatchString(id) || out[key] != nil || row["role"] != nil || row["type"] != nil {
			return nil
		}
		out[key] = row
	}
	return out
}

// coreIdentity compares the API's HTTP and HTTPS spellings as data only.
func coreIdentity(raw json.RawMessage) string {
	ref, _ := text(raw)
	path, _, _ := strings.Cut(ref, "?")
	if strings.HasPrefix(path, "http://") {
		return "https://" + strings.TrimPrefix(path, "http://")
	}
	return path
}

// joinTerminalRoles requires the exact same play, team, type and athlete set.
// Core may fill absent role, affiliation and score-after evidence only.
func joinTerminalRoles(play object, rows map[string]object, raw []byte, endpoint, season string, match football.Match) bool {
	core, _ := asObject(raw)
	id, _ := text(play["id"])
	coreID, _ := text(core["id"])
	typ, known := classifyPlay(play["type"])
	coreType, ok := classifyPlay(core["type"])
	team, _ := asObject(play["team"])
	teamID, _ := text(team["id"])
	coreTeam, _ := asObject(core["team"])
	var participants []object
	if !known || !ok || typ != coreType || id != coreID || coreIdentity(core["$ref"]) != endpoint || !sameTerminalPlay(play, core) ||
		!readerMatchPattern.MatchString(teamID) || coreIdentity(coreTeam["$ref"]) != season+"/teams/"+teamID ||
		json.Unmarshal(core["participants"], &participants) != nil || len(participants) != len(rows) {
		return false
	}
	for _, field := range []string{"homeScore", "awayScore"} {
		before, beforeErr := number(play[field], false)
		after, afterErr := number(core[field], false)
		if beforeErr != nil || afterErr != nil || after == nil || (before != nil && *before != *after) {
			return false
		}
		play[field] = core[field]
	}
	labeled := make([]object, 0, len(rows))
	for _, p := range participants {
		athlete, _ := asObject(p["athlete"])
		key := coreIdentity(athlete["$ref"])
		row := rows[key]
		role, _ := text(p["type"])
		if row == nil || role == "" || p["role"] != nil {
			return false
		}
		participantTeam := joinParticipantTeam(row, p, season)
		if participantTeam == "" {
			return false
		}
		// Core uses broader labels than Fastcast. Only the verified play
		// type and the participant's side together establish these roles.
		switch {
		case typ.id == "97" && role == "scorer":
			if participantTeam == teamID || (participantTeam != string(match.Home.ID) && participantTeam != string(match.Away.ID)) {
				return false
			}
			row["type"] = json.RawMessage(`"own-goal"`)
		case typ.id == "93" && role == "carded":
			if participantTeam != teamID {
				return false
			}
			row["type"] = json.RawMessage(`"red-carded"`)
		default:
			row["type"] = p["type"]
		}
		labeled = append(labeled, row)
		delete(rows, key)
	}
	var err error
	play["participants"], err = json.Marshal(labeled)
	return err == nil
}

// sameTerminalPlay rejects a withdrawn play or conflicting clocks before
// joining facts from endpoints that can update at different times.
func sameTerminalPlay(play, core object) bool {
	valid, err := boolean(core["valid"])
	if err != nil || valid == nil || !*valid {
		return false
	}
	period, _ := asObject(play["period"])
	corePeriod, _ := asObject(core["period"])
	a, _ := number(period["number"], false)
	b, _ := number(corePeriod["number"], false)
	clock, _ := asObject(play["clock"])
	coreClock, _ := asObject(core["clock"])
	display, _ := text(clock["displayValue"])
	other, _ := text(coreClock["displayValue"])
	return a != nil && b != nil && *a == *b && display != "" && display == other
}

// joinParticipantTeam returns the athlete's verified club, or an empty ID
// if Core has no scoped affiliation or the site contradicts it.
func joinParticipantTeam(row, participant object, season string) string {
	team, _ := asObject(participant["team"])
	id, scoped := strings.CutPrefix(coreIdentity(team["$ref"]), season+"/teams/")
	if !scoped || !readerMatchPattern.MatchString(id) {
		return ""
	}
	athlete, err := asObject(row["athlete"])
	if err != nil {
		return ""
	}
	if !absent(athlete["team"]) {
		supplied, _ := asObject(athlete["team"])
		existing, _ := text(supplied["id"])
		if existing != id {
			return ""
		}
		return id
	}
	athlete["team"], err = json.Marshal(map[string]string{"id": id})
	if err != nil {
		return ""
	}
	row["athlete"], err = json.Marshal(athlete)
	if err != nil {
		return ""
	}
	return id
}
