package dto

import "time"

// AuthSessionResponse represents an active login session or connected OAuth client.
type AuthSessionResponse struct {
	ID         string    `json:"id"`
	ClientID   *string   `json:"client_id,omitempty"`
	ClientName string    `json:"client_name"`
	DeviceName string    `json:"device_name"`
	UserAgent  string    `json:"user_agent"`
	IPAddress  string    `json:"ip_address"`
	Scope      string    `json:"scope"`
	LastUsedAt time.Time `json:"last_used_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
	IsCurrent  bool      `json:"is_current"`
}

// FediverseStartRequest initiates Fediverse OAuth login, registration, or account linking.
type FediverseStartRequest struct {
	HandleOrDomain string `json:"handle_or_domain" validate:"required"`
	ReturnURL      string `json:"return_url"`
	LinkAccount    bool   `json:"link_account"`
}

// FediverseStartResponse returns the remote Fediverse authorization URL.
type FediverseStartResponse struct {
	AuthorizeURL string `json:"authorize_url"`
}

// OAuthServerMetadata represents RFC 8414 OAuth 2.0 Authorization Server Metadata.
type OAuthServerMetadata struct {
	Issuer                            string   `json:"issuer"`
	AuthorizationEndpoint             string   `json:"authorization_endpoint"`
	TokenEndpoint                     string   `json:"token_endpoint"`
	RegistrationEndpoint              string   `json:"registration_endpoint"`
	RevocationEndpoint                string   `json:"revocation_endpoint"`
	ResponseTypesSupported            []string `json:"response_types_supported"`
	GrantTypesSupported               []string `json:"grant_types_supported"`
	CodeChallengeMethodsSupported     []string `json:"code_challenge_methods_supported"`
	TokenEndpointAuthMethodsSupported []string `json:"token_endpoint_auth_methods_supported"`
	ScopesSupported                   []string `json:"scopes_supported"`
}

// OAuthRegisterRequest represents RFC 7591 Dynamic Client Registration request.
type OAuthRegisterRequest struct {
	ClientName              string   `json:"client_name" validate:"required"`
	ClientURI               string   `json:"client_uri"`
	RedirectURIs            []string `json:"redirect_uris" validate:"required,min=1"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	Scope                   string   `json:"scope"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// OAuthRegisterResponse represents RFC 7591 Dynamic Client Registration response.
type OAuthRegisterResponse struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	ClientURI               string   `json:"client_uri,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	Scope                   string   `json:"scope"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
}

// OAuthAuthorizeApproveRequest is submitted by the consent UI to approve an OAuth request.
type OAuthAuthorizeApproveRequest struct {
	ClientID            string `json:"client_id" form:"client_id" validate:"required"`
	RedirectURI         string `json:"redirect_uri" form:"redirect_uri" validate:"required"`
	Scope               string `json:"scope" form:"scope"`
	State               string `json:"state" form:"state"`
	CodeChallenge       string `json:"code_challenge" form:"code_challenge" validate:"required"`
	CodeChallengeMethod string `json:"code_challenge_method" form:"code_challenge_method" validate:"required"`
}

// OAuthAuthorizeApproveResponse returns the redirect URI with code & state.
type OAuthAuthorizeApproveResponse struct {
	RedirectTo string `json:"redirect_to"`
}

// OAuthTokenRequest represents RFC 6749 token endpoint parameters.
type OAuthTokenRequest struct {
	GrantType    string `json:"grant_type" form:"grant_type"`
	Code         string `json:"code" form:"code"`
	RedirectURI  string `json:"redirect_uri" form:"redirect_uri"`
	ClientID     string `json:"client_id" form:"client_id"`
	CodeVerifier string `json:"code_verifier" form:"code_verifier"`
	RefreshToken string `json:"refresh_token" form:"refresh_token"`
}

// OAuthTokenResponse represents RFC 6749 token endpoint response.
type OAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

// OAuthRevokeRequest represents RFC 7009 token revocation request.
type OAuthRevokeRequest struct {
	Token    string `json:"token" form:"token" validate:"required"`
	ClientID string `json:"client_id" form:"client_id"`
}
