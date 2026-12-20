package model

import (
	"crypto/sha256"
)

const (
	WorkoutAttachmentKindRouteImage = "route_image"
	WorkoutAttachmentKindImage      = "image"
)

type WorkoutAttachment struct {
	Model
	WorkoutID   uint64   `gorm:"not null;index:idx_workout_attachments_workout_sort" json:"workout_id"`
	Workout     *Workout `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Kind        string   `gorm:"type:varchar(64);not null;default:image;index" json:"kind"`
	Filename    string   `gorm:"type:varchar(255);not null" json:"filename"`
	Content     []byte   `gorm:"type:bytes;not null" json:"-"`
	Checksum    []byte   `gorm:"type:bytes;not null" json:"-"`
	ContentType string   `gorm:"type:varchar(128);not null;default:image/png" json:"content_type"`
	SortOrder   int      `gorm:"column:sort_order;not null;default:0;index:idx_workout_attachments_workout_sort" json:"sort_order"`
}

func (WorkoutAttachment) TableName() string {
	return "workout_attachments"
}

func (a *WorkoutAttachment) Normalize() {
	if len(a.Content) > 0 {
		h := sha256.Sum256(a.Content)
		a.Checksum = h[:]
	}

	if a.Kind == "" {
		a.Kind = "image"
	}

	if a.ContentType == "" {
		a.ContentType = RouteImageMIMEType
	}
}
