// Membership activity tests preserve explicit configured coverage through stale caches, failures and season changes.
package footballingest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// scheduleStub exposes native source operations without creating an HTTP client.
type scheduleStub struct {
	member     func(context.Context, string, int) ([]football.Team, error)
	discover   func(context.Context, time.Time, time.Time, []football.TeamID) ([]football.Match, error)
	refresh    func(context.Context, football.MatchRef) (football.Match, error)
	memberGets int
}

// Membership counts attempted refreshes so fresh cache tests prove there was no source request.
func (s *scheduleStub) Membership(ctx context.Context, slug string, season int) ([]football.Team, error) {
	s.memberGets++
	return s.member(ctx, slug, season)
}

// Discover delegates only the bounded acquisition boundary under test.
func (s *scheduleStub) Discover(ctx context.Context, from, until time.Time, tracked []football.TeamID) ([]football.Match, error) {
	return s.discover(ctx, from, until, tracked)
}

// Refresh delegates a single retained source identity.
func (s *scheduleStub) Refresh(ctx context.Context, ref football.MatchRef) (football.Match, error) {
	return s.refresh(ctx, ref)
}

// membershipStoreStub stores one full seed and records replacements, including unintended clearing.
type membershipStoreStub struct {
	cached    *football.MembershipRoster
	loadErr   error
	writeErr  error
	winner    *football.MembershipRoster
	writes    []football.MembershipRoster
	requested football.MembershipSeed
}

// LoadMembership captures seed provenance instead of borrowing another configured season.
func (s *membershipStoreStub) LoadMembership(_ context.Context, seed football.MembershipSeed) (*football.MembershipRoster, error) {
	s.requested = seed
	return s.cached, s.loadErr
}

// ReplaceMembership captures only successfully validated complete responses.
func (s *membershipStoreStub) ReplaceMembership(_ context.Context, roster football.MembershipRoster) error {
	s.writes = append(s.writes, roster)
	if s.writeErr == nil {
		s.cached = &roster
		if s.winner != nil {
			s.cached = s.winner
		}
	}
	return s.writeErr
}

// TestMembershipRefreshUsesConcurrentWinningRoster prevents stale fetched teams from escaping a correctly guarded write.
func TestMembershipRefreshUsesConcurrentWinningRoster(t *testing.T) {
	in, roster := membershipCase()
	winner := roster
	winner.RefreshedAt = in.At.Add(time.Minute)
	winner.Teams = []football.Team{{ID: "999", Name: "Newer promoted team"}}
	store := &membershipStoreStub{winner: &winner}
	schedule := &scheduleStub{member: func(context.Context, string, int) ([]football.Team, error) { return roster.Teams, nil }}
	out, err := (&Activities{Memberships: store, Schedule: schedule}).RefreshFootballMembership(context.Background(), in)
	if err != nil || !reflect.DeepEqual(out.Roster, winner) {
		t.Fatalf("older HTTP response escaped durable cache: %+v, %v", out, err)
	}
}

// membershipCase supplies national-team membership with an explicitly chosen source season.
func membershipCase() (MembershipInput, football.MembershipRoster) {
	at := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	seed := football.MembershipSeed{Slug: "fifa.world", Season: 2025}
	return MembershipInput{Seed: seed, At: at, TTL: 24 * time.Hour}, football.MembershipRoster{
		Seed: seed, Teams: []football.Team{{ID: "660", Name: "Tracked national team"}}, RefreshedAt: at.Add(-time.Hour),
	}
}

// TestMembershipFreshCacheMakesNoSourceRequest includes a newer concurrent cache winning over an older workflow clock.
func TestMembershipFreshCacheMakesNoSourceRequest(t *testing.T) {
	for _, age := range []time.Duration{time.Hour, -time.Hour} {
		in, roster := membershipCase()
		roster.RefreshedAt = in.At.Add(-age)
		store, schedule := &membershipStoreStub{cached: &roster}, &scheduleStub{}
		out, err := (&Activities{Memberships: store, Schedule: schedule}).RefreshFootballMembership(context.Background(), in)
		if err != nil || out.Refreshed || out.Stale || schedule.memberGets != 0 || len(store.writes) != 0 || !reflect.DeepEqual(out.Roster, roster) {
			t.Fatalf("fresh membership changed: %+v, %v", out, err)
		}
	}
}

// TestMembershipFailurePreservesOriginalSeedAndTimestamp never converts failed or empty acquisition into roster deletion.
func TestMembershipFailurePreservesOriginalSeedAndTimestamp(t *testing.T) {
	for _, mode := range []string{"transport", "empty", "duplicate", "blank name"} {
		t.Run(mode, func(t *testing.T) {
			in, roster := membershipCase()
			roster.RefreshedAt = in.At.Add(-48 * time.Hour)
			store := &membershipStoreStub{cached: &roster}
			schedule := &scheduleStub{member: func(_ context.Context, slug string, season int) ([]football.Team, error) {
				if slug != in.Seed.Slug || season != in.Seed.Season {
					t.Fatal("explicit national-team season changed")
				}
				switch mode {
				case "transport":
					return nil, &espn.ScheduleError{Reason: espn.ScheduleTransport, Stage: "membership"}
				case "empty":
					return []football.Team{}, nil
				case "duplicate":
					return append(roster.Teams, roster.Teams...), nil
				default:
					return []football.Team{{ID: "660", Name: " "}}, nil
				}
			}}
			out, err := (&Activities{Memberships: store, Schedule: schedule}).RefreshFootballMembership(context.Background(), in)
			if err != nil || !out.Stale || out.Refreshed || len(store.writes) != 0 || !reflect.DeepEqual(out.Roster, roster) {
				t.Fatalf("stale coverage was replaced: %+v, %v", out, err)
			}
		})
	}
}

// TestMembershipWithoutFallbackFailsClosed prevents a failed newly configured seed from silently shrinking coverage.
func TestMembershipWithoutFallbackFailsClosed(t *testing.T) {
	in, _ := membershipCase()
	for _, teams := range [][]football.Team{nil, {}, {{ID: "660", Name: ""}}} {
		store := &membershipStoreStub{}
		schedule := &scheduleStub{member: func(context.Context, string, int) ([]football.Team, error) { return teams, nil }}
		if _, err := (&Activities{Memberships: store, Schedule: schedule}).RefreshFootballMembership(context.Background(), in); err == nil || len(store.writes) != 0 {
			t.Fatal("unknown membership accepted or written")
		}
	}
	_, old := membershipCase()
	old.Seed.Season--
	store := &membershipStoreStub{cached: &old}
	if _, err := (&Activities{Memberships: store, Schedule: &scheduleStub{}}).RefreshFootballMembership(context.Background(), in); err == nil {
		t.Fatal("a different season supplied fallback coverage")
	}
}

// TestMembershipRefreshCommitsExplicitSeedOnly verifies successful refresh timestamps and storage errors propagate.
func TestMembershipRefreshCommitsExplicitSeedOnly(t *testing.T) {
	in, roster := membershipCase()
	for _, writeErr := range []error{nil, errors.New("database unavailable")} {
		store := &membershipStoreStub{writeErr: writeErr}
		schedule := &scheduleStub{member: func(context.Context, string, int) ([]football.Team, error) { return roster.Teams, nil }}
		out, err := (&Activities{Memberships: store, Schedule: schedule}).RefreshFootballMembership(context.Background(), in)
		if (err != nil) != (writeErr != nil) || len(store.writes) != 1 || store.writes[0].Seed != in.Seed || !store.writes[0].RefreshedAt.Equal(in.At) {
			t.Fatalf("incorrect membership commit: %+v, %v", store.writes, err)
		}
		if err == nil && (!out.Refreshed || out.Stale) {
			t.Fatalf("successful refresh not reported: %+v", out)
		}
	}
}

// TestMembershipCancellationDoesNotBecomeStaleSuccess keeps shutdown and caller cancellation observable.
func TestMembershipCancellationDoesNotBecomeStaleSuccess(t *testing.T) {
	in, roster := membershipCase()
	roster.RefreshedAt = in.At.Add(-48 * time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	schedule := &scheduleStub{member: func(context.Context, string, int) ([]football.Team, error) { cancel(); return nil, context.Canceled }}
	_, err := (&Activities{Memberships: &membershipStoreStub{cached: &roster}, Schedule: schedule}).RefreshFootballMembership(ctx, in)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation hidden by stale fallback: %v", err)
	}
}

// TestSourceErrorRetainsBoundedBackoffAndPermanentRefusal distinguishes transport recovery from malformed source contracts.
func TestSourceErrorRetainsBoundedBackoffAndPermanentRefusal(t *testing.T) {
	for _, tc := range []struct {
		reason    espn.ScheduleFailure
		status    int
		permanent bool
	}{
		{espn.ScheduleTransport, 0, false}, {espn.ScheduleRateLimited, 429, false}, {espn.ScheduleHTTP, 503, false},
		{espn.ScheduleAccess, 403, true}, {espn.ScheduleDocument, 0, true}, {espn.ScheduleConflict, 0, true}, {espn.ScheduleHTTP, 404, true},
	} {
		err := sourceError(&espn.ScheduleError{Reason: tc.reason, HTTPStatus: tc.status, RetryAfter: 90 * time.Second})
		var app *temporal.ApplicationError
		if !errors.As(err, &app) || app.NonRetryable() != tc.permanent || app.NextRetryDelay() != 90*time.Second {
			t.Fatalf("bad source policy for %s/%d: %v", tc.reason, tc.status, err)
		}
	}
}

// TestConfigCopiesAndRejectsUnsafeRoutes keeps worker-owned slices and maps out of later mutable activity results.
func TestConfigCopiesAndRejectsUnsafeRoutes(t *testing.T) {
	in, _ := membershipCase()
	a := &Activities{Config: Config{Seeds: []football.MembershipSeed{in.Seed}, MembershipTTL: in.TTL,
		ActivationWindow: 5 * time.Minute, UnstartedGrace: 6 * time.Hour, LookaheadDays: 30,
		CompetitionPriorities: map[string]int{"esp.1": 10}, OtherCompetitionPriority: 500, CompletedFixtureDates: 14}}
	out, err := a.GetFootballIngestConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out.Seeds[0].Season, out.CompetitionPriorities["esp.1"] = 2020, 1
	if a.Config.Seeds[0].Season != 2025 || a.Config.CompetitionPriorities["esp.1"] != 10 {
		t.Fatal("config accessor exposed mutable worker configuration")
	}
	a.Config.Seeds[0].Slug = "https://example.invalid/eng.1"
	if _, err := a.GetFootballIngestConfig(context.Background()); err == nil {
		t.Fatal("URL accepted as source league")
	}
}
