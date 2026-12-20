package dto

import "time"

type AdminJobError struct {
	JobType    string    `json:"job_type"`
	ErrorCount int32     `json:"error_count"`
	LastError  string    `json:"last_error"`
	RunAt      time.Time `json:"run_at"`
}

type AdminOverviewResponse struct {
	UsersCount                      int64           `json:"users_count"`
	ActiveUsersCount                int64           `json:"active_users_count"`
	PendingUsersCount               int64           `json:"pending_users_count"`
	WorkoutsCount                   int64           `json:"workouts_count"`
	RouteSegmentsCount              int64           `json:"route_segments_count"`
	OAuthClientsCount               int64           `json:"oauth_clients_count"`
	ActiveSessionsCount             int64           `json:"active_sessions_count"`
	PendingJobsCount                int64           `json:"pending_jobs_count"`
	FailedJobsCount                 int64           `json:"failed_jobs_count"`
	FailedJobs                      []AdminJobError `json:"failed_jobs,omitempty"`
	ActivityPubOutboxCount          int64           `json:"activity_pub_outbox_count"`
	ActivityPubPendingDeliveries    int64           `json:"activity_pub_pending_deliveries"`
	ActivityPubFailedDeliveries     int64           `json:"activity_pub_failed_deliveries"`
	ActivityPubDeadLetterDeliveries int64           `json:"activity_pub_dead_letter_deliveries"`
	Version                         string          `json:"version"`
	VersionSha                      string          `json:"version_sha"`
	Host                            string          `json:"host"`
	DatabaseDriver                  string          `json:"database_driver"`
	ActivityPubActive               bool            `json:"activity_pub_active"`
	AutoImportEnabled               bool            `json:"auto_import_enabled"`
	FediverseLoginEnabled           bool            `json:"fediverse_login_enabled"`
	RegistrationDisabled            bool            `json:"registration_disabled"`
	AutoActivateUsers               bool            `json:"auto_activate_users"`
	NotificationProviders           []string        `json:"notification_providers"`
}

type AdminOAuthClientResponse struct {
	ClientID            string    `json:"client_id"`
	ClientName          string    `json:"client_name"`
	ClientURI           string    `json:"client_uri,omitempty"`
	RedirectURIs        []string  `json:"redirect_uris"`
	Scopes              string    `json:"scopes"`
	CreatedAt           time.Time `json:"created_at"`
	ActiveSessionsCount int64     `json:"active_sessions_count"`
}

type AdminSecurityStatusResponse struct {
	ActiveWebSessions   int64 `json:"active_web_sessions"`
	ActiveOAuthSessions int64 `json:"active_oauth_sessions"`
	ActiveAPIKeyUsers   int64 `json:"active_api_key_users"`
}

type AdminFederationOverviewResponse struct {
	LocalAPUsers               int64  `json:"local_ap_users"`
	RemoteProfiles             int64  `json:"remote_profiles"`
	KnownInstances             int64  `json:"known_instances"`
	DomainBlocksCount          int64  `json:"domain_blocks_count"`
	DeliveriesPending          int64  `json:"deliveries_pending"`
	DeliveriesDelivered        int64  `json:"deliveries_delivered"`
	DeliveriesFailed           int64  `json:"deliveries_failed"`
	DeliveriesDeadLetter       int64  `json:"deliveries_dead_letter"`
	InboxEvents24h             int64  `json:"inbox_events_24h"`
	InboxErrors24h             int64  `json:"inbox_errors_24h"`
	ActivityPubEnabled         bool   `json:"activity_pub_enabled"`
	ActivityPubAuthorizedFetch bool   `json:"activity_pub_authorized_fetch"`
	ActivityPubAllowlistMode   bool   `json:"activity_pub_allowlist_mode"`
	InstanceName               string `json:"instance_name"`
	InstanceDescription        string `json:"instance_description"`
}

type AdminFederatedInstanceResponse struct {
	Domain          string     `json:"domain"`
	ActorsCount     int64      `json:"actors_count"`
	DeliveredCount  int64      `json:"delivered_count"`
	FailedCount     int64      `json:"failed_count"`
	DeadLetterCount int64      `json:"dead_letter_count"`
	LastSeenAt      *time.Time `json:"last_seen_at,omitempty"`
	Policy          string     `json:"policy,omitempty"`
	PublicComment   string     `json:"public_comment,omitempty"`
}

type AdminDomainBlockResponse struct {
	ID              uint64    `json:"id"`
	Domain          string    `json:"domain"`
	Policy          string    `json:"policy"`
	PublicComment   string    `json:"public_comment"`
	PrivateComment  string    `json:"private_comment"`
	CreatedByUserID *uint64   `json:"created_by_user_id,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type AdminAPDeliveryResponse struct {
	ID             uint64     `json:"id"`
	APStatusID     uint64     `json:"ap_status_id"`
	StatusType     string     `json:"status_type,omitempty"`
	TargetInboxURL string     `json:"target_inbox_url"`
	TargetDomain   string     `json:"target_domain"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	HTTPStatus     *int       `json:"http_status,omitempty"`
	LastError      string     `json:"last_error,omitempty"`
	LastAttemptAt  *time.Time `json:"last_attempt_at,omitempty"`
	NextRetryAt    *time.Time `json:"next_retry_at,omitempty"`
	DeliveredAt    *time.Time `json:"delivered_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type AdminInboxEventResponse struct {
	ID           uint64    `json:"id"`
	ActivityID   string    `json:"activity_id"`
	ActivityType string    `json:"activity_type"`
	ActorIRI     string    `json:"actor_iri"`
	ActorDomain  string    `json:"actor_domain"`
	ObjectID     string    `json:"object_id,omitempty"`
	Status       string    `json:"status"`
	ErrorMessage string    `json:"error_message,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
