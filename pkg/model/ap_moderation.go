package model

import "time"

const (
	APDomainPolicySuspend     = "suspend"
	APDomainPolicySilence     = "silence"
	APDomainPolicyRejectMedia = "reject_media"
	APDomainPolicyAllow       = "allow"
)

const (
	APUserBlockTypeBlock = "block"
	APUserBlockTypeMute  = "mute"
)

const (
	APInboxEventProcessed = "processed"
	APInboxEventIgnored   = "ignored"
	APInboxEventFailed    = "failed"
	APInboxEventRejected  = "rejected"
)

type APDomainBlock struct {
	ID              uint64    `json:"id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	Domain          string    `json:"domain"`
	Policy          string    `json:"policy"`
	PublicComment   string    `json:"public_comment"`
	PrivateComment  string    `json:"private_comment"`
	CreatedByUserID *uint64   `json:"created_by_user_id,omitempty"`
}

type APUserBlock struct {
	ID               uint64    `json:"id"`
	CreatedAt        time.Time `json:"created_at"`
	BlockerProfileID uint64    `json:"blocker_profile_id"`
	BlockedProfileID uint64    `json:"blocked_profile_id"`
	BlockType        string    `json:"block_type"`
}

type APInboxEvent struct {
	ID           uint64    `json:"id"`
	ReceivedAt   time.Time `json:"received_at"`
	ActivityID   string    `json:"activity_id"`
	ActorIRI     string    `json:"actor_iri"`
	ActorDomain  string    `json:"actor_domain"`
	ActivityType string    `json:"activity_type"`
	ObjectID     string    `json:"object_id"`
	Status       string    `json:"status"`
	ErrorMessage string    `json:"error_message"`
}

type FederatedInstanceSummary struct {
	Domain         string     `json:"domain"`
	ActorsCount    int64      `json:"actors_count"`
	LastSeenAt     *time.Time `json:"last_seen_at,omitempty"`
	Policy         string     `json:"policy"`
	DomainBlockID  uint64     `json:"domain_block_id"`
	DeliveredCount int64      `json:"delivered_count"`
	FailedCount    int64      `json:"failed_count"`
}
