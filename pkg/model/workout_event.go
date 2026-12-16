package model

import (
	"encoding/json"
	"time"
)

// WorkoutEvent stores normalized activity event markers (e.g. FIT timer start/stop events).
type WorkoutEvent struct {
	WorkoutID uint64 `json:"-"`
	SortOrder int    `json:"-"`

	Timestamp      time.Time       `json:"timestamp"`
	StartTimestamp time.Time       `json:"startTimestamp"`
	Event          string          `json:"event"`
	EventType      string          `json:"eventType"`
	EventGroup     uint8           `json:"eventGroup"`
	Payload        json.RawMessage `json:"payload,omitempty"`
}
