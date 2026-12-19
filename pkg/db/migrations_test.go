package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsouza/slognil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/peterldowns/pgtestdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type noopMigrator struct{}

func (noopMigrator) Hash() (string, error) {
	return "aepyornis-empty-db-v1", nil
}

func (noopMigrator) Migrate(_ context.Context, _ *sql.DB, _ pgtestdb.Config) error {
	return nil
}

func TestMigrations_FreshDatabase(t *testing.T) {
	pool := TestPool(t)
	ctx := t.Context()

	expectedTables := []string{
		"configs", "users", "profiles", "user_identities",
		"oauth_clients", "oauth_authorization_codes", "auth_sessions", "federated_provider_apps",
		"equipment", "measurements", "notifications", "user_notification_settings",
		"user_webpush_subscriptions", "hammerhead_connections", "workout_stats", "workouts",
		"workout_equipment", "workout_files", "workout_geo_meta", "workout_interval_records",
		"workout_laps", "workout_climbs", "workout_records", "workout_events",
		"workout_attachments", "route_segments", "route_segment_matches", "followers",
		"ap_outbox_workout", "ap_statuses", "ap_outbox_delivery", "ap_status_likes",
		"gue_jobs", "sessions", "goose_db_version",
	}

	for _, table := range expectedTables {
		var exists bool
		err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)
		`, table).Scan(&exists)
		require.NoError(t, err)
		assert.True(t, exists, "expected table %s to exist", table)
	}

	for _, legacyTable := range []string{"o_auth_clients", "o_auth_authorization_codes", "schema_migrations"} {
		var exists bool
		err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = 'public' AND table_name = $1
			)
		`, legacyTable).Scan(&exists)
		require.NoError(t, err)
		assert.False(t, exists, "did not expect legacy table %s on fresh DB", legacyTable)
	}

	jsonbColumns := [][2]string{
		{"users", "preferred_units"},
		{"users", "default_metric_preferences"},
		{"equipment", "default_for"},
		{"workouts", "extra_metrics"},
		{"workouts", "metric_preferences"},
		{"workout_geo_meta", "address"},
		{"workout_geo_meta", "center"},
		{"workout_climbs", "start"},
		{"workout_climbs", "end"},
		{"route_segments", "geo_address"},
		{"route_segments", "center"},
		{"user_notification_settings", "method_settings"},
		{"ap_statuses", "activity"},
		{"ap_statuses", "payload"},
		{"ap_statuses", "to"},
		{"ap_statuses", "cc"},
		{"ap_statuses", "bcc"},
	}

	for _, col := range jsonbColumns {
		var dataType string
		err := pool.QueryRow(ctx, `
			SELECT data_type FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2
		`, col[0], col[1]).Scan(&dataType)
		require.NoError(t, err, "column %s.%s", col[0], col[1])
		assert.Equal(t, "jsonb", dataType, "expected %s.%s to be jsonb", col[0], col[1])
	}

	floatColumns := [][2]string{
		{"measurements", "weight"},
		{"workouts", "total_distance"},
		{"workouts", "total_distance2_d"},
		{"workout_stats", "average_speed"},
		{"workout_records", "elevation"},
		{"route_segments", "total_distance"},
		{"route_segment_matches", "distance"},
	}

	for _, col := range floatColumns {
		var dataType string
		err := pool.QueryRow(ctx, `
			SELECT data_type FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = $1 AND column_name = $2
		`, col[0], col[1]).Scan(&dataType)
		require.NoError(t, err, "column %s.%s", col[0], col[1])
		assert.Equal(t, "double precision", dataType, "expected %s.%s to be double precision", col[0], col[1])
	}

	var duplicateIndexExists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'idx_route_segments_points_gist'
		)
	`).Scan(&duplicateIndexExists)
	require.NoError(t, err)
	assert.False(t, duplicateIndexExists)

	var primarySpatialIndexExists bool
	err = pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'idx_route_segments_points'
		)
	`).Scan(&primarySpatialIndexExists)
	require.NoError(t, err)
	assert.True(t, primarySpatialIndexExists)
}

func TestMigrations_UpgradeFromLegacyGORM(t *testing.T) {
	ctx := t.Context()
	dbConf := pgtestdb.Custom(t, TestPGConfig(), noopMigrator{})

	pool, err := pgxpool.New(ctx, dbConf.URL())
	require.NoError(t, err)
	defer pool.Close()

	legacySQLPath := filepath.Join("..", "..", "db", "testdata", "legacy_gorm_schema.sql")
	legacySQL, err := os.ReadFile(legacySQLPath)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, string(legacySQL))
	require.NoError(t, err)

	seedLegacyData(t, ctx, pool)

	require.NoError(t, RunMigrations(ctx, pool, slognil.NewLogger()))
	// Running migrations a second time must be an idempotent no-op.
	require.NoError(t, RunMigrations(ctx, pool, slognil.NewLogger()))

	assertLegacyUpgradeResult(t, ctx, pool)
}

func seedLegacyData(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	now := time.Now().UTC().Truncate(time.Second)

	_, err := pool.Exec(ctx, `
		INSERT INTO schema_migrations (version, description, applied_at)
		VALUES (202612061230, 'legacy migration', $1)
	`, now)
	require.NoError(t, err)

	var userID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO users (created_at, updated_at, preferred_units, email, salt, active, admin)
		VALUES ($1, $1, '{"distance":"km","speed":"km/h"}', 'legacy@example.com', 'salt1234', true, true)
		RETURNING id
	`, now).Scan(&userID)
	require.NoError(t, err)

	var profileID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO profiles (created_at, updated_at, user_id, local, username, display_name)
		VALUES ($1, $1, $2, true, 'legacyuser', 'Legacy User')
		RETURNING id
	`, now, userID).Scan(&profileID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO o_auth_clients (created_at, updated_at, client_id, client_name, redirect_uris, scopes, is_public)
		VALUES ($1, $1, 'client-1', 'Mobile App', '["app://cb"]'::jsonb, 'read write', true)
	`, now)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO o_auth_authorization_codes (created_at, updated_at, code_hash, client_id, user_id, redirect_uri, scope, code_challenge, code_challenge_method, expires_at)
		VALUES ($1, $1, 'codehash-1', 'client-1', $2, 'app://cb', 'read', 'challenge', 'S256', $3)
	`, now, userID, now.Add(time.Hour))
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO equipment (created_at, updated_at, name, default_for, profile_id, active)
		VALUES ($1, $1, 'Trail Shoes', '["running"]', $2, true)
	`, now, profileID)
	require.NoError(t, err)

	var workoutID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO workouts (created_at, updated_at, profile_id, date, name, type, total_distance, total_distance2_d, extra_metrics)
		VALUES ($1, $1, $2, $1, 'Morning Run', 'running', 10000.5, 9980.25, '["heart-rate","cadence"]')
		RETURNING id
	`, now, profileID).Scan(&workoutID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO workout_geo_meta (created_at, updated_at, address, address_string, center, workout_id)
		VALUES ($1, $1, '', 'Vienna', '{"lat":48.2,"lng":16.37}', $2)
	`, now, workoutID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO workout_climbs (workout_id, sort_order, index, type, start_idx, start, end_idx, "end", gain, length, avg_slope)
		VALUES ($1, 0, 0, 'climb', 0, '{"elevation":100}', 10, '{"elevation":150}', 50.25, 500.0, 10.05)
	`, workoutID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO route_segments (created_at, updated_at, profile_id, name, visibility, geo_address, center, points, checksum, total_distance)
		VALUES ($1, $1, $2, 'Hill Climb', 'public', '{"city":"Vienna"}', '{"lat":48.2,"lng":16.37}', ST_GeomFromEWKT('SRID=4326;LINESTRING(16.37 48.20, 16.38 48.21)'), '\xdeadbeef', 1200.75)
	`, now, profileID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO user_notification_settings (created_at, updated_at, user_id, method, method_settings, follow_request, workout_like, workout_reply)
		VALUES
			($1, $1, $2, 'webpush', convert_to('{"enabled":true}', 'UTF8'), $3, $3, $3),
			($1, $1, $2, 'webpush', convert_to('{"enabled":false}', 'UTF8'), $3, false, $3)
	`, now, userID, true)
	require.NoError(t, err)

	// Orphaned and duplicate rows that 00002_schema_cleanup.sql must clean up.
	_, err = pool.Exec(ctx, `
		INSERT INTO user_webpush_subscriptions (user_id, endpoint, p256dh, auth, created_at, updated_at)
		VALUES
			(999999, 'https://orphan.example/sub', 'k', 'a', $1, $1),
			($2, 'https://push.example/1', 'k1', 'a1', $1, $1),
			($2, 'https://push.example/1', 'k2', 'a2', $1, $1)
	`, now, userID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO workout_interval_records (created_at, updated_at, workout_id, label, target_distance, distance, duration_seconds, average, type)
		VALUES
			($1, $1, NULL, 'orphan', 1000, 1000, 200, 5.0, 'speed'),
			($1, $1, 999999, 'orphan2', 1000, 1000, 200, 5.0, 'speed'),
			($1, $1, $2, '1km', 1000, 1000, 240, 4.16, 'speed')
	`, now, workoutID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO ap_statuses (created_at, updated_at, public_uuid, profile_id, status_type, origin, activity_id, object_id, activity)
		VALUES ($1, $1, $2, $3, 'workout', 'local', 'https://ex.test/act/1', 'https://ex.test/obj/1', '{"type":"Create"}'::jsonb)
	`, now, uuid.New(), profileID)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO sessions (token, data, expiry)
		VALUES ('expired-or-null', NULL, NULL), ('valid-tok', '\x0102', $1)
	`, now.Add(time.Hour))
	require.NoError(t, err)
}

func assertLegacyUpgradeResult(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	var legacyVersion int64
	err := pool.QueryRow(ctx, `SELECT version FROM schema_migrations LIMIT 1`).Scan(&legacyVersion)
	require.NoError(t, err)
	assert.Equal(t, int64(202612061230), legacyVersion)

	var gooseCount int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM goose_db_version WHERE is_applied = true AND version_id > 0`).Scan(&gooseCount)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, gooseCount, 2)

	var clientName string
	err = pool.QueryRow(ctx, `SELECT client_name FROM oauth_clients WHERE client_id = 'client-1'`).Scan(&clientName)
	require.NoError(t, err)
	assert.Equal(t, "Mobile App", clientName)

	var authCodeCount int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM oauth_authorization_codes WHERE code_hash = 'codehash-1'`).Scan(&authCodeCount)
	require.NoError(t, err)
	assert.Equal(t, 1, authCodeCount)

	var unitsRaw json.RawMessage
	err = pool.QueryRow(ctx, `SELECT preferred_units FROM users WHERE email = 'legacy@example.com'`).Scan(&unitsRaw)
	require.NoError(t, err)
	var units map[string]string
	require.NoError(t, json.Unmarshal(unitsRaw, &units))
	assert.Equal(t, "km", units["distance"])

	var methodSettingsRaw json.RawMessage
	var workoutLike bool
	err = pool.QueryRow(ctx, `SELECT method_settings, workout_like FROM user_notification_settings WHERE method = 'webpush'`).Scan(&methodSettingsRaw, &workoutLike)
	require.NoError(t, err)
	assert.False(t, workoutLike, "deduplication should keep the latest row")
	assert.JSONEq(t, `{"enabled":false}`, string(methodSettingsRaw))

	var webpushCount int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM user_webpush_subscriptions`).Scan(&webpushCount)
	require.NoError(t, err)
	assert.Equal(t, 1, webpushCount, "orphans and duplicates should be cleaned up")

	var intervalCount int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM workout_interval_records`).Scan(&intervalCount)
	require.NoError(t, err)
	assert.Equal(t, 1, intervalCount, "orphaned interval records should be deleted")

	var sessionCount int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&sessionCount)
	require.NoError(t, err)
	assert.Equal(t, 1, sessionCount)

	var totalDist float64
	var extraMetricsRaw json.RawMessage
	err = pool.QueryRow(ctx, `SELECT total_distance, extra_metrics FROM workouts WHERE name = 'Morning Run'`).Scan(&totalDist, &extraMetricsRaw)
	require.NoError(t, err)
	assert.InDelta(t, 10000.5, totalDist, 0.001)
	assert.JSONEq(t, `["heart-rate","cadence"]`, string(extraMetricsRaw))

	var geoAddressRaw json.RawMessage
	err = pool.QueryRow(ctx, `SELECT address FROM workout_geo_meta WHERE address_string = 'Vienna'`).Scan(&geoAddressRaw)
	require.NoError(t, err)
	assert.Nil(t, geoAddressRaw, "empty string address should convert to SQL NULL")

	var duplicateIndexExists bool
	err = pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'idx_route_segments_points_gist'
		)
	`).Scan(&duplicateIndexExists)
	require.NoError(t, err)
	assert.False(t, duplicateIndexExists)
}

func TestMigrations_00003ActivityPubReworkSchema(t *testing.T) {
	pool := TestPool(t)
	ctx := context.Background()

	var versionCount int
	err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM goose_db_version WHERE is_applied = true AND version_id = 3`).Scan(&versionCount)
	require.NoError(t, err)
	assert.Equal(t, 1, versionCount)

	for _, tbl := range []string{"ap_domain_blocks", "ap_user_blocks", "ap_inbox_events"} {
		var exists bool
		err = pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, "public."+tbl).Scan(&exists)
		require.NoError(t, err)
		assert.True(t, exists, "table %s should exist", tbl)
	}

	// Verify backfill behavior on legacy-shaped rows: followers.state, ap_statuses.workout_id,
	// ap_outbox_delivery.target_inbox_url, and route_segments.public_uuid.
	var uid int64
	err = pool.QueryRow(ctx, `
		INSERT INTO users (created_at, updated_at, email, salt)
		VALUES (NOW(), NOW(), 'mig3@example.com', 'salt1234')
		RETURNING id
	`).Scan(&uid)
	require.NoError(t, err)

	var localProfID, remoteProfID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO profiles (created_at, updated_at, user_id, local, username, display_name)
		VALUES (NOW(), NOW(), $1, true, 'mig3user', 'Mig3')
		RETURNING id
	`, uid).Scan(&localProfID)
	require.NoError(t, err)

	err = pool.QueryRow(ctx, `
		INSERT INTO profiles (created_at, updated_at, local, username, domain, display_name, url, inbox_url, shared_inbox_url)
		VALUES (NOW(), NOW(), false, 'remote', 'fed.example', 'Remote', 'https://fed.example/users/remote', 'https://fed.example/users/remote/inbox', 'https://fed.example/inbox')
		RETURNING id
	`).Scan(&remoteProfID)
	require.NoError(t, err)

	var state string
	err = pool.QueryRow(ctx, `
		INSERT INTO followers (created_at, updated_at, profile_id, following_profile_id, approved, approved_at)
		VALUES (NOW(), NOW(), $1, $2, true, NOW())
		RETURNING state
	`, remoteProfID, localProfID).Scan(&state)
	require.NoError(t, err)
	assert.Equal(t, "pending", state) // default on direct insert unless set

	var wid int64
	err = pool.QueryRow(ctx, `
		INSERT INTO workouts (created_at, updated_at, profile_id, date, name)
		VALUES (NOW(), NOW(), $1, NOW(), 'Mig3 Run')
		RETURNING id
	`, localProfID).Scan(&wid)
	require.NoError(t, err)

	var segUUID string
	err = pool.QueryRow(ctx, `
		INSERT INTO route_segments (created_at, updated_at, profile_id, name, checksum)
		VALUES (NOW(), NOW(), $1, 'Mig3 Seg', decode('deadbeef', 'hex'))
		RETURNING public_uuid::text
	`, localProfID).Scan(&segUUID)
	require.NoError(t, err)
	assert.NotEmpty(t, segUUID)
}
