-- name: CreateRouteSegment :one
INSERT INTO route_segments (
    created_at, updated_at, profile_id, category, visibility, description,
    difficulty, geo_address, name, notes, address_string, filename,
    points, content, checksum, center, total_distance, min_elevation,
    max_elevation, total_up, total_down, bidirectional, circular, dirty,
    public_uuid, is_remote, remote_iri, remote_url, ap_status_id,
    subcategory, estimated_duration, tags, cover_image, cover_image_content_type
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11, $12,
    ST_GeomFromEWKT($13::text), $14, $15, $16, $17, $18,
    $19, $20, $21, $22, $23, $24,
    $25, $26, $27, $28, $29,
    $30, $31, COALESCE(sqlc.narg('tags')::text[], '{}'), $32, $33
)
RETURNING id, created_at, updated_at, profile_id, category, visibility, description,
    difficulty, geo_address, name, notes, address_string, filename,
    ST_AsEWKT(points)::text AS points_ewkt,
    content, checksum, center, total_distance, min_elevation,
    max_elevation, total_up, total_down, bidirectional, circular, dirty,
    public_uuid, is_remote, remote_iri, remote_url, ap_status_id,
    subcategory, estimated_duration, tags, cover_image_content_type;

-- name: UpdateRouteSegment :one
UPDATE route_segments
SET
    updated_at = $2,
    category = $3,
    visibility = $4,
    description = $5,
    difficulty = $6,
    geo_address = $7,
    name = $8,
    notes = $9,
    address_string = $10,
    filename = $11,
    points = ST_GeomFromEWKT($12::text),
    content = $13,
    checksum = $14,
    center = $15,
    total_distance = $16,
    min_elevation = $17,
    max_elevation = $18,
    total_up = $19,
    total_down = $20,
    bidirectional = $21,
    circular = $22,
    dirty = $23,
    is_remote = $24,
    remote_iri = $25,
    remote_url = $26,
    ap_status_id = $27,
    subcategory = $28,
    estimated_duration = $29,
    tags = $30,
    cover_image = COALESCE($31, cover_image),
    cover_image_content_type = CASE WHEN $31 IS NOT NULL THEN $32 ELSE cover_image_content_type END
WHERE id = $1
RETURNING id, created_at, updated_at, profile_id, category, visibility, description,
    difficulty, geo_address, name, notes, address_string, filename,
    ST_AsEWKT(points)::text AS points_ewkt,
    content, checksum, center, total_distance, min_elevation,
    max_elevation, total_up, total_down, bidirectional, circular, dirty,
    public_uuid, is_remote, remote_iri, remote_url, ap_status_id,
    subcategory, estimated_duration, tags, cover_image_content_type;

-- name: DeleteRouteSegment :execrows
DELETE FROM route_segments
WHERE id = $1;

-- name: GetRouteSegmentByID :one
SELECT
    id, created_at, updated_at, profile_id, category, visibility, description,
    difficulty, geo_address, name, notes, address_string, filename,
    ST_AsEWKT(points)::text AS points_ewkt,
    content, checksum, center, total_distance, min_elevation,
    max_elevation, total_up, total_down, bidirectional, circular, dirty,
    public_uuid, is_remote, remote_iri, remote_url, ap_status_id,
    subcategory, estimated_duration, tags, cover_image_content_type
FROM route_segments
WHERE id = $1;

-- name: GetRouteSegmentByPublicUUID :one
SELECT
    id, created_at, updated_at, profile_id, category, visibility, description,
    difficulty, geo_address, name, notes, address_string, filename,
    ST_AsEWKT(points)::text AS points_ewkt,
    content, checksum, center, total_distance, min_elevation,
    max_elevation, total_up, total_down, bidirectional, circular, dirty,
    public_uuid, is_remote, remote_iri, remote_url, ap_status_id,
    subcategory, estimated_duration, tags, cover_image_content_type
FROM route_segments
WHERE public_uuid = $1;

-- name: GetRouteSegmentByRemoteIRI :one
SELECT
    id, created_at, updated_at, profile_id, category, visibility, description,
    difficulty, geo_address, name, notes, address_string, filename,
    ST_AsEWKT(points)::text AS points_ewkt,
    content, checksum, center, total_distance, min_elevation,
    max_elevation, total_up, total_down, bidirectional, circular, dirty,
    public_uuid, is_remote, remote_iri, remote_url, ap_status_id,
    subcategory, estimated_duration, tags, cover_image_content_type
FROM route_segments
WHERE remote_iri = $1;

-- name: GetRouteSegmentCoverImageByID :one
SELECT cover_image, cover_image_content_type
FROM route_segments
WHERE id = $1;

-- name: SetRouteSegmentDirty :exec
UPDATE route_segments
SET dirty = $2, updated_at = $3
WHERE id = $1;

-- name: CanReadRouteSegment :one
SELECT EXISTS (
    SELECT 1 FROM route_segments rs
    WHERE rs.id = sqlc.arg('segment_id')
      AND (
          rs.profile_id = sqlc.arg('viewer_profile_id')::bigint
          OR sqlc.arg('viewer_is_admin')::boolean = true
          OR rs.visibility = 'public'
          OR (
              rs.visibility = 'followers'
              AND sqlc.arg('viewer_profile_id')::bigint > 0
              AND EXISTS (
                  SELECT 1 FROM followers f
                  WHERE f.following_profile_id = rs.profile_id
                    AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                    AND f.approved = true
              )
          )
      )
)::boolean AS can_read;

-- name: CountRouteSegments :one
SELECT COUNT(*)::bigint
FROM route_segments rs
WHERE (
      rs.profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR rs.visibility = 'public'
      OR (
          rs.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = rs.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
  AND (sqlc.narg('owner_profile_id')::bigint IS NULL OR rs.profile_id = sqlc.narg('owner_profile_id')::bigint)
  AND (sqlc.narg('category')::text IS NULL OR rs.category = sqlc.narg('category')::text)
  AND (sqlc.narg('difficulty')::text IS NULL OR rs.difficulty = sqlc.narg('difficulty')::text)
  AND (sqlc.narg('visibility')::text IS NULL OR rs.visibility = sqlc.narg('visibility')::text)
  AND (sqlc.narg('search')::text IS NULL OR rs.name ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.description, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.address_string, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.notes, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.geo_address::text, '') ILIKE '%' || sqlc.narg('search')::text || '%');

-- name: ListRouteSegments :many
SELECT
    rs.id, rs.created_at, rs.updated_at, rs.profile_id, rs.category, rs.visibility,
    rs.description, rs.difficulty, rs.geo_address, rs.name, rs.notes, rs.address_string,
    rs.filename, rs.checksum, rs.center, rs.total_distance, rs.min_elevation,
    rs.max_elevation, rs.total_up, rs.total_down, rs.bidirectional, rs.circular, rs.dirty,
    rs.public_uuid, rs.is_remote, rs.remote_iri, rs.remote_url, rs.ap_status_id,
    rs.subcategory, rs.estimated_duration, rs.tags, rs.cover_image_content_type
FROM route_segments rs
WHERE (
      rs.profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR rs.visibility = 'public'
      OR (
          rs.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = rs.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
  AND (sqlc.narg('owner_profile_id')::bigint IS NULL OR rs.profile_id = sqlc.narg('owner_profile_id')::bigint)
  AND (sqlc.narg('category')::text IS NULL OR rs.category = sqlc.narg('category')::text)
  AND (sqlc.narg('difficulty')::text IS NULL OR rs.difficulty = sqlc.narg('difficulty')::text)
  AND (sqlc.narg('visibility')::text IS NULL OR rs.visibility = sqlc.narg('visibility')::text)
  AND (sqlc.narg('search')::text IS NULL OR rs.name ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.description, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.address_string, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.notes, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.geo_address::text, '') ILIKE '%' || sqlc.narg('search')::text || '%')
ORDER BY rs.name ASC, rs.id ASC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: ListRouteSegmentsForMap :many
SELECT
    rs.id,
    rs.name,
    COALESCE(rs.category, '')::text AS category,
    COALESCE(rs.difficulty, '')::text AS difficulty,
    rs.visibility,
    COALESCE(rs.total_distance, 0)::double precision AS total_distance,
    COALESCE(rs.total_up, 0)::double precision AS total_up,
    COALESCE(rs.address_string, '')::text AS address_string,
    COALESCE(rs.bidirectional, false)::boolean AS bidirectional,
    COALESCE(rs.circular, false)::boolean AS circular,
    ST_Y(ST_Centroid(rs.points))::double precision AS center_lat,
    ST_X(ST_Centroid(rs.points))::double precision AS center_lng,
    ST_AsGeoJSON(ST_SimplifyPreserveTopology(rs.points, sqlc.arg('tolerance')::double precision))::text AS geometry_json
FROM route_segments rs
WHERE rs.points IS NOT NULL
  AND (
      rs.profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR rs.visibility = 'public'
      OR (
          rs.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = rs.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
  AND (sqlc.narg('category')::text IS NULL OR rs.category = sqlc.narg('category')::text)
  AND (sqlc.narg('difficulty')::text IS NULL OR rs.difficulty = sqlc.narg('difficulty')::text)
  AND (sqlc.narg('search')::text IS NULL OR rs.name ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.description, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.address_string, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.notes, '') ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(rs.geo_address::text, '') ILIKE '%' || sqlc.narg('search')::text || '%')
  AND (
      sqlc.narg('min_lon')::double precision IS NULL
      OR ST_Intersects(
          rs.points,
          ST_MakeEnvelope(
              sqlc.narg('min_lon')::double precision,
              sqlc.narg('min_lat')::double precision,
              sqlc.narg('max_lon')::double precision,
              sqlc.narg('max_lat')::double precision,
              4326
          )
      )
  )
ORDER BY rs.id ASC
LIMIT sqlc.arg('limit_rows');

-- name: CountMatchesBySegmentIDs :many
SELECT
    route_segment_id,
    COUNT(*)::bigint AS match_count
FROM route_segment_matches
WHERE route_segment_id = ANY($1::bigint[])
GROUP BY route_segment_id;

-- name: GetRouteSegmentStats :one
SELECT
    COUNT(*)::bigint AS total_matches,
    COUNT(DISTINCT m.workout_id)::bigint AS total_workouts,
    COUNT(DISTINCT w.profile_id)::bigint AS total_athletes,
    COALESCE(MIN(m.duration), 0)::bigint AS best_duration
FROM route_segment_matches m
JOIN workouts w ON w.id = m.workout_id
WHERE m.route_segment_id = $1;

-- name: ListRouteSegmentMatchesByWorkoutID :many
SELECT
    m.id, m.route_segment_id, m.workout_id, m.first_id, m.last_id, m.distance, m.duration,
    rs.name AS segment_name, rs.profile_id AS segment_profile_id, rs.visibility AS segment_visibility,
    rs.category AS segment_category, rs.difficulty AS segment_difficulty,
    rs.total_distance AS segment_total_distance, rs.total_up AS segment_total_up
FROM route_segment_matches m
JOIN route_segments rs ON rs.id = m.route_segment_id
WHERE m.workout_id = $1
ORDER BY m.first_id ASC, m.id ASC;

-- name: DeleteRouteSegmentMatchesBySegmentID :exec
DELETE FROM route_segment_matches
WHERE route_segment_id = $1;

-- name: DeleteRouteSegmentMatchesByWorkoutID :exec
DELETE FROM route_segment_matches
WHERE workout_id = $1;

-- name: InsertRouteSegmentMatch :one
INSERT INTO route_segment_matches (
    route_segment_id, workout_id, first_id, last_id, distance, duration
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: FindCandidateWorkoutsForRouteSegment :many
SELECT DISTINCT w.workout_id::bigint AS workout_id
FROM workout_records w
JOIN workouts wo ON wo.id = w.workout_id
JOIN route_segments rs ON rs.id = sqlc.arg('segment_id')
WHERE w.point IS NOT NULL
  AND (COALESCE(rs.category, '') = '' OR wo.type = rs.category)
  AND w.point && ST_Expand(ST_SetSRID(rs.points, 4326), sqlc.arg('bbox_expansion')::double precision)
ORDER BY w.workout_id ASC;

-- name: FindCandidateSegmentsForWorkout :many
SELECT DISTINCT rs.id::bigint AS segment_id
FROM route_segments rs
JOIN workouts wo ON wo.id = sqlc.arg('workout_id')
JOIN workout_records w ON w.workout_id = wo.id
WHERE w.point IS NOT NULL
  AND rs.points IS NOT NULL
  AND (COALESCE(rs.category, '') = '' OR wo.type = rs.category)
  AND w.point && ST_Expand(ST_SetSRID(rs.points, 4326), sqlc.arg('bbox_expansion')::double precision)
ORDER BY rs.id ASC;

-- name: MatchRouteSegmentBatched :many
WITH route AS (
    SELECT
        id,
        ST_Transform(ST_SetSRID(points, 4326), 3857) AS geom,
        ST_StartPoint(ST_SetSRID(points, 4326)) AS start_geom,
        ST_EndPoint(ST_SetSRID(points, 4326)) AS end_geom,
        ST_Length(points::geography) AS length_m,
        COALESCE(circular, false) AS is_circular,
        COALESCE(bidirectional, false) AS is_bidirectional
    FROM route_segments rs_r
    WHERE rs_r.id = sqlc.arg('segment_id')
),
local_points AS (
    SELECT
        w.workout_id, w.sort_order, w.time, w.point
    FROM workout_records w
    JOIN workouts wo ON wo.id = w.workout_id
    JOIN route_segments rs ON rs.id = sqlc.arg('segment_id')
    WHERE w.workout_id = ANY(sqlc.arg('workout_ids')::bigint[])
      AND (COALESCE(rs.category, '') = '' OR wo.type = rs.category)
      AND w.point IS NOT NULL
      AND w.point && ST_Expand(ST_SetSRID(rs.points, 4326), sqlc.arg('bbox_expansion')::double precision)
),
tagged_zones AS (
    SELECT
        p.workout_id, p.sort_order, p.time, p.point,
        CASE
            WHEN ST_DWithin(p.point::geography, r.start_geom::geography, sqlc.arg('zone_buffer_m')::double precision) THEN 1
            WHEN NOT r.is_circular AND ST_DWithin(p.point::geography, r.end_geom::geography, sqlc.arg('zone_buffer_m')::double precision) THEN 2
            ELSE 0
        END AS zone_id,
        r.is_circular,
        r.is_bidirectional
    FROM local_points p CROSS JOIN route r
),
zone_steps AS (
    SELECT
        *,
        CASE WHEN LAG(zone_id) OVER (PARTITION BY workout_id ORDER BY sort_order) = zone_id THEN 0 ELSE 1 END AS is_step
    FROM tagged_zones
),
zone_clusters AS (
    SELECT
        *,
        SUM(is_step) OVER (PARTITION BY workout_id ORDER BY sort_order) AS cluster_id
    FROM zone_steps
),
cluster_summary AS (
    SELECT
        workout_id,
        cluster_id,
        zone_id,
        MIN(sort_order) AS first_sort,
        MAX(sort_order) AS last_sort,
        is_circular,
        is_bidirectional
    FROM zone_clusters
    GROUP BY workout_id, cluster_id, zone_id, is_circular, is_bidirectional
),
cluster_pairs AS (
    SELECT
        c.workout_id,
        c.first_sort AS start_sort,
        LEAD(c.first_sort, 2) OVER (PARTITION BY c.workout_id ORDER BY c.cluster_id) AS end_sort,
        c.zone_id AS start_zone,
        LEAD(c.zone_id, 1) OVER (PARTITION BY c.workout_id ORDER BY c.cluster_id) AS mid_zone,
        LEAD(c.zone_id, 2) OVER (PARTITION BY c.workout_id ORDER BY c.cluster_id) AS end_zone,
        c.is_circular,
        c.is_bidirectional
    FROM cluster_summary c
),
candidate_efforts AS (
    SELECT
        workout_id,
        start_sort,
        end_sort
    FROM cluster_pairs
    WHERE mid_zone = 0
      AND end_sort IS NOT NULL
      AND end_sort > start_sort + sqlc.arg('min_point_interval')::bigint
      AND (
          (is_circular AND start_zone = 1 AND end_zone = 1)
          OR
          (NOT is_circular AND NOT is_bidirectional AND start_zone = 1 AND end_zone = 2)
          OR
          (NOT is_circular AND is_bidirectional AND (
              (start_zone = 1 AND end_zone = 2) OR
              (start_zone = 2 AND end_zone = 1)
          ))
      )
),
effort_tracks AS (
    SELECT
        ce.workout_id,
        ce.start_sort,
        ce.end_sort,
        MIN(lp.time) AS start_time,
        MAX(lp.time) AS end_time,
        ST_MakeLine(ST_Transform(ST_SetSRID(lp.point, 4326), 3857) ORDER BY lp.sort_order) AS track_geom,
        ST_Length(ST_MakeLine(lp.point ORDER BY lp.sort_order)::geography) AS track_length
    FROM candidate_efforts ce
    JOIN local_points lp
      ON lp.workout_id = ce.workout_id
     AND lp.sort_order BETWEEN ce.start_sort AND ce.end_sort
    GROUP BY ce.workout_id, ce.start_sort, ce.end_sort
)
SELECT
    e.workout_id::bigint AS workout_id,
    e.start_sort::bigint AS start_sort,
    e.end_sort::bigint AS end_sort,
    e.start_time,
    e.end_time,
    e.track_length::double precision AS track_length
FROM effort_tracks e
CROSS JOIN route r
WHERE e.track_length >= (r.length_m * sqlc.arg('min_length_fraction')::double precision)
  AND ST_HausdorffDistance(e.track_geom, r.geom) < sqlc.arg('max_hausdorff_m')::double precision
ORDER BY e.workout_id, e.start_time;

-- name: CountMatchesBySegmentIDsVisible :many
SELECT
    m.route_segment_id::bigint AS route_segment_id,
    COUNT(*)::bigint AS match_count
FROM route_segment_matches m
JOIN workouts w ON w.id = m.workout_id
WHERE m.route_segment_id = ANY(sqlc.arg('segment_ids')::bigint[])
  AND (
      w.profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR w.visibility = 'public'
      OR (
          w.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = w.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
GROUP BY m.route_segment_id;

-- name: CountRouteSegmentMatchesVisible :one
SELECT COUNT(*)::bigint
FROM route_segment_matches m
JOIN workouts w ON w.id = m.workout_id
WHERE m.route_segment_id = sqlc.arg('segment_id')
  AND (
      w.profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR w.visibility = 'public'
      OR (
          w.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = w.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  );

-- name: ListRouteSegmentMatchesVisible :many
SELECT
    m.id, m.route_segment_id, m.workout_id, m.first_id, m.last_id, m.distance, m.duration,
    w.date AS workout_date, w.name AS workout_name, w.type AS workout_type,
    w.profile_id AS workout_profile_id, w.visibility AS workout_visibility
FROM route_segment_matches m
JOIN workouts w ON w.id = m.workout_id
WHERE m.route_segment_id = sqlc.arg('segment_id')
  AND (
      w.profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR w.visibility = 'public'
      OR (
          w.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = w.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
ORDER BY
    CASE WHEN sqlc.arg('sort_by')::text IN ('newest', 'recent') THEN w.date END DESC,
    CASE WHEN sqlc.arg('sort_by')::text = 'oldest' THEN w.date END ASC,
    m.duration ASC,
    w.date DESC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: GetRouteSegmentStatsVisible :one
SELECT
    COUNT(*)::bigint AS total_efforts,
    COUNT(DISTINCT w.profile_id)::bigint AS unique_athletes,
    COALESCE(AVG(m.duration), 0)::double precision AS avg_duration,
    COALESCE(AVG(m.distance), 0)::double precision AS avg_distance
FROM route_segment_matches m
JOIN workouts w ON w.id = m.workout_id
WHERE m.route_segment_id = sqlc.arg('segment_id')
  AND (
      w.profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR w.visibility = 'public'
      OR (
          w.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = w.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  );

-- name: GetRouteSegmentStatusBySegmentID :one
SELECT * FROM ap_statuses
WHERE route_segment_id = $1 AND status_type = 'route_segment'
LIMIT 1;

-- name: HasLikedRouteSegment :one
SELECT EXISTS (
    SELECT 1 FROM ap_status_likes l
    JOIN ap_statuses s ON s.id = l.status_id
    WHERE s.route_segment_id = $1 AND l.profile_id = $2
)::boolean;

-- name: CountRouteSegmentLikes :one
SELECT COUNT(*)::bigint
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
WHERE s.route_segment_id = $1;

-- name: ListRouteSegmentLikes :many
SELECT l.*
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
WHERE s.route_segment_id = $1
ORDER BY l.created_at DESC, l.id DESC;
