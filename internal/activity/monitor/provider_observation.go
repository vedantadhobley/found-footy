// provider_observation.go translates stored domain state and one validated
// API-Football payload into provider-independent integrity facts.
package monitor

import (
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

func providerFixtureComparison(
	stored *fixture.Fixture,
	storedEvents []*event.Event,
	observed apifootball.APIFixture,
	eventSequences map[int]int,
) providerintegrity.FixtureComparison {
	comparison := providerintegrity.FixtureComparison{
		Stored: providerFixtureFacts(stored),
		Observed: providerintegrity.FixtureFacts{
			FixtureID:  observed.Fixture.ID,
			HomeID:     observed.Teams.Home.ID,
			AwayID:     observed.Teams.Away.ID,
			LeagueID:   observed.League.ID,
			HomeName:   observed.Teams.Home.Name,
			AwayName:   observed.Teams.Away.Name,
			LeagueName: observed.League.Name,
			Status:     string(observed.Fixture.Status.Short),
			Terminal: fixture.APIStatus{
				Short: observed.Fixture.Status.Short,
				Long:  observed.Fixture.Status.Long,
			}.Terminal(),
			Elapsed:   observed.Fixture.Status.Elapsed,
			Extra:     observed.Fixture.Status.Extra,
			HomeScore: observed.Goals.Home,
			AwayScore: observed.Goals.Away,
			HasEvents: len(observed.Events) > 0,
		},
	}
	// Keep pending, unknown-player, and removed history as play evidence even
	// though only active confirmed events participate in disappearance checks.
	comparison.Stored.HasEvents = len(storedEvents) > 0

	for _, storedEvent := range storedEvents {
		if storedEvent.Removed {
			continue
		}
		fact := providerEventFact(
			storedEvent.NaturalKey,
			storedEvent.Team.ID,
			storedEvent.Player.ID,
			storedEvent.Type,
			storedEvent.Detail,
			*storedEvent.Minute,
			storedEvent.Extra,
			storedEvent.DebounceCount,
		)
		comparison.StoredEvents = append(comparison.StoredEvents, fact)
		if storedEvent.DownstreamTriggered {
			comparison.ConfirmedEvents = append(comparison.ConfirmedEvents, fact)
		}
	}
	for index, observedEvent := range observed.Events {
		domainType := trackableType(observedEvent)
		if domainType == "" {
			continue
		}
		sequence, exists := eventSequences[index]
		if !exists {
			continue
		}
		comparison.ObservedEvents = append(comparison.ObservedEvents,
			providerEventFact(
				event.ComposeNaturalKey(observedEvent.Team.ID, observedEvent.Player.ID, domainType, sequence),
				observedEvent.Team.ID,
				observedEvent.Player.ID,
				domainType,
				observedEvent.Detail,
				observedEvent.Time.Elapsed,
				observedEvent.Time.Extra,
				0,
			))
	}
	return comparison
}

func providerFixtureFacts(stored *fixture.Fixture) providerintegrity.FixtureFacts {
	return providerintegrity.FixtureFacts{
		FixtureID:  stored.ID,
		HomeID:     stored.Home.ID,
		AwayID:     stored.Away.ID,
		LeagueID:   stored.League.ID,
		HomeName:   stored.Home.Name,
		AwayName:   stored.Away.Name,
		LeagueName: stored.League.Name,
		Status:     string(stored.APIStatus.Short),
		Terminal:   stored.APIStatus.Terminal(),
		Elapsed:    stored.APIElapsed,
		Extra:      stored.APIExtra,
		HomeScore:  stored.HomeScore,
		AwayScore:  stored.AwayScore,
	}
}

func providerEventFact(
	key string,
	teamID int,
	playerID *int,
	eventType event.Type,
	detail apifootball.APIEventDetail,
	minute int,
	extra *int,
	debounceCount int,
) providerintegrity.EventFact {
	return providerintegrity.EventFact{
		Key:           key,
		TeamID:        teamID,
		PlayerID:      playerID,
		Type:          string(eventType),
		Detail:        string(detail),
		Minute:        minute,
		Extra:         extra,
		DebounceCount: debounceCount,
	}
}
