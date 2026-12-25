package model

// PlannedWorkout stores an embedded structured workout parsed from a FIT file.
type PlannedWorkout struct {
	Name               string               `json:"name,omitempty"`
	Description        string               `json:"description,omitempty"`
	Sport              string               `json:"sport,omitempty"`
	SubSport           string               `json:"sub_sport,omitempty"`
	FTP                uint16               `json:"ftp,omitempty"`
	MaxHeartRate       uint8                `json:"max_heart_rate,omitempty"`
	ThresholdHeartRate uint8                `json:"threshold_heart_rate,omitempty"`
	Steps              []PlannedWorkoutStep `json:"steps"`
}

// PlannedWorkoutStep represents one step (or repeat control step) in a FIT planned workout.
type PlannedWorkoutStep struct {
	MessageIndex        uint16                `json:"message_index"`
	Name                string                `json:"name,omitempty"`
	Notes               string                `json:"notes,omitempty"`
	Intensity           string                `json:"intensity,omitempty"`
	DurationType        string                `json:"duration_type"`
	DurationValue       float64               `json:"duration_value,omitempty"`
	RepeatFromStepIndex *uint16               `json:"repeat_from_step_index,omitempty"`
	RepeatCount         uint32                `json:"repeat_count,omitempty"`
	Target              *PlannedWorkoutTarget `json:"target,omitempty"`
	SecondaryTarget     *PlannedWorkoutTarget `json:"secondary_target,omitempty"`
}

// PlannedWorkoutTarget represents a primary or secondary step target from a FIT workout step.
type PlannedWorkoutTarget struct {
	Type string   `json:"type"`           // power, heart-rate, speed, cadence, open, grade, ...
	Unit string   `json:"unit,omitempty"` // watts, percent_ftp, bpm, percent_max_hr, m_s, rpm, zone
	Zone uint32   `json:"zone,omitempty"`
	Low  *float64 `json:"low,omitempty"`
	High *float64 `json:"high,omitempty"`
}

// Clone returns a deep copy of the planned workout so multi-session workouts do not alias memory.
func (pw *PlannedWorkout) Clone() *PlannedWorkout {
	if pw == nil {
		return nil
	}
	cp := *pw
	if len(pw.Steps) > 0 {
		cp.Steps = make([]PlannedWorkoutStep, len(pw.Steps))
		for i, s := range pw.Steps {
			stepCopy := s
			if s.RepeatFromStepIndex != nil {
				idx := *s.RepeatFromStepIndex
				stepCopy.RepeatFromStepIndex = &idx
			}
			stepCopy.Target = clonePlannedTarget(s.Target)
			stepCopy.SecondaryTarget = clonePlannedTarget(s.SecondaryTarget)
			cp.Steps[i] = stepCopy
		}
	}
	return &cp
}

func clonePlannedTarget(t *PlannedWorkoutTarget) *PlannedWorkoutTarget {
	if t == nil {
		return nil
	}
	cp := *t
	if t.Low != nil {
		v := *t.Low
		cp.Low = &v
	}
	if t.High != nil {
		v := *t.High
		cp.High = &v
	}
	return &cp
}
