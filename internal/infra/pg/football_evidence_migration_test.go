// Native evidence migration tests preserve source/event/media identity while upgrading the durable schema prefix.
package pg_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// TestMigrateNativeIncidentEvidencePreservesHistory upgrades a real missing
// suffix without inventing accepted facts, confirmation time, or write permission.
func TestMigrateNativeIncidentEvidencePreservesHistory(t *testing.T) {
	ctx, pool, repo, fence, command := nativeEventSetup(t)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	created, err := repo.CreateSourceEvent(ctx, fence, command)
	require.NoError(t, err)
	require.True(t, created.Created)
	unaccepted, err := repo.EnsureSourceOccurrence(ctx, fence, "unaccepted-goal")
	require.NoError(t, err)

	assetID := uuid.New()
	const objectKey = "test/native-evidence-migration.mp4"
	const shareID = "s_native_evidence_migration"
	_, err = pool.Exec(ctx, `INSERT INTO video_assets
		(id,event_id,fixture_id,s3_bucket,s3_key,md5,frame_hashes,width,height,duration_ms,file_size_bytes)
		VALUES($1,$2,$3,'test',$4,$5,$6,1920,1080,45000,15000000)`,
		assetID, command.EventID, fence.Authority.FixtureID, objectKey,
		uuidMD5(assetID), []byte{0xab, 0xcd, 0, 0, 0, 0, 0, 0})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO video_shares(id,asset_id,event_id,timestamp_verified,rank)
		VALUES($1,$2,$3,false,1)`, shareID, assetID, command.EventID)
	require.NoError(t, err)
	var occurrenceBefore, stateBefore string
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(o)-'evidence'-'accepted_incident')::text
		FROM source_occurrences o WHERE id=$1`, command.OccurrenceID).Scan(&occurrenceBefore))
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(s)-'destructive_allowed')::text
		FROM fixture_source_state s WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&stateBefore))

	// Only this disposable database is rewound. Earlier migration receipts and
	// the existing native generation/current pointer stay in the durable prefix.
	_, err = pool.Exec(ctx, `
		ALTER TABLE source_occurrences DROP CONSTRAINT source_occurrences_evidence_check;
		ALTER TABLE source_occurrences DROP CONSTRAINT source_occurrences_accepted_incident_check;
		ALTER TABLE source_occurrences DROP COLUMN evidence;
		ALTER TABLE source_occurrences DROP COLUMN accepted_incident;
		ALTER TABLE fixture_source_state DROP COLUMN destructive_allowed;
		DELETE FROM schema_migrations WHERE version>='20261115_01_add_native_incident_evidence';
	`)
	require.NoError(t, err)
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS), "startup must reject an unapplied suffix")
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))

	var nullableColumns int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema='public' AND table_name='source_occurrences'
		AND column_name IN ('evidence','accepted_incident') AND is_nullable='YES' AND data_type='jsonb'`).Scan(&nullableColumns))
	require.Equal(t, 2, nullableColumns)
	var missingFacts, destructiveAllowed bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT evidence IS NULL AND accepted_incident IS NULL
		FROM source_occurrences WHERE id=$1`, command.OccurrenceID).Scan(&missingFacts))
	require.True(t, missingFacts, "an upgrade cannot reconstruct historical evidence or accepted source facts")
	require.NoError(t, pool.QueryRow(ctx, `SELECT destructive_allowed FROM fixture_source_state
		WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&destructiveAllowed))
	require.False(t, destructiveAllowed, "an existing reader must start without destructive permission")
	var policyDefaultFalse bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT attnotnull AND pg_get_expr(d.adbin,d.adrelid)='false'
		FROM pg_attribute a JOIN pg_attrdef d ON d.adrelid=a.attrelid AND d.adnum=a.attnum
		WHERE a.attrelid='fixture_source_state'::regclass AND a.attname='destructive_allowed'`).Scan(&policyDefaultFalse))
	require.True(t, policyDefaultFalse, "new reader state must also default to false")
	var occurrenceAfter, stateAfter string
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(o)-'evidence'-'accepted_incident')::text
		FROM source_occurrences o WHERE id=$1`, command.OccurrenceID).Scan(&occurrenceAfter))
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(s)-'destructive_allowed')::text
		FROM fixture_source_state s WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&stateAfter))
	require.JSONEq(t, occurrenceBefore, occurrenceAfter, "current event, generation and source play must survive")
	require.JSONEq(t, stateBefore, stateAfter, "reader authority, cursors, lease and normalized observation must survive")
	retained, err := pg.NewEventRepo(pool).Get(ctx, command.EventID)
	require.NoError(t, err)
	require.Equal(t, created.Event.Native, retained.Native)
	var retainedObject, retainedShare bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM video_assets
		WHERE id=$1 AND event_id=$2 AND fixture_id=$3 AND s3_key=$4)`,
		assetID, command.EventID, fence.Authority.FixtureID, objectKey).Scan(&retainedObject))
	require.True(t, retainedObject)
	require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM video_shares
		WHERE id=$1 AND asset_id=$2 AND event_id=$3)`, shareID, assetID, command.EventID).Scan(&retainedShare))
	require.True(t, retainedShare)

	// Database guards check the bounded/versioned envelope; the domain decoder
	// separately validates the incident/evidence contents inside that envelope.
	for _, field := range []struct {
		column string
		body   string
	}{
		{column: "evidence", body: "evidence"},
		{column: "accepted_incident", body: "incident"},
	} {
		t.Run(field.column, func(t *testing.T) {
			for _, tc := range []struct {
				name string
				json string
			}{
				{name: "array", json: `[]`},
				{name: "scalar", json: `1`},
				{name: "json_null", json: `null`},
				{name: "missing_version", json: `{"` + field.body + `":{}}`},
				{name: "wrong_version", json: `{"version":2,"` + field.body + `":{}}`},
				{name: "missing_body", json: `{"version":1}`},
				{name: "null_body", json: `{"version":1,"` + field.body + `":null}`},
				{name: "array_body", json: `{"version":1,"` + field.body + `":[]}`},
				{name: "oversized", json: `{"version":1,"` + field.body + `":{"padding":"` + strings.Repeat("x", 16384) + `"}}`},
			} {
				t.Run(tc.name, func(t *testing.T) {
					_, err := pool.Exec(ctx, `UPDATE source_occurrences SET `+field.column+`=$2::jsonb WHERE id=$1`, command.OccurrenceID, tc.json)
					var constraint *pgconn.PgError
					require.ErrorAs(t, err, &constraint)
					require.Equal(t, "23514", constraint.Code)
					require.Equal(t, "source_occurrences_"+field.column+"_check", constraint.ConstraintName)
				})
			}
			_, err := pool.Exec(ctx, `UPDATE source_occurrences SET `+field.column+`=$2::jsonb WHERE id=$1`,
				command.OccurrenceID, `{"version":1,"`+field.body+`":{}}`)
			require.NoError(t, err, "a bounded versioned object satisfies the envelope constraint")
		})
	}
	_, err = pool.Exec(ctx, `UPDATE source_occurrences SET accepted_incident='{"version":1,"incident":{}}'::jsonb
		WHERE id=$1`, unaccepted.ID)
	var constraint *pgconn.PgError
	require.ErrorAs(t, err, &constraint)
	require.Equal(t, "23514", constraint.Code)
	require.Equal(t, "source_occurrences_accepted_incident_check", constraint.ConstraintName)
	_, err = pool.Exec(ctx, `UPDATE source_occurrences SET evidence=NULL,accepted_incident=NULL WHERE id=$1`, command.OccurrenceID)
	require.NoError(t, err, "SQL NULL remains valid after a generation exists")
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
}
