-- +goose Up
ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS planned_workout jsonb;

ALTER TABLE workout_laps
    ADD COLUMN IF NOT EXISTS workout_step_index smallint,
    ADD COLUMN IF NOT EXISTS intensity text;

-- +goose Down
ALTER TABLE workout_laps
    DROP COLUMN IF EXISTS intensity,
    DROP COLUMN IF EXISTS workout_step_index;

ALTER TABLE workouts
    DROP COLUMN IF EXISTS planned_workout;
