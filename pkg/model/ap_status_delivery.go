package model

import (
	"encoding/json"
	"time"
)

const (
	APDeliveryStatusPending    = "pending"
	APDeliveryStatusDelivered  = "delivered"
	APDeliveryStatusFailed     = "failed"
	APDeliveryStatusDeadLetter = "dead_letter"
)

type APStatusDelivery struct {
	Model

	APStatusID uint64    `json:"ap_status_id"`
	APStatus   *APStatus `json:"-"`

	ProfileID *uint64  `json:"profile_id"`
	Profile   *Profile `json:"-"`

	TargetInboxURL string     `json:"target_inbox_url"`
	TargetDomain   string     `json:"target_domain"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	HTTPStatus     *int       `json:"http_status,omitempty"`
	LastError      *string    `json:"last_error,omitempty"`
	LastAttemptAt  *time.Time `json:"last_attempt_at,omitempty"`
	NextRetryAt    *time.Time `json:"next_retry_at,omitempty"`
	DeliveredAt    *time.Time `json:"delivered_at,omitempty"`
}

func (d *APStatusDelivery) PrepareForCreate() {
	if d.Status == "" {
		d.Status = APDeliveryStatusPending
	}
	if d.DeliveredAt == nil && d.Status == APDeliveryStatusDelivered {
		now := time.Now().UTC()
		d.DeliveredAt = &now
	}
}

type APPendingStatusDelivery struct {
	EntryID    uint64          `json:"entry_id"`
	UserID     uint64          `json:"user_id"`
	Activity   json.RawMessage `json:"activity"`
	ActorIRI   string          `json:"actor_iri"`
	ActorInbox string          `json:"actor_inbox"`
}
