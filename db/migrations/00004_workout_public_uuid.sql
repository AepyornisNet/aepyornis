-- +goose Up
ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS public_uuid uuid NOT NULL DEFAULT gen_random_uuid();

CREATE UNIQUE INDEX IF NOT EXISTS idx_workouts_public_uuid ON workouts (public_uuid);

-- +goose Down
DROP INDEX IF EXISTS idx_workouts_public_uuid;
ALTER TABLE workouts
    DROP COLUMN IF EXISTS public_uuid;
