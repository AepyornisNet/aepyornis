package dto

import "time"

type AdminJobError struct {
	JobType    string    `json:"job_type"`
	ErrorCount int32     `json:"error_count"`
	LastError  string    `json:"last_error"`
	RunAt      time.Time `json:"run_at"`
}

type AdminOverviewResponse struct {
	UsersCount                   int64           `json:"users_count"`
	ActiveUsersCount             int64           `json:"active_users_count"`
	PendingUsersCount            int64           `json:"pending_users_count"`
	WorkoutsCount                int64           `json:"workouts_count"`
	RouteSegmentsCount           int64           `json:"route_segments_count"`
	OAuthClientsCount            int64           `json:"oauth_clients_count"`
	ActiveSessionsCount          int64           `json:"active_sessions_count"`
	PendingJobsCount             int64           `json:"pending_jobs_count"`
	FailedJobsCount              int64           `json:"failed_jobs_count"`
	FailedJobs                   []AdminJobError `json:"failed_jobs,omitempty"`
	ActivityPubOutboxCount       int64           `json:"activity_pub_outbox_count"`
	ActivityPubPendingDeliveries int64           `json:"activity_pub_pending_deliveries"`
	Version                      string          `json:"version"`
	VersionSha                   string          `json:"version_sha"`
	Host                         string          `json:"host"`
	DatabaseDriver               string          `json:"database_driver"`
	ActivityPubActive            bool            `json:"activity_pub_active"`
	AutoImportEnabled            bool            `json:"auto_import_enabled"`
	FediverseLoginEnabled        bool            `json:"fediverse_login_enabled"`
	RegistrationDisabled         bool            `json:"registration_disabled"`
	AutoActivateUsers            bool            `json:"auto_activate_users"`
	NotificationProviders        []string        `json:"notification_providers"`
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
