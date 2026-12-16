package model

import (
	"encoding/json"
	"time"
)

type APStatusDelivery struct {
	Model

	APStatusID uint64    `json:"ap_status_id"`
	APStatus   *APStatus `json:"-"`

	ProfileID *uint64  `json:"profile_id"`
	Profile   *Profile `json:"-"`

	DeliveredAt time.Time `json:"delivered_at"`
}

func (d *APStatusDelivery) PrepareForCreate() {
	if d.DeliveredAt.IsZero() {
		d.DeliveredAt = time.Now().UTC()
	}
}

type APPendingStatusDelivery struct {
	EntryID    uint64          `json:"entry_id"`
	UserID     uint64          `json:"user_id"`
	Activity   json.RawMessage `json:"activity"`
	ActorIRI   string          `json:"actor_iri"`
	ActorInbox string          `json:"actor_inbox"`
}
