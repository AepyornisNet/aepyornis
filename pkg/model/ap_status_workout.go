package model

import "crypto/sha256"

type APStatusWorkout struct {
	Model

	ProfileID *uint64  `json:"profile_id,omitempty"`
	Profile   *Profile `json:"-"`

	WorkoutID uint64   `json:"workout_id"`
	Workout   *Workout `json:"-"`

	FitFilename    string `json:"fit_filename"`
	FitContent     []byte `json:"-"`
	FitChecksum    []byte `json:"-"`
	FitContentType string `json:"fit_content_type"`
}

func (APStatusWorkout) TableName() string {
	return "ap_outbox_workout"
}

func (w *APStatusWorkout) PrepareForCreate() {
	if len(w.FitContent) > 0 {
		h := sha256.Sum256(w.FitContent)
		w.FitChecksum = h[:]
	}

	if w.FitContentType == "" {
		w.FitContentType = "application/vnd.ant.fit"
	}
}
