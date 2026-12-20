package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	APStatusTypeWorkout      = "workout"
	APStatusTypeReply        = "reply"
	APStatusTypeRouteSegment = "route_segment"
)

type APStatus struct {
	Model

	PublicUUID uuid.UUID `json:"public_uuid"`

	ProfileID *uint64  `json:"profile_id,omitempty"`
	Profile   *Profile `json:"-"`

	// Direct workout link (supports both AP-published and local non-AP workouts).
	WorkoutID *uint64 `json:"workout_id,omitempty"`

	// Link to local outbox workout attachment row for local workout posts.
	APStatusWorkoutID *uint64          `json:"ap_status_workout_id,omitempty"`
	APStatusWorkout   *APStatusWorkout `json:"-"`

	// Link to local route segment for route segment AP objects.
	RouteSegmentID *uint64       `json:"route_segment_id,omitempty"`
	RouteSegment   *RouteSegment `json:"-"`

	StatusType string `json:"status_type"`
	Origin     string `json:"origin"`

	ActivityID string `json:"activity_id"`
	ObjectID   string `json:"object_id"`

	InReplyToObjectID *string `json:"in_reply_to_object_id,omitempty"`

	Activity json.RawMessage `json:"activity"`
	Payload  json.RawMessage `json:"payload"`

	Content string  `json:"content"`
	Summary *string `json:"summary,omitempty"`

	To  json.RawMessage `json:"to,omitempty"`
	CC  json.RawMessage `json:"cc,omitempty"`
	BCC json.RawMessage `json:"bcc,omitempty"`

	PublishedAt         *time.Time `json:"published_at,omitempty"`
	DeletedAt           *time.Time `json:"deleted_at,omitempty"`
	RemoteAttachmentURL *string    `json:"remote_attachment_url,omitempty"`
}

func (APStatus) TableName() string {
	return "ap_statuses"
}

func (s *APStatus) PrepareForCreate() {
	if s.PublicUUID == uuid.Nil {
		s.PublicUUID = uuid.New()
	}

	if s.PublishedAt == nil {
		now := time.Now().UTC()
		s.PublishedAt = &now
	}

	if s.Origin == "" {
		s.Origin = "local"
	}
}
