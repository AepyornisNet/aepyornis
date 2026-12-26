-- +goose Up
CREATE TABLE IF NOT EXISTS workout_tracks (
    workout_id bigint PRIMARY KEY REFERENCES workouts(id) ON DELETE CASCADE,
    track geometry(LineString, 4326) NOT NULL,
    updated_at timestamp with time zone NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_workout_tracks_track ON workout_tracks USING gist (track);

INSERT INTO workout_tracks (workout_id, track, updated_at)
SELECT
    wr.workout_id,
    ST_SimplifyPreserveTopology(
        ST_MakeLine(wr.point ORDER BY wr.sort_order),
        0.00005
    ) AS track,
    NOW()
FROM workout_records wr
WHERE wr.point IS NOT NULL
GROUP BY wr.workout_id
HAVING COUNT(*) >= 2
ON CONFLICT (workout_id) DO UPDATE SET
    track = EXCLUDED.track,
    updated_at = EXCLUDED.updated_at;

-- +goose Down
DROP INDEX IF EXISTS idx_workout_tracks_track;
DROP TABLE IF EXISTS workout_tracks;
