package model

import (
	"time"
)

const (
	FollowerStatePending  = "pending"
	FollowerStateApproved = "approved"
	FollowerStateRejected = "rejected"
)

type Follower struct {
	Model

	ProfileID uint64   `json:"profile_id"`
	Profile   *Profile `json:"-"`

	FollowingProfileID uint64   `json:"following_profile_id"`
	FollowingProfile   *Profile `json:"following_profile,omitempty"`

	Approved         bool       `json:"approved"`
	ApprovedAt       *time.Time `json:"approved_at,omitempty"`
	RejectedAt       *time.Time `json:"rejected_at,omitempty"`
	FollowActivityID string     `json:"follow_activity_id,omitempty"`
	State            string     `json:"state"`
}
