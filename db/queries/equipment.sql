-- name: GetEquipmentByProfileAndID :one
SELECT id, created_at, updated_at, name, description, default_for, profile_id, active, notes
FROM equipment
WHERE profile_id = $1
  AND id = $2
LIMIT 1;

-- name: ListEquipmentByProfileAndIDs :many
SELECT id, created_at, updated_at, name, description, default_for, profile_id, active, notes
FROM equipment
WHERE profile_id = $1
  AND id = ANY($2::bigint[])
ORDER BY name DESC;

-- name: CountEquipmentByProfileID :one
SELECT COUNT(*)
FROM equipment
WHERE profile_id = $1;

-- name: ListEquipmentByProfileID :many
SELECT id, created_at, updated_at, name, description, default_for, profile_id, active, notes
FROM equipment
WHERE profile_id = $1
ORDER BY name DESC
LIMIT $2 OFFSET $3;

-- name: ListAllEquipmentByProfileID :many
SELECT id, created_at, updated_at, name, description, default_for, profile_id, active, notes
FROM equipment
WHERE profile_id = $1
ORDER BY name DESC;

-- name: CreateEquipment :one
INSERT INTO equipment (
    created_at, updated_at, name, description, default_for, profile_id, active, notes
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, created_at, updated_at, name, description, default_for, profile_id, active, notes;

-- name: UpdateEquipment :one
UPDATE equipment
SET updated_at = $2,
    name = $3,
    description = $4,
    default_for = $5,
    profile_id = $6,
    active = $7,
    notes = $8
WHERE id = $1
RETURNING id, created_at, updated_at, name, description, default_for, profile_id, active, notes;

-- name: DeleteEquipmentByID :exec
DELETE FROM equipment
WHERE id = $1
  AND profile_id = $2;

-- name: ListEquipmentWorkoutsSummary :many
SELECT w.id, w.date, w.type, w.total_distance, w.total_duration, w.total_repetitions
FROM workouts w
JOIN workout_equipment we ON we.workout_id = w.id
WHERE we.equipment_id = $1
ORDER BY w.date DESC;
