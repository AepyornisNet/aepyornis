package model

import (
	"slices"
	"time"
)

type Equipment struct {
	Model

	Name        string        `json:"name" form:"name"`                                                         // The name of the gear
	Description string        `json:"description" form:"description"`                                           // More information about the equipment
	DefaultFor  []WorkoutType `gorm:"serializer:json;column:default_for" form:"default_for" json:"default_for"` // Which workout types to add this equipment by default

	Workouts []Workout `gorm:"many2many:workout_equipment" json:"workouts"`

	Profile   Profile `json:"profile"`
	ProfileID uint64  `json:"profileID"` // The ID of the profile who owns the equipment

	Active bool   `json:"active" form:"active"` // Whether this equipment is active
	Notes  string `json:"notes" form:"notes"`   // The notes associated with the equipment, in markdown
}

func (e *Equipment) ValidFor(wt *WorkoutType) bool {
	return slices.Contains(e.DefaultFor, *wt)
}

func (e *Equipment) GetTotals() (WorkoutTotals, error) {
	rs := WorkoutTotals{}

	for _, w := range e.Workouts {
		if w.Type.IsDistance() {
			rs.Distance += w.Distance()
		}

		if w.Type.IsDuration() {
			rs.Duration += w.Duration()
		}

		if w.Type.IsRepetition() {
			rs.Repetitions += w.Repetitions()
		}
	}

	return rs, nil
}

type WorkoutTotals struct {
	Distance    float64
	Duration    time.Duration
	Repetitions int
}
