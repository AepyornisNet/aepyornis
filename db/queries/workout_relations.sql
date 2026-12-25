-- name: InsertWorkoutStats :one
INSERT INTO workout_stats (
    created_at, updated_at,
    min_elevation, max_elevation, total_up, total_down,
    average_slope, min_slope, max_slope,
    average_speed, average_speed_no_pause, min_speed, max_speed,
    average_cadence, min_cadence, max_cadence,
    average_heart_rate, min_heart_rate, max_heart_rate,
    average_respiration_rate, min_respiration_rate, max_respiration_rate,
    average_power, min_power, max_power,
    average_temperature, min_temperature, max_temperature
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16,
    $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28
)
RETURNING *;

-- name: UpdateWorkoutStats :one
UPDATE workout_stats
SET
    updated_at = $2,
    min_elevation = $3, max_elevation = $4, total_up = $5, total_down = $6,
    average_slope = $7, min_slope = $8, max_slope = $9,
    average_speed = $10, average_speed_no_pause = $11, min_speed = $12, max_speed = $13,
    average_cadence = $14, min_cadence = $15, max_cadence = $16,
    average_heart_rate = $17, min_heart_rate = $18, max_heart_rate = $19,
    average_respiration_rate = $20, min_respiration_rate = $21, max_respiration_rate = $22,
    average_power = $23, min_power = $24, max_power = $25,
    average_temperature = $26, min_temperature = $27, max_temperature = $28
WHERE id = $1
RETURNING *;

-- name: GetWorkoutStatsByIDs :many
SELECT * FROM workout_stats
WHERE id = ANY($1::bigint[]);

-- name: DeleteWorkoutStatsByID :exec
DELETE FROM workout_stats
WHERE id = $1;

-- name: UpsertWorkoutGeoMeta :one
INSERT INTO workout_geo_meta (
    created_at, updated_at, address, address_string, center, workout_id
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (workout_id) DO UPDATE SET
    updated_at = EXCLUDED.updated_at,
    address = EXCLUDED.address,
    address_string = EXCLUDED.address_string,
    center = EXCLUDED.center
RETURNING *;

-- name: GetWorkoutGeoMetaByID :one
SELECT * FROM workout_geo_meta
WHERE id = $1;

-- name: GetWorkoutGeoMetaByWorkoutID :one
SELECT * FROM workout_geo_meta
WHERE workout_id = $1;

-- name: GetWorkoutGeoMetaByWorkoutIDs :many
SELECT * FROM workout_geo_meta
WHERE workout_id = ANY($1::bigint[]);

-- name: DeleteWorkoutGeoMetaByWorkoutID :exec
DELETE FROM workout_geo_meta
WHERE workout_id = $1;

-- name: UpsertWorkoutFile :one
INSERT INTO workout_files (
    created_at, updated_at, filename, content, checksum, workout_id
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (workout_id) DO UPDATE SET
    updated_at = EXCLUDED.updated_at,
    filename = EXCLUDED.filename,
    content = EXCLUDED.content,
    checksum = EXCLUDED.checksum
RETURNING *;

-- name: GetWorkoutFileByWorkoutID :one
SELECT * FROM workout_files
WHERE workout_id = $1;

-- name: GetWorkoutFilesByWorkoutIDs :many
SELECT * FROM workout_files
WHERE workout_id = ANY($1::bigint[]);

-- name: DeleteWorkoutFileByWorkoutID :exec
DELETE FROM workout_files
WHERE workout_id = $1;

-- name: DeleteWorkoutLapsByWorkoutID :exec
DELETE FROM workout_laps
WHERE workout_id = $1;

-- name: InsertWorkoutLap :exec
INSERT INTO workout_laps (
    workout_id, sort_order, stats_id, start, stop, total_distance, total_duration, pause_duration, workout_step_index, intensity
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
);

-- name: ListWorkoutLapsByWorkoutID :many
SELECT * FROM workout_laps
WHERE workout_id = $1
ORDER BY sort_order ASC;

-- name: DeleteWorkoutClimbsByWorkoutID :exec
DELETE FROM workout_climbs
WHERE workout_id = $1;

-- name: InsertWorkoutClimb :exec
INSERT INTO workout_climbs (
    workout_id, sort_order, index, type, start_idx, start, end_idx, "end",
    gain, length, avg_slope, duration, category
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
);

-- name: ListWorkoutClimbsByWorkoutID :many
SELECT * FROM workout_climbs
WHERE workout_id = $1
ORDER BY sort_order ASC;

-- name: DeleteWorkoutEventsByWorkoutID :exec
DELETE FROM workout_events
WHERE workout_id = $1;

-- name: InsertWorkoutEvent :exec
INSERT INTO workout_events (
    workout_id, sort_order, "timestamp", start_timestamp, event, event_type, event_group, payload
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
);

-- name: ListWorkoutEventsByWorkoutID :many
SELECT * FROM workout_events
WHERE workout_id = $1
ORDER BY sort_order ASC;

-- name: ListWorkoutRecordsByWorkoutID :many
SELECT
    workout_id,
    sort_order,
    "time",
    extra_metrics,
    COALESCE(ST_Y(point), 0)::double precision AS lat,
    COALESCE(ST_X(point), 0)::double precision AS lng,
    (point IS NOT NULL)::boolean AS has_point,
    elevation,
    distance,
    distance2_d,
    total_distance,
    total_distance2_d,
    duration,
    total_duration,
    slope_grade,
    pause
FROM workout_records
WHERE workout_id = $1
ORDER BY sort_order ASC;

-- name: DeleteWorkoutRecordsByWorkoutID :exec
DELETE FROM workout_records
WHERE workout_id = $1;

-- name: PurgeWorkoutRecordMetrics :exec
UPDATE workout_records
SET
    extra_metrics = COALESCE(extra_metrics, '{}'::jsonb) - sqlc.arg('keys')::text[],
    elevation = CASE WHEN sqlc.arg('clear_elevation')::boolean THEN 0 ELSE elevation END,
    slope_grade = CASE WHEN sqlc.arg('clear_elevation')::boolean THEN 0 ELSE slope_grade END
WHERE workout_id = sqlc.arg('workout_id');

-- name: GetRouteImageAttachment :one
SELECT * FROM workout_attachments
WHERE workout_id = $1 AND kind = 'route_image'
ORDER BY sort_order ASC, id ASC
LIMIT 1;

-- name: GetAttachmentByIDAndWorkoutID :one
SELECT * FROM workout_attachments
WHERE id = $1 AND workout_id = $2;

-- name: ListWorkoutAttachmentMetadataByWorkoutIDs :many
SELECT id, created_at, updated_at, workout_id, kind, filename, content_type, sort_order
FROM workout_attachments
WHERE workout_id = ANY($1::bigint[])
ORDER BY workout_id ASC, sort_order ASC, id ASC;

-- name: InsertWorkoutAttachment :one
INSERT INTO workout_attachments (
    created_at, updated_at, workout_id, kind, filename, content, checksum, content_type, sort_order
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: UpdateWorkoutAttachment :one
UPDATE workout_attachments
SET
    updated_at = $2,
    filename = $3,
    content = $4,
    checksum = $5,
    content_type = $6,
    sort_order = $7
WHERE id = $1
RETURNING *;

-- name: DeleteRouteImageAttachment :exec
DELETE FROM workout_attachments
WHERE workout_id = $1 AND kind = 'route_image';

-- name: CountWorkoutImagesByWorkoutID :one
SELECT COUNT(*) FROM workout_attachments
WHERE workout_id = $1 AND kind = 'image';

-- name: GetMaxAttachmentSortOrderByWorkoutID :one
SELECT COALESCE(MAX(sort_order), 0)::integer FROM workout_attachments
WHERE workout_id = $1;

-- name: DeleteWorkoutImageAttachmentByID :execrows
DELETE FROM workout_attachments
WHERE id = $1 AND workout_id = $2 AND kind = 'image';

-- name: DeleteWorkoutImageAttachmentsByWorkoutID :exec
DELETE FROM workout_attachments
WHERE workout_id = $1 AND kind = 'image';

-- name: DeleteIntervalRecordsByWorkoutID :exec
DELETE FROM workout_interval_records
WHERE workout_id = $1;

-- name: InsertIntervalRecord :exec
INSERT INTO workout_interval_records (
    created_at, updated_at, workout_id, label, target_distance, distance,
    duration_seconds, average, type, start_index, end_index
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
);

-- name: GetIntervalRecordsWithRank :many
SELECT
    r.*,
    ranked.rank::bigint AS rank
FROM workout_interval_records r
JOIN (
    SELECT
        wir.id,
        RANK() OVER (
            PARTITION BY wir.target_distance
            ORDER BY
                CASE WHEN sqlc.arg('record_type')::text = 'power' THEN -wir.average ELSE wir.duration_seconds END ASC,
                w.date ASC
        ) AS rank
    FROM workout_interval_records wir
    JOIN workouts w ON w.id = wir.workout_id
    WHERE w.profile_id = sqlc.arg('profile_id')
      AND w.type = sqlc.arg('workout_type')
      AND wir.type = sqlc.arg('record_type')
      AND (
          sqlc.arg('record_type')::text = 'power'
          OR COALESCE(w.sub_type, '') <> 'virtual'
      )
) ranked ON ranked.id = r.id
WHERE r.workout_id = sqlc.arg('workout_id')
ORDER BY r.target_distance ASC;

-- name: ListEquipmentByWorkoutID :many
SELECT e.*
FROM equipment e
JOIN workout_equipment we ON we.equipment_id = e.id
WHERE we.workout_id = $1
ORDER BY e.name ASC, e.id ASC;

-- name: DeleteWorkoutEquipmentByWorkoutID :exec
DELETE FROM workout_equipment
WHERE workout_id = $1;

-- name: InsertWorkoutEquipment :exec
INSERT INTO workout_equipment (workout_id, equipment_id)
VALUES ($1, $2)
ON CONFLICT (workout_id, equipment_id) DO NOTHING;
