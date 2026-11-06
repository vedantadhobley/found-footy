// Actor decoding trusts explicit participant roles and local identities, never list order or sporting prose.
package espn

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// decodeActors keeps malformed or conflicting actor evidence unresolved. An
// absent participant collection is ordinary unknown attribution; a broken one
// cannot silently supply a winner. Optional assist failures do not hide a valid
// scorer or make the occurrence inventory incomplete.
func (d *decoder) decodeActors(play object, actorRole string, playID string) (*football.Actor, *football.Actor) {
	switch actorRole {
	case "scorer", "own-goal", "shooter", "red-carded":
	default:
		return nil, nil
	}
	raw, present := play["participants"]
	if !present {
		return nil, nil
	}
	var rows []json.RawMessage
	if absent(raw) || json.Unmarshal(raw, &rows) != nil || rows == nil || len(rows) > maxInventoryItems {
		d.partial = true
		d.add(ReasonActor, playID)
		return nil, nil
	}
	var actor, assist *football.Actor
	actorProblem, assistProblem := false, false
	allowAssist := actorRole == "scorer" || actorRole == "own-goal"
	for _, rawRow := range rows {
		row, err := asObject(rawRow)
		if err != nil {
			actorProblem = true
			continue
		}
		role, err := text(row["type"])
		if err != nil || role == "" {
			actorProblem = true
			continue
		}
		isActor, isAssist := role == actorRole, allowAssist && role == "assister"
		if !isActor && !isAssist {
			continue
		}
		// Native records use type. A conflicting optional role field cannot
		// override it, nor can role become an undocumented fallback.
		otherRole, roleErr := text(row["role"])
		if roleErr != nil || (otherRole != "" && otherRole != role) {
			if isActor {
				actorProblem = true
			} else {
				assistProblem = true
			}
			continue
		}
		person, err := d.decodeActorReference(row["athlete"], playID)
		if isActor {
			if err != nil {
				actorProblem = true
			} else {
				var conflict, affiliation bool
				actor, conflict, affiliation = mergeRoleActor(actor, person)
				actorProblem = actorProblem || conflict
				if affiliation {
					d.add(ReasonAffiliation, playID)
				}
			}
		} else if err != nil {
			assistProblem = true
		} else {
			var conflict, affiliation bool
			assist, conflict, affiliation = mergeRoleActor(assist, person)
			assistProblem = assistProblem || conflict
			if affiliation {
				d.add(ReasonAffiliation, playID)
			}
		}
	}
	if len(rows) > 0 && actor == nil {
		actorProblem = true
	}
	if actorProblem {
		actor = nil
		d.partial = true
		d.add(ReasonActor, playID)
	}
	if assistProblem {
		assist = nil
		d.add(ReasonAssist, playID)
	}
	return actor, assist
}

// decodeActorReference accepts one typed athlete reference or explicit inline
// name-only attribution. A malformed supplied ID is not missing identity, and
// an unresolved reference never falls back to values beside that reference.
func (d *decoder) decodeActorReference(raw json.RawMessage, playID string) (*football.Actor, error) {
	athlete, id, err := d.resolve(raw, "athletes")
	if err != nil {
		inline, objectErr := asObject(raw)
		if objectErr != nil {
			return nil, err
		}
		_, hasID := inline["id"]
		_, localRef := inline["$key"]
		_, remoteRef := inline["$ref"]
		if hasID || localRef || remoteRef {
			return nil, err
		}
		athlete, id = inline, ""
	}
	name, err := text(athlete["displayName"])
	if err != nil || len(name) > 256 || strings.ContainsFunc(name, unicode.IsControl) {
		return nil, errors.New("invalid athlete name")
	}
	name = strings.TrimSpace(name)
	if id == "" && name == "" {
		return nil, errors.New("athlete identity unavailable")
	}
	person := &football.Actor{ID: football.PlayerID(id), Name: name}
	if !absent(athlete["team"]) {
		_, teamID, err := d.resolve(athlete["team"], "teams")
		if err != nil {
			// Association is optional metadata, not the occurrence's credited
			// side. A broken club affiliation cannot erase a usable scorer.
			d.add(ReasonAffiliation, playID)
			return person, nil
		}
		person.TeamID = football.TeamID(teamID)
	}
	return person, nil
}

// mergeRoleActor keeps genuine ID/name conflicts unresolved while preventing
// optional affiliation differences from becoming invented actor ambiguity.
func mergeRoleActor(before, after *football.Actor) (*football.Actor, bool, bool) {
	if before == nil {
		return after, false, false
	}
	if before.ID != after.ID || before.Name != after.Name {
		return nil, true, false
	}
	if before.TeamID == after.TeamID {
		return before, false, false
	}
	merged := *before
	merged.TeamID = ""
	return &merged, false, true
}

// The two verified second-yellow forms bind one named actor to one team and
// optionally one reason. Additional sentences, questions and negations are not
// subtype evidence. Generic red-card wording never establishes a straight red.
var secondYellowNotice = regexp.MustCompile(`^Second yellow card to ([^()\r\n]+) \(([^()\r\n]+)\)(?: for [^.\r\n]+)?\.$`)

// secondYellow recognizes only an explicit actor-bound notice, not a mention,
// booking count, player alias, tentative decision or subsequent overturn.
func secondYellow(text, actorName string) bool {
	actorName = strings.TrimSpace(actorName)
	if actorName == "" || len(actorName) > 256 || strings.ContainsFunc(actorName, unicode.IsControl) || strings.ContainsFunc(text, unicode.IsControl) || strings.ContainsAny(text, "?!") {
		return false
	}
	match := secondYellowNotice.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil || strings.TrimSpace(match[1]) != actorName || strings.TrimSpace(match[2]) == "" {
		return false
	}
	lower := strings.ToLower(text)
	for _, withdrawal := range []string{"overturn", "rescinded", "cancelled", "canceled", "withdrawn", "revoked"} {
		if strings.Contains(lower, withdrawal) {
			return false
		}
	}
	return true
}
