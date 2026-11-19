// Reviewed cutover inputs describe a bounded identity migration, never provider discovery or runtime enablement.
package pg

import (
	"cmp"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	// FootballCutoverVersion requires independently reviewed parent identities.
	FootballCutoverVersion = 2
	// MaximumFootballCutoverFixtures bounds one atomic review and its lock set.
	MaximumFootballCutoverFixtures = 128
	// MaximumFootballCutoverTeams bounds the complete reviewed team catalog.
	MaximumFootballCutoverTeams = 512
	// MaximumFootballCutoverCompetitions bounds independently reviewed competitions.
	MaximumFootballCutoverCompetitions = 128
	// MaximumFootballCutoverBytes excludes raw source documents from operator inputs.
	MaximumFootballCutoverBytes = 2 << 20
	// FootballCutoverObservationWindow matches one existing slow schedule-refresh interval.
	FootballCutoverObservationWindow = 15 * time.Minute
)

// FootballCutoverTeam binds an existing canonical team independently of fixture membership.
type FootballCutoverTeam struct {
	TeamID         int             `json:"team_id"`
	SourceTeamID   football.TeamID `json:"source_team_id"`
	ObservedAt     time.Time       `json:"observed_at"`
	EvidenceSHA256 string          `json:"evidence_sha256"`
}

// FootballCutoverCompetition preserves an existing competition and its stored priority.
type FootballCutoverCompetition struct {
	CompetitionID       int                    `json:"competition_id"`
	SourceCompetitionID football.CompetitionID `json:"source_competition_id"`
	ObservedAt          time.Time              `json:"observed_at"`
	EvidenceSHA256      string                 `json:"evidence_sha256"`
}

// FootballCutoverAction distinguishes identity-only history from explicit never-played ownership.
type FootballCutoverAction string

const (
	CutoverBindCompleted    FootballCutoverAction = "bind_completed"
	CutoverTransferUnplayed FootballCutoverAction = "transfer_unplayed"
)

// FootballCutoverFixture pins both canonical orientation and reviewed normalized source identity.
// EvidenceSHA256 identifies retained header evidence; the command never fetches or authenticates it.
type FootballCutoverFixture struct {
	FixtureID      int64                 `json:"fixture_id"`
	HomeTeamID     int                   `json:"home_team_id"`
	AwayTeamID     int                   `json:"away_team_id"`
	CompetitionID  int                   `json:"competition_id"`
	ExpectedEpoch  int64                 `json:"expected_epoch"`
	Action         FootballCutoverAction `json:"action"`
	Match          football.Match        `json:"match"`
	ObservedAt     time.Time             `json:"observed_at"`
	EvidenceSHA256 string                `json:"evidence_sha256"`
}

// FootballCutoverManifest covers all noncompleted fixtures and retained history in [From, Until).
// Extra explicitly reviewed historical fixtures are allowed. Policy is explicit, not read from worker config.
type FootballCutoverManifest struct {
	Version                 int                          `json:"version"`
	From                    time.Time                    `json:"from"`
	Until                   time.Time                    `json:"until"`
	ActivationWindowSeconds int                          `json:"activation_window_seconds"`
	UnstartedGraceSeconds   int                          `json:"unstarted_grace_seconds"`
	Teams                   []FootballCutoverTeam        `json:"teams"`
	Competitions            []FootballCutoverCompetition `json:"competitions"`
	Fixtures                []FootballCutoverFixture     `json:"fixtures"`
}

// FootballCutoverBlock is a bounded diagnostic, not an instruction to repair data automatically.
type FootballCutoverBlock string

const (
	CutoverMissingFixture       FootballCutoverBlock = "fixture_not_found"
	CutoverIdentityChanged      FootballCutoverBlock = "canonical_identity_changed"
	CutoverUnsupportedOrigin    FootballCutoverBlock = "not_legacy_origin"
	CutoverNotCompleted         FootballCutoverBlock = "fixture_not_completed"
	CutoverSourceNotTerminal    FootballCutoverBlock = "source_not_terminal"
	CutoverPlayedOrInflight     FootballCutoverBlock = "played_or_inflight"
	CutoverEpochChanged         FootballCutoverBlock = "authority_epoch_changed"
	CutoverAlreadyNative        FootballCutoverBlock = "already_espn_owned"
	CutoverReferenceConflict    FootballCutoverBlock = "source_reference_conflict"
	CutoverMissingParent        FootballCutoverBlock = "canonical_parent_not_registered"
	CutoverStaleObservation     FootballCutoverBlock = "source_observation_stale_or_future"
	CutoverUnlistedFixtures     FootballCutoverBlock = "unlisted_retained_fixtures"
	CutoverInventoryTooLarge    FootballCutoverBlock = "retained_inventory_exceeds_bound"
	CutoverFutureParentEvidence FootballCutoverBlock = "parent_evidence_is_future"
)

// FootballCutoverParentItem reports one declared identity in its typed plan/receipt collection.
type FootballCutoverParentItem struct {
	CanonicalID    int                    `json:"canonical_id"`
	ExternalID     string                 `json:"external_id"`
	BindingExists  bool                   `json:"binding_exists"`
	EvidenceSHA256 string                 `json:"evidence_sha256"`
	Blocked        []FootballCutoverBlock `json:"blocked"`
}

// FootballCutoverItem reports current state separately from an immutable operation receipt.
type FootballCutoverItem struct {
	FixtureID      int64                     `json:"fixture_id"`
	Action         FootballCutoverAction     `json:"action"`
	Binding        football.FixtureBinding   `json:"binding"`
	State          fixture.State             `json:"fixture_state"`
	Authority      *football.SourceAuthority `json:"authority"`
	BindingExists  bool                      `json:"binding_exists"`
	EvidenceSHA256 string                    `json:"evidence_sha256"`
	Blocked        []FootballCutoverBlock    `json:"blocked"`
}

// FootballCutoverPlan binds approval to the manifest and one consistent database snapshot.
type FootballCutoverPlan struct {
	Version            int                         `json:"version"`
	ManifestHash       string                      `json:"manifest_hash"`
	ExpectedToken      string                      `json:"expected_token"`
	Eligible           bool                        `json:"eligible"`
	Teams              []FootballCutoverParentItem `json:"teams"`
	Competitions       []FootballCutoverParentItem `json:"competitions"`
	Items              []FootballCutoverItem       `json:"items"`
	Blocked            []FootballCutoverBlock      `json:"blocked"`
	UnlistedFixtureIDs []int64                     `json:"unlisted_fixture_ids"`
}

// FootballCutoverRequest requires the exact dry-run token and external writer-drain attestation.
type FootballCutoverRequest struct {
	Manifest         FootballCutoverManifest `json:"manifest"`
	ExpectedToken    string                  `json:"expected_token"`
	OperationID      uuid.UUID               `json:"operation_id"`
	MappingsReviewed bool                    `json:"mappings_reviewed"`
	WritersDrained   bool                    `json:"writers_drained"`
}

// FootballCutoverReceipt records one whole-manifest commit without raw provider bodies or reader state.
type FootballCutoverReceipt struct {
	Version               int                         `json:"version"`
	OperationID           uuid.UUID                   `json:"operation_id"`
	RequestHash           string                      `json:"request_hash"`
	ManifestHash          string                      `json:"manifest_hash"`
	ExpectedToken         string                      `json:"expected_token"`
	AppliedAt             time.Time                   `json:"applied_at"`
	Committed             []FootballCutoverItem       `json:"committed"`
	CommittedTeams        []FootballCutoverParentItem `json:"committed_teams"`
	CommittedCompetitions []FootballCutoverParentItem `json:"committed_competitions"`
}

// FootballCutoverResult never presents an old receipt as current reader eligibility.
type FootballCutoverResult struct {
	Applied        bool                   `json:"applied"`
	AlreadyApplied bool                   `json:"already_applied"`
	Receipt        FootballCutoverReceipt `json:"receipt"`
	Current        FootballCutoverPlan    `json:"current"`
}

// Normalize validates before opening PostgreSQL and makes row order/timezone irrelevant to review hashes.
func (m FootballCutoverManifest) Normalize() (FootballCutoverManifest, error) {
	if m.Version != FootballCutoverVersion {
		return m, fmt.Errorf("%w: cutover version %d required with explicit parent catalogs", football.ErrSourceConflict, FootballCutoverVersion)
	}
	if m.From.IsZero() || !m.Until.After(m.From) || m.Until.Sub(m.From) > 14*24*time.Hour ||
		m.ActivationWindowSeconds < 1 || m.ActivationWindowSeconds > 86400 || m.UnstartedGraceSeconds < 1 || m.UnstartedGraceSeconds > 86400 ||
		len(m.Teams)+len(m.Competitions) == 0 || len(m.Teams) > MaximumFootballCutoverTeams ||
		len(m.Competitions) > MaximumFootballCutoverCompetitions || len(m.Fixtures) > MaximumFootballCutoverFixtures {
		return m, fmt.Errorf("%w: invalid cutover bounds or policy", football.ErrSourceConflict)
	}
	m.From, m.Until = m.From.UTC(), m.Until.UTC()
	m.Teams = slices.Clone(m.Teams)
	m.Competitions = slices.Clone(m.Competitions)
	slices.SortFunc(m.Teams, func(a, b FootballCutoverTeam) int { return cmp.Compare(a.TeamID, b.TeamID) })
	slices.SortFunc(m.Competitions, func(a, b FootballCutoverCompetition) int { return cmp.Compare(a.CompetitionID, b.CompetitionID) })
	teams, teamIDs, leagues, leagueIDs := map[string]int{}, map[int]string{}, map[string]int{}, map[int]string{}
	for i := range m.Teams {
		p := &m.Teams[i]
		if !validCutoverParent(p.TeamID, string(p.SourceTeamID), p.ObservedAt, p.EvidenceSHA256) ||
			!cutoverPair(teams, teamIDs, string(p.SourceTeamID), p.TeamID) {
			return m, fmt.Errorf("%w: invalid or repeated reviewed team mapping", football.ErrSourceConflict)
		}
		p.ObservedAt = p.ObservedAt.UTC()
	}
	for i := range m.Competitions {
		p := &m.Competitions[i]
		if !validCutoverParent(p.CompetitionID, string(p.SourceCompetitionID), p.ObservedAt, p.EvidenceSHA256) ||
			!cutoverPair(leagues, leagueIDs, string(p.SourceCompetitionID), p.CompetitionID) {
			return m, fmt.Errorf("%w: invalid or repeated reviewed competition mapping", football.ErrSourceConflict)
		}
		p.ObservedAt = p.ObservedAt.UTC()
	}
	m.Fixtures = slices.Clone(m.Fixtures)
	slices.SortFunc(m.Fixtures, func(a, b FootballCutoverFixture) int {
		if a.FixtureID < b.FixtureID {
			return -1
		}
		if a.FixtureID > b.FixtureID {
			return 1
		}
		return 0
	})
	matches := map[football.MatchID]bool{}
	for i := range m.Fixtures {
		f := &m.Fixtures[i]
		if f.FixtureID < 1 || (i > 0 && f.FixtureID == m.Fixtures[i-1].FixtureID) || matches[f.Match.Ref.ID] ||
			f.HomeTeamID < 1 || f.AwayTeamID < 1 || f.HomeTeamID == f.AwayTeamID || f.CompetitionID < 1 ||
			f.HomeTeamID > math.MaxInt32 || f.AwayTeamID > math.MaxInt32 || f.CompetitionID > math.MaxInt32 ||
			f.ExpectedEpoch < 0 || f.ExpectedEpoch == math.MaxInt64 || f.ObservedAt.IsZero() || !validCutoverHash(f.EvidenceSHA256) ||
			f.Match.Validate() != nil || !football.ValidFeedRoute(f.Match.Ref, f.Match.Competition.Slug) ||
			strings.TrimSpace(f.Match.Home.Name) == "" || strings.TrimSpace(f.Match.Away.Name) == "" || strings.TrimSpace(f.Match.Competition.Name) == "" {
			return m, fmt.Errorf("%w: invalid cutover fixture %d", football.ErrSourceConflict, f.FixtureID)
		}
		if f.Action != CutoverBindCompleted && f.Action != CutoverTransferUnplayed {
			return m, fmt.Errorf("%w: unsupported cutover action", football.ErrSourceConflict)
		}
		if f.Action == CutoverTransferUnplayed && (football.MatchProvesPlay(f.Match) ||
			(f.Match.Phase != football.PhaseScheduled && f.Match.Phase != football.PhasePostponed)) {
			return m, fmt.Errorf("%w: transfer requires a never-played source header", football.ErrSourceConflict)
		}
		f.Match.Kickoff, f.ObservedAt = f.Match.Kickoff.UTC(), f.ObservedAt.UTC()
		matches[f.Match.Ref.ID] = true
		if teams[string(f.Match.Home.ID)] != f.HomeTeamID || teams[string(f.Match.Away.ID)] != f.AwayTeamID ||
			leagues[string(f.Match.Competition.ID)] != f.CompetitionID {
			return m, fmt.Errorf("%w: fixture must match explicitly declared parent mappings", football.ErrSourceConflict)
		}
	}
	return m, nil
}

// cutoverPair rejects repeated declarations as well as contradictory one-to-one mappings.
func cutoverPair(forward map[string]int, reverse map[int]string, external string, canonical int) bool {
	if _, ok := forward[external]; ok {
		return false
	}
	if _, ok := reverse[canonical]; ok {
		return false
	}
	forward[external], reverse[canonical] = canonical, external
	return true
}

// validCutoverParent admits only concrete, existing-parent references with retained review evidence.
func validCutoverParent(canonical int, external string, observed time.Time, hash string) bool {
	return canonical > 0 && canonical <= math.MaxInt32 && validFootballIdentity(football.SourceESPN, external) &&
		!observed.IsZero() && validCutoverHash(hash)
}

// validCutoverHash rejects abbreviated, mixed-case or malformed review tokens.
func validCutoverHash(value string) bool {
	if len(value) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 32 && value == hex.EncodeToString(decoded)
}
