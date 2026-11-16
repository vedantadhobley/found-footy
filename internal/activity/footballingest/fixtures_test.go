// Native fixture activity tests enforce full validation, retry-safe identities and independent owner recovery.
package footballingest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// fixtureStoreStub exposes the native storage contract without allocating identities or using legacy repositories.
type fixtureStoreStub struct {
	imports     []football.FixtureImport
	importFn    func(football.FixtureImport) (football.FixtureImportResult, error)
	prepare     func(football.FixtureBinding, football.FeedPolicy) (*football.FeedTarget, error)
	feedRows    []football.FixtureBinding
	refreshRows []football.FixtureBinding
	apply       func(football.Match, time.Time, football.FeedPolicy) (football.FixtureImportResult, error)
}

// ImportFixture records validated commands before simulating an atomic commit.
func (s *fixtureStoreStub) ImportFixture(_ context.Context, in football.FixtureImport) (football.FixtureImportResult, error) {
	s.imports = append(s.imports, in)
	return s.importFn(in)
}

// PrepareFixtureFeed delegates guarded eligibility under the explicit cycle policy.
func (s *fixtureStoreStub) PrepareFixtureFeed(_ context.Context, binding football.FixtureBinding, policy football.FeedPolicy) (*football.FeedTarget, error) {
	return s.prepare(binding, policy)
}

// ListFixtureFeedCandidates returns every supplied durable owner candidate.
func (s *fixtureStoreStub) ListFixtureFeedCandidates(context.Context, time.Time, time.Duration) ([]football.FixtureBinding, error) {
	return s.feedRows, nil
}

// ListFixtureScheduleRefresh retains deferred identities regardless of obsolete kickoff dates.
func (s *fixtureStoreStub) ListFixtureScheduleRefresh(context.Context, time.Time) ([]football.FixtureBinding, error) {
	return s.refreshRows, nil
}

// RefreshFixtureSchedule delegates a monotonic schedule write rather than source incident reconciliation.
func (s *fixtureStoreStub) RefreshFixtureSchedule(_ context.Context, match football.Match, at time.Time, policy football.FeedPolicy) (football.FixtureImportResult, error) {
	return s.apply(match, at, policy)
}

// ownerStub records attempted starts including retry-idempotent already-running equivalents.
type ownerStub struct {
	targets []football.FeedTarget
	failID  int64
}

// EnsureFootballFeed simulates failure for one fixture without blocking independent starts.
func (s *ownerStub) EnsureFootballFeed(_ context.Context, target football.FeedTarget) error {
	s.targets = append(s.targets, target)
	if target.Authority.FixtureID == s.failID {
		return errors.New("owner unavailable")
	}
	return nil
}

// nativeFixtureCase supplies a tracked participant in an unseeded cup with a verified competition slug.
func nativeFixtureCase() (football.Match, ImportFixturesInput) {
	at := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	season := 2026
	match := football.Match{Ref: football.MatchRef{Source: football.SourceESPN, ID: "401905188"}, Kickoff: at.Add(time.Hour),
		Home: football.Team{ID: "660", Name: "Tracked club"}, Away: football.Team{ID: "206", Name: "Cup opponent"},
		Competition: football.Competition{ID: "777", Slug: "eng.fa", Name: "Unseeded cup", Season: &season}, Phase: football.PhaseScheduled}
	return match, ImportFixturesInput{Matches: []football.Match{match}, ObservedAt: at, ActivationWindow: 5 * time.Minute,
		CompetitionPriorities: map[string]int{"eng.fa": 40}, OtherCompetitionPriority: 500}
}

// nativeBinding constructs canonical identity independently of the source match number.
func nativeBinding(id int64) football.FixtureBinding {
	return football.FixtureBinding{FixtureID: id, Match: football.MatchRef{Source: football.SourceESPN, ID: football.MatchID(fmt.Sprint(400000000 + id))}}
}

// TestFixtureAcquisitionRejectsEntireUncertainInventory prevents selection or routing errors from escaping toward storage.
func TestFixtureAcquisitionRejectsEntireUncertainInventory(t *testing.T) {
	for _, mode := range []string{"nil", "duplicate", "untracked", "outside", "bad route", "bad source id"} {
		t.Run(mode, func(t *testing.T) {
			match, input := nativeFixtureCase()
			rows := []football.Match{match}
			switch mode {
			case "nil":
				rows = nil
			case "duplicate":
				rows = append(rows, match)
			case "untracked":
				rows[0].Home.ID = "999"
			case "outside":
				rows[0].Kickoff = input.ObservedAt.Add(25 * time.Hour)
			case "bad route":
				rows[0].Competition.Slug = "https://example.invalid/eng.fa"
			case "bad source id":
				rows[0].Ref.ID = "not-a-readable-ESPN-event"
			}
			schedule := &scheduleStub{discover: func(context.Context, time.Time, time.Time, []football.TeamID) ([]football.Match, error) {
				return rows, nil
			}}
			_, err := (&Activities{Schedule: schedule}).FetchFootballFixtures(context.Background(), FetchFixturesInput{From: input.ObservedAt, Until: input.ObservedAt.Add(24 * time.Hour), Tracked: []football.TeamID{"660"}})
			if err == nil {
				t.Fatal("uncertain inventory accepted")
			}
		})
	}
}

// TestFixtureImportValidatesAllRowsBeforeWriting keeps malformed suffixes from creating a canonical prefix.
func TestFixtureImportValidatesAllRowsBeforeWriting(t *testing.T) {
	for _, mode := range []string{"duplicate", "no season", "unsafe route", "unreadable source"} {
		t.Run(mode, func(t *testing.T) {
			match, input := nativeFixtureCase()
			bad := match
			bad.Ref.ID = "401905189"
			switch mode {
			case "duplicate":
				bad.Ref = match.Ref
			case "no season":
				bad.Competition.Season = nil
			case "unsafe route":
				bad.Competition.Slug = "../eng.fa"
			case "unreadable source":
				bad.Ref.ID = "unreadable"
			}
			input.Matches = append(input.Matches, bad)
			store := &fixtureStoreStub{}
			if _, err := (&Activities{Fixtures: store}).ImportFootballFixtures(context.Background(), input); err == nil || len(store.imports) != 0 {
				t.Fatal("invalid import escaped validation or mutated a prefix")
			}
		})
	}
}

// TestFixtureImportRetriesKeepNoopIdentitiesAndSlugPriorities recovers effects after a committed-prefix acknowledgement is lost.
func TestFixtureImportRetriesKeepNoopIdentitiesAndSlugPriorities(t *testing.T) {
	match, input := nativeFixtureCase()
	second := match
	second.Ref.ID = "401905189"
	second.Competition.Slug = "other.cup"
	input.Matches = append(input.Matches, second)
	committed := make(map[football.MatchRef]football.FixtureBinding)
	fail := true
	store := &fixtureStoreStub{importFn: func(command football.FixtureImport) (football.FixtureImportResult, error) {
		if command.Match.Ref == second.Ref && fail {
			return football.FixtureImportResult{}, errors.New("write interrupted")
		}
		if binding, ok := committed[command.Match.Ref]; ok {
			return football.FixtureImportResult{Binding: binding, Outcome: football.ImportNoop}, nil
		}
		binding := football.FixtureBinding{FixtureID: 2000000 + int64(len(committed)), Match: command.Match.Ref}
		committed[command.Match.Ref] = binding
		return football.FixtureImportResult{Binding: binding, Outcome: football.ImportCreated}, nil
	}}
	a := &Activities{Fixtures: store}
	if _, err := a.ImportFootballFixtures(context.Background(), input); err == nil || len(committed) != 1 {
		t.Fatal("expected committed prefix was not simulated")
	}
	fail = false
	out, err := a.ImportFootballFixtures(context.Background(), input)
	if err != nil || len(out) != 2 || out[0].Outcome != football.ImportNoop || out[0].Binding != committed[match.Ref] || len(committed) != 2 {
		t.Fatalf("retry lost canonical identities: %+v, %v", out, err)
	}
	if store.imports[0].CompetitionPriority != 40 || store.imports[len(store.imports)-1].CompetitionPriority != 500 {
		t.Fatal("priority used source numeric ID instead of configured slug")
	}
}

// TestOwnerAssuranceContinuesAfterPrepareAndStartFailures avoids starving later watchdog candidates behind one bad fixture.
func TestOwnerAssuranceContinuesAfterPrepareAndStartFailures(t *testing.T) {
	_, input := nativeFixtureCase()
	bindings := []football.FixtureBinding{nativeBinding(1), nativeBinding(2), nativeBinding(3), nativeBinding(4)}
	owners := &ownerStub{failID: 2}
	var prepared []int64
	store := &fixtureStoreStub{prepare: func(binding football.FixtureBinding, policy football.FeedPolicy) (*football.FeedTarget, error) {
		prepared = append(prepared, binding.FixtureID)
		if !policy.At.Equal(input.ObservedAt) {
			t.Fatal("controller substituted a wall-clock observation")
		}
		if binding.FixtureID == 1 {
			return nil, errors.New("one fixture unavailable")
		}
		if binding.FixtureID == 3 {
			return nil, nil // Not currently eligible; internal demotion needs no public notification.
		}
		return &football.FeedTarget{Authority: football.SourceAuthority{FixtureBinding: binding, Epoch: 1}, League: "eng.fa"}, nil
	}}
	out, err := (&Activities{Fixtures: store, Owners: owners}).EnsureFootballFixtureFeeds(context.Background(), EnsureFeedsInput{
		Bindings: bindings, Policy: FeedPolicyInput{At: input.ObservedAt, ActivationWindow: input.ActivationWindow, UnstartedGrace: 6 * time.Hour},
	})
	if err == nil || out.Considered != 4 || out.Ensured != 1 || !reflect.DeepEqual(prepared, []int64{1, 2, 3, 4}) || len(owners.targets) != 2 || owners.targets[1].Authority.FixtureID != 4 {
		t.Fatalf("independent assurance starved: %+v, %+v, %v", out, prepared, err)
	}
}

// TestScheduleRefreshUsesStoredSourceIdentityAndObservation preserves delayed fixtures outside the current date board.
func TestScheduleRefreshUsesStoredSourceIdentityAndObservation(t *testing.T) {
	match, input := nativeFixtureCase()
	binding := football.FixtureBinding{FixtureID: 900001, Match: match.Ref}
	schedule := &scheduleStub{refresh: func(_ context.Context, ref football.MatchRef) (football.Match, error) {
		if ref != binding.Match {
			t.Fatal("refresh used canonical ID as source ID")
		}
		return match, nil
	}}
	store := &fixtureStoreStub{apply: func(got football.Match, at time.Time, policy football.FeedPolicy) (football.FixtureImportResult, error) {
		if got.Ref != match.Ref || !at.Equal(input.ObservedAt) || !policy.At.Equal(input.ObservedAt) {
			t.Fatal("refresh lost source identity or monotonic observation")
		}
		return football.FixtureImportResult{Binding: binding, Outcome: football.ImportNoop}, nil
	}}
	a := &Activities{Schedule: schedule, Fixtures: store}
	got, err := a.FetchFootballFixtureRefresh(context.Background(), binding)
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.ApplyFootballFixtureRefresh(context.Background(), ApplyFixtureRefreshInput{Match: got, ObservedAt: input.ObservedAt,
		Policy: FeedPolicyInput{At: input.ObservedAt, ActivationWindow: input.ActivationWindow, UnstartedGrace: 6 * time.Hour}})
	if err != nil || out.Binding != binding || out.Outcome != football.ImportNoop {
		t.Fatalf("refresh lost noop identity: %+v, %v", out, err)
	}
}
