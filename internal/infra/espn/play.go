// Play decoding uses a closed source-type vocabulary and explicit lifecycle, scope and actor evidence.
package espn

import (
	"encoding/json"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// playType describes verified semantic mappings, not arbitrary text classification.
type playType struct {
	id, slug  string
	kind      football.Kind
	state     football.IncidentState
	goal      football.GoalType
	actorRole string
}

// sourcePlayTypes is a closed inventory from retained native soccer documents.
// A new source type remains unresolved until evidence justifies a mapping.
var sourcePlayTypes = [...]playType{
	{"70", "goal", football.KindGoal, football.IncidentConfirmed, football.GoalNormal, "scorer"},
	{"137", "goal---header", football.KindGoal, football.IncidentConfirmed, football.GoalNormal, "scorer"},
	{"138", "goal---free-kick", football.KindGoal, football.IncidentConfirmed, football.GoalNormal, "scorer"},
	{"173", "goal---volley", football.KindGoal, football.IncidentConfirmed, football.GoalNormal, "scorer"},
	{"97", "own-goal", football.KindGoal, football.IncidentConfirmed, football.GoalOwn, "own-goal"},
	{"98", "penalty---scored", football.KindGoal, football.IncidentConfirmed, football.GoalPenalty, "scorer"},
	{"93", "red-card", football.KindDismissal, football.IncidentConfirmed, football.GoalUnspecified, "red-carded"},
	{"113", "penalty---missed", football.KindMissedPenalty, football.IncidentConfirmed, football.GoalUnspecified, "shooter"},
	{"114", "penalty---saved", football.KindMissedPenalty, football.IncidentConfirmed, football.GoalUnspecified, "shooter"},
	{"206", "temp-goal", football.KindGoal, football.IncidentProvisional, football.GoalUnspecified, "scorer"},
	{"175", "deleted-after-review", football.KindUnknown, football.IncidentWithdrawn, football.GoalUnspecified, ""},
	{"76", "substitution", football.KindOther, football.IncidentConfirmed, football.GoalUnspecified, ""},
	{"80", "kickoff", football.KindOther, football.IncidentConfirmed, football.GoalUnspecified, ""},
	{"81", "halftime", football.KindOther, football.IncidentConfirmed, football.GoalUnspecified, ""},
	{"82", "start-2nd-half", football.KindOther, football.IncidentConfirmed, football.GoalUnspecified, ""},
	{"83", "end-regular-time", football.KindOther, football.IncidentConfirmed, football.GoalUnspecified, ""},
	{"94", "yellow-card", football.KindOther, football.IncidentConfirmed, football.GoalUnspecified, ""},
	{"129", "start-delay", football.KindOther, football.IncidentConfirmed, football.GoalUnspecified, ""},
	{"130", "end-delay", football.KindOther, football.IncidentConfirmed, football.GoalUnspecified, ""},
}

// classifyPlay requires matching known ID and slug when both are supplied.
// Display text is not a fallback, and a familiar prefix is not a known type.
func classifyPlay(raw json.RawMessage) (playType, bool) {
	typ, err := asObject(raw)
	if err != nil {
		return playType{}, false
	}
	id, err := text(typ["id"])
	if err != nil {
		return playType{}, false
	}
	slug, err := text(typ["slug"])
	if err != nil {
		return playType{}, false
	}
	if id == "" && slug == "" {
		return playType{}, false
	}
	for _, candidate := range sourcePlayTypes {
		if (id == "" || id == candidate.id) && (slug == "" || slug == candidate.slug) {
			return candidate, true
		}
	}
	return playType{}, false
}

// decodePlay retains uncertainty as a partial inventory, not a made-up deletion.
func (d *decoder) decodePlay(play object, id string, published bool) (football.Incident, bool) {
	typ, known := classifyPlay(play["type"])
	if !known {
		typ = playType{kind: football.KindUnknown, state: football.IncidentConfirmed}
		d.partial = true
		d.add(ReasonUnsupportedType, id)
	}
	i := football.Incident{Ref: football.OccurrenceRef{Match: d.result.Observation.Match.Ref, PlayID: football.PlayID(id)}, Kind: typ.kind, State: typ.state, GoalType: typ.goal, RawType: rawType(play["type"])}
	period := football.PeriodUnknown
	if !absent(play["period"]) {
		p, err := asObject(play["period"])
		if err == nil {
			period, err = decodePeriod(p["number"])
		}
		if err != nil {
			d.add(ReasonClock, id)
		}
	}
	if !absent(play["clock"]) {
		clock, err := asObject(play["clock"])
		if err == nil {
			i.Clock = d.clock(clock["displayValue"], period, id)
		} else {
			i.Clock.Period = period
			d.add(ReasonClock, id)
		}
	} else {
		i.Clock.Period = period
	}
	i.Scope = d.playScope(play["shootout"], period, id, typ.kind != football.KindOther && typ.state != football.IncidentWithdrawn)
	if !absent(play["team"]) {
		_, teamID, err := d.resolve(play["team"], "teams")
		if err == nil && (football.TeamID(teamID) == d.result.Observation.Match.Home.ID || football.TeamID(teamID) == d.result.Observation.Match.Away.ID) {
			i.TeamID = football.TeamID(teamID)
		} else {
			d.partial = true
			d.add(ReasonReference, id)
		}
	}
	if i.TeamID == "" && i.State != football.IncidentWithdrawn && i.Kind != football.KindOther {
		d.partial = true
		d.add(ReasonInvalidIncident, id)
	}
	// scoringPlay is goal evidence, not a universal confirmation flag: native
	// misses, saved penalties and dismissals deliberately report false.
	if known && published && i.State == football.IncidentConfirmed && i.Kind != football.KindOther {
		scoring, err := boolean(play["scoringPlay"])
		conflict := err != nil || (i.Kind == football.KindGoal && (scoring == nil || !*scoring)) || (i.Kind != football.KindGoal && scoring != nil && *scoring)
		if conflict {
			i.State = football.IncidentProvisional
			d.partial = true
			d.add(ReasonScoringEvidence, id)
		}
	}
	i.Actor, i.Assist = d.decodeActors(play, typ.actorRole, id)
	if i.Kind == football.KindDismissal && i.Actor != nil {
		prose, err := text(play["text"])
		if err == nil && secondYellow(prose, i.Actor.Name) {
			i.DismissalType = football.DismissalSecondYellow
		}
	}
	home, homeErr := number(play["homeScore"], false)
	away, awayErr := number(play["awayScore"], false)
	if homeErr != nil || awayErr != nil {
		d.add(ReasonInvalidIncident, id)
	} else {
		i.ScoreAfter = football.Score{Home: home, Away: away}
	}
	// Validate one row before it enters a collection. A bad optional source row
	// cannot invalidate an otherwise useful header or masquerade as an empty feed.
	probe := football.Observation{Match: d.result.Observation.Match, Inventory: football.IncidentInventory{State: football.InventoryPartial, Incidents: []football.Incident{i}}}
	if probe.Validate() != nil {
		d.partial = true
		d.add(ReasonInvalidIncident, id)
		return football.Incident{}, false
	}
	return i, true
}

// playScope combines explicit period and shootout evidence without treating an absent flag as false.
func (d *decoder) playScope(raw json.RawMessage, period football.Period, id string, tracked bool) football.Scope {
	flag, err := boolean(raw)
	periodScope := football.ScopeUnknown
	if period == football.PeriodShootout {
		periodScope = football.ScopeShootout
	} else if period != football.PeriodUnknown {
		periodScope = football.ScopeMatch
	}
	if err == nil && flag != nil {
		flagScope := football.ScopeMatch
		if *flag {
			flagScope = football.ScopeShootout
		}
		if periodScope == football.ScopeUnknown || periodScope == flagScope {
			return flagScope
		}
	} else if err == nil && periodScope != football.ScopeUnknown {
		return periodScope
	}
	if tracked {
		d.partial = true
		d.add(ReasonScope, id)
	}
	return football.ScopeUnknown
}

// rawType keeps one bounded diagnostic identifier without retaining arbitrary provider prose.
func rawType(raw json.RawMessage) string {
	typ, err := asObject(raw)
	if err != nil {
		return ""
	}
	for _, key := range []string{"id", "slug"} {
		s, err := text(typ[key])
		if err == nil && safeID(s) {
			return s
		}
	}
	return ""
}
