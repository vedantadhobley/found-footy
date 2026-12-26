// Required object manifest for adoption and post-migration schema verification.
package pg

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var requiredTables = []string{
	"fixtures", "events", "event_monitor_workflows", "event_download_workflows",
	"event_drop_workflows", "event_downstream_workflows", "video_assets",
	"video_shares", "event_search_candidates", "team_aliases",
	"tracked_teams_cache", "twitter_sessions", "event_log",
	"webhook_subscriptions", "webhook_deliveries", "outbox_cursor",
}

var requiredIndexes = []string{
	"fixtures_staging_by_kickoff", "fixtures_active_by_polled", "fixtures_completed_recent",
	"fixtures_completed_by_kickoff",
	"events_fixture", "events_pending_work", "events_by_first_seen",
	"event_downstream_workflows_pending", "video_assets_event_popularity",
	"video_assets_unreclaimed_event", "video_assets_unreclaimed_fixture_event",
	"video_asset_validations_asset", "video_asset_validations_event",
	"video_selection_commits_event",
	"video_shares_event_rank_active", "video_shares_event_asset", "video_shares_event",
	"video_shares_asset", "event_search_candidates_event", "event_search_candidates_fixture",
	"event_search_candidates_discovered_at", "event_search_candidates_credited_asset",
	"event_search_candidates_observed_asset",
	"vision_observations_expiry", "event_search_candidates_vision_observation",
	"team_aliases_needs_refresh", "tracked_teams_cache_league_season",
	"tracked_teams_cache_refreshed_at", "event_log_created", "event_log_event",
	"event_log_source_access_recovery_operation",
	"event_log_football_cutover_operation",
	"webhook_deliveries_created",
}

var requiredTypes = []string{"fixture_state", "event_type", "share_state", "removal_reason"}

var requiredTriggers = []string{
	"trg_fixtures_updated_at", "trg_events_updated_at", "trg_team_aliases_updated_at",
	"trg_twitter_sessions_updated_at", "trg_webhook_subs_updated_at",
}

var requiredConstraints = []string{
	"event_log_football_cutover_receipt",
	"fixtures_terminal_observation_state",
	"events_identity_unique", "events_removed_state",
	"video_assets_identity_event_unique", "video_assets_identity_event_fixture_unique",
	"video_assets_event_fixture_fkey", "video_assets_superseded_identity_fkey",
	"video_assets_media_shape", "video_assets_popularity_positive", "video_assets_supersession_not_self",
	"video_assets_frame_rate_positive", "video_assets_reclaimed_after_seen",
	"video_asset_validations_pkey", "video_asset_validations_asset_fkey", "video_asset_validations_evidence",
	"video_selection_commits_pkey", "video_selection_commits_event_fkey", "video_selection_commits_record",
	"video_shares_asset_event_fkey", "video_shares_removed_state",
	"event_search_candidates_event_fixture_fkey", "event_search_candidates_credited_identity_fkey",
	"event_search_candidates_observed_identity_fkey",
	"event_search_candidates_duration_nonnegative", "event_search_candidates_age_nonnegative",
	"event_search_candidates_source_reference",
	"event_search_candidates_browser_media",
}

func verifyBaselineSchema(ctx context.Context, tx pgx.Tx) error {
	if err := requireExtension(ctx, tx, "pgcrypto"); err != nil {
		return err
	}
	for _, name := range requiredTables {
		if err := requireRelation(ctx, tx, name); err != nil {
			return err
		}
	}
	for _, name := range requiredTypes {
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_type t
				JOIN pg_namespace n ON n.oid = t.typnamespace
				WHERE n.nspname = 'public' AND t.typname = $1
			)
		`, name).Scan(&exists); err != nil {
			return fmt.Errorf("check type %s: %w", name, err)
		}
		if !exists {
			return fmt.Errorf("required type %s is missing", name)
		}
	}
	var functionExists bool
	if err := tx.QueryRow(ctx, `SELECT to_regprocedure('public.set_updated_at()') IS NOT NULL`).Scan(&functionExists); err != nil {
		return fmt.Errorf("check set_updated_at function: %w", err)
	}
	if !functionExists {
		return fmt.Errorf("required function set_updated_at() is missing")
	}
	for _, name := range requiredTriggers {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = $1 AND NOT tgisinternal)`, name).Scan(&exists); err != nil {
			return fmt.Errorf("check trigger %s: %w", name, err)
		}
		if !exists {
			return fmt.Errorf("required trigger %s is missing", name)
		}
	}
	return nil
}

func verifyCurrentSchema(ctx context.Context, tx pgx.Tx) error {
	if err := verifyBaselineSchema(ctx, tx); err != nil {
		return err
	}
	if err := requireExtension(ctx, tx, "unaccent"); err != nil {
		return err
	}
	for _, name := range []string{
		"provider_health", "provider_fixture_health", "provider_health_polls", "provider_health_polls_observed",
		"provider_mutation_receipts", "provider_mutation_receipts_observed",
		"fixture_source_refs", "fixture_source_refs_current", "fixture_source_authorities",
		"fixture_source_state", "football_source_health", "source_occurrences", "football_memberships",
		"football_team_ids", "football_player_ids", "football_competition_ids", "football_fixture_ids",
		"football_teams", "football_players", "football_competitions",
		"team_source_refs", "player_source_refs", "competition_source_refs",
	} {
		if err := requireRelation(ctx, tx, name); err != nil {
			return err
		}
	}
	// New tables belong to the post-migration contract, not the historical
	// baseline: old durable environments must be able to create them first.
	if err := requireRelation(ctx, tx, "video_asset_validations"); err != nil {
		return err
	}
	if err := requireRelation(ctx, tx, "video_selection_commits"); err != nil {
		return err
	}
	if err := requireRelation(ctx, tx, "twitter_api_request_gates"); err != nil {
		return err
	}
	if err := requireRelation(ctx, tx, "vision_observations"); err != nil {
		return err
	}
	for _, name := range requiredIndexes {
		if err := requireRelation(ctx, tx, name); err != nil {
			return err
		}
	}
	for _, pair := range [][2]string{
		{"fixtures", "origin_source"},
		{"football_teams", "id"}, {"football_players", "id"},
		{"football_competitions", "id"}, {"football_competitions", "priority"},
		{"team_source_refs", "team_id"}, {"team_source_refs", "source"}, {"team_source_refs", "external_id"},
		{"player_source_refs", "player_id"}, {"player_source_refs", "source"}, {"player_source_refs", "external_id"},
		{"competition_source_refs", "competition_id"}, {"competition_source_refs", "source"}, {"competition_source_refs", "external_id"},
		{"events", "event_period"},
		{"fixture_source_refs", "source"},
		{"fixture_source_refs", "external_id"},
		{"fixture_source_refs", "fixture_id"},
		{"fixture_source_refs", "is_current"},
		{"fixture_source_refs", "reader_league"},
		{"fixture_source_refs", "route_observed_at"},
		{"fixture_source_refs", "play_observed_at"},
		{"football_memberships", "source"}, {"football_memberships", "seed_slug"},
		{"football_memberships", "season"}, {"football_memberships", "refreshed_at"}, {"football_memberships", "teams"},
		{"fixture_source_authorities", "fixture_id"},
		{"fixture_source_authorities", "authority_epoch"},
		{"fixture_source_authorities", "source"},
		{"fixture_source_authorities", "external_id"},
		{"fixture_source_state", "authority_epoch"},
		{"fixture_source_state", "session_generation"},
		{"fixture_source_state", "session_id"},
		{"fixture_source_state", "lease_until"},
		{"fixture_source_state", "continuity"},
		{"fixture_source_state", "delivery_ordinal"},
		{"fixture_source_state", "wire_mid"},
		{"fixture_source_state", "checkpoint_mid"},
		{"fixture_source_state", "revision"},
		{"fixture_source_state", "readiness"},
		{"fixture_source_state", "destructive_allowed"},
		{"fixture_source_state", "retry_not_before"},
		{"fixture_source_state", "access_refused"},
		{"fixture_source_state", "last_failure"},
		{"fixture_source_state", "terminal_since"},
		{"fixture_source_state", "health_evidence"},
		{"football_source_health", "source"}, {"football_source_health", "generation"},
		{"football_source_health", "policy"}, {"football_source_health", "last_assessed_at"}, {"football_source_health", "evidence"},
		{"fixture_source_state", "baseline"},
		{"fixture_source_state", "normalized_observation"},
		{"fixture_source_state", "received_at"},
		{"fixture_source_state", "wire_received_at"},
		{"fixture_source_state", "delivery_hash"},
		{"source_occurrences", "fixture_id"},
		{"source_occurrences", "source"},
		{"source_occurrences", "external_match_id"},
		{"source_occurrences", "play_id"},
		{"source_occurrences", "last_generation"},
		{"source_occurrences", "current_event_id"},
		{"source_occurrences", "current_generation"},
		{"source_occurrences", "evidence"},
		{"source_occurrences", "accepted_incident"},
		{"events", "source_occurrence_id"},
		{"events", "source_generation"},
		{"provider_health", "last_observed_at"},
		{"provider_health", "generation"},
		{"provider_health", "policy"},
		{"provider_health", "evidence"},
		{"provider_fixture_health", "last_poll_id"},
		{"provider_fixture_health", "last_observed_at"},
		{"provider_fixture_health", "last_usable_at"},
		{"provider_fixture_health", "continuous_since"},
		{"provider_fixture_health", "clock_progress_at"},
		{"provider_fixture_health", "phase_since"},
		{"provider_fixture_health", "observed_status"},
		{"provider_fixture_health", "clock_status"},
		{"provider_fixture_health", "clock_elapsed"},
		{"provider_fixture_health", "clock_extra"},
		{"provider_fixture_health", "evidence"},
		{"provider_health_polls", "observed_at"},
		{"provider_health_polls", "failed_attempts"},
		{"provider_health_polls", "result"},
		{"provider_mutation_receipts", "observation_id"},
		{"provider_mutation_receipts", "fixture_id"},
		{"provider_mutation_receipts", "observed_at"},
		{"provider_mutation_receipts", "health_generation"},
		{"provider_mutation_receipts", "result"},
		{"video_assets", "hash_version"},
		{"fixtures", "terminal_observed_at"},
		{"event_search_candidates", "credited_asset_id"},
		{"event_search_candidates", "observed_asset_id"},
		{"event_search_candidates", "source_ref"},
		{"event_search_candidates", "browser_media"},
		{"event_search_candidates", "vision_processing"},
		{"event_search_candidates", "vision_observation_id"},
		{"vision_observations", "input_key"},
		{"vision_observations", "manifest"},
		{"vision_observations", "policy"},
		{"vision_observations", "state"},
		{"vision_observations", "owner_token"},
		{"vision_observations", "lease_until"},
		{"vision_observations", "attempts"},
		{"vision_observations", "not_before"},
		{"vision_observations", "expires_at"},
		{"vision_observations", "result"},
		{"twitter_api_request_gates", "account"},
		{"twitter_api_request_gates", "next_allowed_at"},
		{"video_assets", "object_reclaimed_at"},
		{"video_assets", "frame_rate"},
		{"video_asset_validations", "evidence"},
		{"video_asset_validations", "recorded_at"},
		{"video_selection_commits", "request_hash"},
		{"video_selection_commits", "snapshot_hash"},
		{"video_selection_commits", "policy"},
		{"video_selection_commits", "before_state"},
		{"video_selection_commits", "result"},
		{"video_selection_commits", "committed_at"},
	} {
		var exists bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2
			)
		`, pair[0], pair[1]).Scan(&exists); err != nil {
			return fmt.Errorf("check column %s.%s: %w", pair[0], pair[1], err)
		}
		if !exists {
			return fmt.Errorf("required column %s.%s is missing", pair[0], pair[1])
		}
	}
	for _, name := range append([]string{
		"fixture_source_refs_route_check", "fixture_source_refs_play_time_check", "football_memberships_teams_check",
		"fixtures_origin_source_check",
		"source_occurrences_evidence_check", "source_occurrences_accepted_incident_check",
		"football_teams_pkey", "football_teams_id_check", "football_players_pkey", "football_players_id_check",
		"football_competitions_pkey", "football_competitions_id_check", "football_competitions_priority_check",
		"team_source_refs_pkey", "team_source_refs_source_check", "team_source_refs_external_id_check",
		"team_source_refs_team_id_fkey", "team_source_refs_source_team_id_key",
		"player_source_refs_pkey", "player_source_refs_source_check", "player_source_refs_external_id_check",
		"player_source_refs_player_id_fkey", "player_source_refs_source_player_id_key",
		"competition_source_refs_pkey", "competition_source_refs_source_check", "competition_source_refs_external_id_check",
		"competition_source_refs_competition_id_fkey", "competition_source_refs_source_competition_id_key",
		"events_native_clock_check",
		"fixture_source_refs_pkey", "fixture_source_refs_source_check",
		"fixture_source_refs_external_id_check", "fixture_source_refs_identity_unique",
		"fixture_source_refs_fixture_id_fkey",
		"fixture_source_authorities_pkey", "fixture_source_authorities_authority_epoch_check",
		"fixture_source_authorities_fixture_id_fkey", "fixture_source_authorities_ref_fkey",
		"fixture_source_state_pkey", "fixture_source_state_fixture_id_fkey",
		"fixture_source_state_authority_fkey", "fixture_source_state_session_check",
		"fixture_source_state_versions_check", "fixture_source_state_readiness_check",
		"fixture_source_state_observation_check", "fixture_source_state_hash_check", "fixture_source_state_recovery_check",
		"fixture_source_state_terminal_check",
		"fixture_source_state_health_check", "football_source_health_pkey", "football_source_health_source_check",
		"football_source_health_generation_check", "football_source_health_policy_check",
		"football_source_health_last_assessed_at_check", "football_source_health_evidence_check",
		"source_occurrences_pkey", "source_occurrences_fixture_id_fkey",
		"source_occurrences_last_generation_check", "source_occurrences_source_unique",
		"source_occurrences_identity_unique", "source_occurrences_ref_fkey",
		"source_occurrences_play_id_check", "source_occurrences_current_check",
		"source_occurrences_current_event_fkey", "events_native_identity_unique",
		"events_source_binding_unique", "events_source_identity_check", "events_source_occurrence_fkey",
		"video_assets_hash_version_check", "provider_health_evidence_check",
		"provider_fixture_health_evidence_check", "provider_fixture_health_times_check",
		"provider_fixture_health_fixture_id_fkey", "provider_health_poll_evidence_check",
		"twitter_api_request_gates_pkey", "twitter_api_request_gates_account_check",
		"twitter_api_request_gates_next_allowed_at_check",
		"vision_observations_pkey", "vision_observations_input_key_key",
		"vision_observations_identity_check", "vision_observations_attempts_check",
		"vision_observations_times_check", "vision_observations_state_check",
		"event_search_candidates_vision_observation_id_fkey", "event_search_candidates_vision_binding_check",
	}, requiredConstraints...) {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = $1)`, name).Scan(&exists); err != nil {
			return fmt.Errorf("check constraint %s: %w", name, err)
		}
		if !exists {
			return fmt.Errorf("required constraint %s is missing", name)
		}
	}
	var sourceGuardExists bool
	if err := tx.QueryRow(ctx, `SELECT to_regprocedure('public.guard_football_source_identity()') IS NOT NULL`).Scan(&sourceGuardExists); err != nil {
		return fmt.Errorf("check football source identity guard: %w", err)
	}
	if !sourceGuardExists {
		return fmt.Errorf("required football source identity guard is missing")
	}
	for _, name := range []string{
		"trg_fixtures_origin_source",
		"trg_fixture_source_refs_feed_metadata",
		"trg_fixture_source_refs_identity", "trg_fixture_source_authorities_identity",
		"trg_source_occurrences_identity", "trg_events_source_identity",
		"trg_team_source_refs_identity", "trg_player_source_refs_identity", "trg_competition_source_refs_identity",
		"trg_candidate_vision_observation",
	} {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = $1 AND NOT tgisinternal)`, name).Scan(&exists); err != nil {
			return fmt.Errorf("check trigger %s: %w", name, err)
		}
		if !exists {
			return fmt.Errorf("required trigger %s is missing", name)
		}
	}
	for _, function := range []string{"guard_football_entity_ref()", "backfill_legacy_football_identities()", "guard_football_feed_metadata()", "release_candidate_vision_observation()"} {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT to_regprocedure('public.' || $1) IS NOT NULL`, function).Scan(&exists); err != nil {
			return fmt.Errorf("check function %s: %w", function, err)
		}
		if !exists {
			return fmt.Errorf("required function %s is missing", function)
		}
	}
	return nil
}

func requireRelation(ctx context.Context, tx pgx.Tx, name string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, name).Scan(&exists); err != nil {
		return fmt.Errorf("check relation %s: %w", name, err)
	}
	if !exists {
		return fmt.Errorf("required relation %s is missing", name)
	}
	return nil
}

func requireExtension(ctx context.Context, tx pgx.Tx, name string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_extension WHERE extname = $1)`, name).Scan(&exists); err != nil {
		return fmt.Errorf("check extension %s: %w", name, err)
	}
	if !exists {
		return fmt.Errorf("required extension %s is missing", name)
	}
	return nil
}
