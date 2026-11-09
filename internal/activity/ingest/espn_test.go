// Isolated ESPN import tests cover tracked-team selection and failure-before-write without installing workflow wiring.
package ingest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// importScheduleStub exposes only explicit source facts for command composition tests.
type importScheduleStub struct {
	members []football.Team
	matches []football.Match
	err     error
	tracked []football.TeamID
	seasons []int
}

// Membership records season selection rather than deriving it from the clock.
func (s *importScheduleStub) Membership(_ context.Context, _ string, season int) ([]football.Team, error) {
	s.seasons = append(s.seasons, season)
	return s.members, s.err
}

// Discover captures native team selection without competition filtering.
func (s *importScheduleStub) Discover(_ context.Context, _, _ time.Time, tracked []football.TeamID) ([]football.Match, error) {
	s.tracked = tracked
	return s.matches, s.err
}

// importStoreStub retains attempted atomic commands and can fail a chosen suffix.
type importStoreStub struct {
	commands []football.FixtureImport
	failAt   int
}

// ImportFixture returns a stable sample canonical identity unrelated to the ESPN number.
func (s *importStoreStub) ImportFixture(_ context.Context, in football.FixtureImport) (football.FixtureImportResult, error) {
	s.commands = append(s.commands, in)
	if s.failAt == len(s.commands) {
		return football.FixtureImportResult{}, errors.New("storage unavailable")
	}
	return football.FixtureImportResult{Binding: football.FixtureBinding{FixtureID: 2000000 + int64(len(s.commands)), Match: in.Match.Ref}, Outcome: football.ImportCreated}, nil
}

// espnImportCase supplies a fixture from a competition other than its club's membership seed.
func espnImportCase() (ESPNImportPlan, football.Match) {
	at := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	season := 2026
	plan := ESPNImportPlan{Seeds: []ESPNMembershipSeed{{Slug: "eng.1", Season: 2026}, {Slug: "fifa.world", Season: 2025}}, From: at, Until: at.Add(72 * time.Hour), ObservedAt: at, ActivationWindow: 5 * time.Minute, OtherCompetitionPriority: 500}
	match := football.Match{Ref: football.MatchRef{Source: football.SourceESPN, ID: "401905188"}, Kickoff: at.Add(time.Hour), Home: football.Team{ID: "660", Name: "Tracked team"}, Away: football.Team{ID: "206", Name: "Cup opponent"}, Competition: football.Competition{ID: "777", Name: "Unseeded Cup", Season: &season}, Phase: football.PhaseScheduled}
	return plan, match
}

// TestESPNImportTracksTeamsAcrossCompetitions keeps source IDs and explicit season/priority choices.
func TestESPNImportTracksTeamsAcrossCompetitions(t *testing.T) {
	plan, m := espnImportCase()
	schedule := &importScheduleStub{members: []football.Team{{ID: "660", Name: "Tracked team"}}, matches: []football.Match{m}}
	store := &importStoreStub{}
	out, err := (ESPNImport{Schedule: schedule, Fixtures: store}).Run(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Binding.FixtureID != 2000001 || len(store.commands) != 1 || store.commands[0].CompetitionPriority != 500 {
		t.Fatalf("unexpected result: %+v, commands %+v", out, store.commands)
	}
	if !reflect.DeepEqual(schedule.tracked, []football.TeamID{"660"}) || !reflect.DeepEqual(schedule.seasons, []int{2026, 2025}) {
		t.Fatal("membership deduplication or season selection changed")
	}
	if store.commands[0].Match.Ref != m.Ref {
		t.Fatal("source identity changed")
	}
}

// TestESPNImportRefusesIncompleteBatch ensures a malformed later row cannot cause a partial write.
func TestESPNImportRefusesIncompleteBatch(t *testing.T) {
	for _, tc := range []string{"duplicate", "untracked", "no season", "invalid later phase", "outside window", "nil inventory", "membership failure", "empty membership"} {
		t.Run(tc, func(t *testing.T) {
			plan, m := espnImportCase()
			s := &importScheduleStub{members: []football.Team{{ID: "660"}}, matches: []football.Match{m}}
			switch tc {
			case "duplicate":
				s.matches = append(s.matches, m)
			case "untracked":
				s.matches[0].Home.ID = "999"
			case "no season":
				s.matches[0].Competition.Season = nil
			case "invalid later phase":
				bad := m
				bad.Ref.ID = "401905189"
				bad.Phase, bad.Clock.Period = football.PhasePlaying, football.PeriodShootout
				s.matches = append(s.matches, bad)
			case "outside window":
				s.matches[0].Kickoff = plan.Until
			case "nil inventory":
				s.matches = nil
			case "membership failure":
				s.err = errors.New("membership unavailable")
			case "empty membership":
				s.members = nil
			}
			store := &importStoreStub{}
			if _, err := (ESPNImport{Schedule: s, Fixtures: store}).Run(context.Background(), plan); err == nil {
				t.Fatal("invalid inventory accepted")
			}
			if len(store.commands) != 0 {
				t.Fatal("failed inventory mutated canonical storage")
			}
		})
	}
}

// TestESPNImportReturnsCommittedPrefix makes partial storage progress visible and safely retryable.
func TestESPNImportReturnsCommittedPrefix(t *testing.T) {
	plan, m := espnImportCase()
	second := m
	second.Ref.ID = "401905189"
	s := &importScheduleStub{members: []football.Team{{ID: "660"}}, matches: []football.Match{m, second}}
	store := &importStoreStub{failAt: 2}
	out, err := (ESPNImport{Schedule: s, Fixtures: store}).Run(context.Background(), plan)
	if err == nil || len(out) != 1 || len(store.commands) != 2 {
		t.Fatalf("result=%+v err=%v", out, err)
	}
}
