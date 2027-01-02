-- +goose Up
CREATE TABLE IF NOT EXISTS tours (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone NOT NULL DEFAULT NOW(),
    updated_at timestamp with time zone NOT NULL DEFAULT NOW(),
    profile_id bigint NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    name text NOT NULL,
    description text,
    visibility text NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_tours_profile_id ON tours (profile_id);
CREATE INDEX IF NOT EXISTS idx_tours_visibility ON tours (visibility);

CREATE TABLE IF NOT EXISTS tour_workouts (
    tour_id bigint NOT NULL REFERENCES tours(id) ON DELETE CASCADE,
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    created_at timestamp with time zone NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tour_id, workout_id)
);

CREATE INDEX IF NOT EXISTS idx_tour_workouts_workout_id ON tour_workouts (workout_id);

-- +goose Down
DROP INDEX IF EXISTS idx_tour_workouts_workout_id;
DROP TABLE IF EXISTS tour_workouts;
DROP INDEX IF EXISTS idx_tours_visibility;
DROP INDEX IF EXISTS idx_tours_profile_id;
DROP TABLE IF EXISTS tours;