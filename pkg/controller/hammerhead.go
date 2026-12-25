package controller

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/worker"
	"github.com/alexedwards/scs/v2"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/vgarvardt/gue/v6"
)

const (
	hammerheadOAuthScope           = "activity:read"
	hammerheadAPIBaseURL           = "https://api.hammerhead.io/v1/api"
	hammerheadAuthBaseURL          = "https://api.hammerhead.io/v1/auth"
	hammerheadMobileReturnDeepLink = "aepyornis://hammerhead"
	hammerheadOAuthStateTTL        = 10 * time.Minute
	maxHammerheadUsedNonces        = 10000
	maxHammerheadWebhookBytes      = 1 << 20   // 1 MiB
	maxHammerheadTokenBytes        = 256 << 10 // 256 KiB
	maxHammerheadActivityBytes     = 50 << 20  // 50 MiB
)

var ErrHammerheadNotConfigured = errors.New("hammerhead oauth is not configured")

type HammerheadController interface {
	GetConnection(c *echo.Context) error
	Connect(c *echo.Context) error
	Callback(c *echo.Context) error
	Disconnect(c *echo.Context) error
	Webhook(c *echo.Context) error
}

type hammerheadController struct {
	cfg            *config.Config
	hammerheadRepo repository.Hammerhead
	httpClient     *http.Client
	logger         *slog.Logger
	sessionManager *scs.SessionManager
	userRepo       repository.User
	workerClient   *gue.Client
	workoutSvc     service.WorkoutService

	nonceMu    sync.Mutex
	usedNonces map[string]time.Time
}

type hammerheadTokenResponse struct {
	TokenType    string `json:"token_type"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	UserID       string `json:"user_id"`
}

type hammerheadConnectionResponse struct {
	Configured       bool   `json:"configured"`
	Connected        bool   `json:"connected"`
	HammerheadUserID string `json:"hammerhead_user_id,omitempty"`
}

type hammerheadConnectRequest struct {
	ReturnTo string `json:"return_to"`
}

type hammerheadOAuthStatePayload struct {
	UserID    uint64 `json:"uid"`
	ExpiresAt int64  `json:"exp"`
	Nonce     string `json:"nonce"`
	ReturnTo  string `json:"ret,omitempty"`
}

func NewHammerheadController(injector do.Injector) HammerheadController {
	return &hammerheadController{
		cfg:            do.MustInvoke[*config.Config](injector),
		hammerheadRepo: do.MustInvoke[repository.Hammerhead](injector),
		logger:         do.MustInvoke[*slog.Logger](injector),
		sessionManager: do.MustInvoke[*scs.SessionManager](injector),
		userRepo:       do.MustInvoke[repository.User](injector),
		workerClient:   do.MustInvoke[*gue.Client](injector),
		workoutSvc:     do.MustInvoke[service.WorkoutService](injector),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		usedNonces: make(map[string]time.Time),
	}
}

func (hc *hammerheadController) GetConnection(c *echo.Context) error {
	user := currentUser(c)
	configured := hc.cfg.HammerheadClientID != "" && hc.cfg.HammerheadSecret != ""

	conn, err := hc.hammerheadRepo.GetByUserID(c.Request().Context(), user.ID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return c.JSON(http.StatusOK, dto.Response[hammerheadConnectionResponse]{
				Results: hammerheadConnectionResponse{
					Configured: configured,
					Connected:  false,
				},
			})
		}

		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[hammerheadConnectionResponse]{
		Results: hammerheadConnectionResponse{
			Configured:       configured,
			Connected:        true,
			HammerheadUserID: conn.HammerheadUserID,
		},
	})
}

func (hc *hammerheadController) Connect(c *echo.Context) error {
	user := currentUser(c)
	cfg := hc.cfg
	if cfg.HammerheadClientID == "" || cfg.HammerheadSecret == "" {
		return renderApiError(c, http.StatusBadRequest, ErrHammerheadNotConfigured)
	}

	var req hammerheadConnectRequest
	_ = c.Bind(&req)

	returnTo := ""
	if strings.TrimSpace(req.ReturnTo) == hammerheadMobileReturnDeepLink {
		returnTo = hammerheadMobileReturnDeepLink
	}

	state, err := hc.signOAuthState(user.ID, returnTo)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	authorizeURL := url.URL{
		Scheme: "https",
		Host:   "api.hammerhead.io",
		Path:   "/v1/auth/oauth/authorize",
	}
	values := authorizeURL.Query()
	values.Set("client_id", cfg.HammerheadClientID)
	values.Set("redirect_uri", hc.redirectURI(c))
	values.Set("response_type", "code")
	values.Set("scope", hammerheadOAuthScope)
	values.Set("state", state)
	authorizeURL.RawQuery = values.Encode()

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"authorize_url": authorizeURL.String()},
	})
}

func (hc *hammerheadController) Callback(c *echo.Context) error {
	var req dto.HammerheadCallbackRequest
	if err := c.Bind(&req); err != nil {
		return hc.redirectToAppsPage(c, "", "invalid_callback")
	}

	statePayload, err := hc.verifyOAuthState(req.State)
	if err != nil {
		return hc.redirectToAppsPage(c, "", "invalid_state")
	}

	if req.Error != "" {
		return hc.redirectToAppsPage(c, statePayload.ReturnTo, "oauth_error")
	}

	if req.Code == "" {
		return hc.redirectToAppsPage(c, statePayload.ReturnTo, "invalid_callback")
	}

	user, err := hc.userRepo.GetByID(c.Request().Context(), statePayload.UserID)
	if err != nil || user == nil || !user.IsActive() {
		return hc.redirectToAppsPage(c, statePayload.ReturnTo, "invalid_state")
	}

	tokenResp, err := hc.exchangeCodeForToken(c.Request().Context(), req.Code, hc.redirectURI(c))
	if err != nil {
		hc.logger.Warn("Hammerhead token exchange failed", "error", err)
		return hc.redirectToAppsPage(c, statePayload.ReturnTo, "token_exchange_failed")
	}

	if tokenResp.UserID == "" || tokenResp.AccessToken == "" || tokenResp.RefreshToken == "" {
		return hc.redirectToAppsPage(c, statePayload.ReturnTo, "invalid_token_response")
	}

	status := hc.saveHammerheadConnection(c.Request().Context(), user, tokenResp)
	return hc.redirectToAppsPage(c, statePayload.ReturnTo, status)
}

func (hc *hammerheadController) oauthStateKey() ([]byte, error) {
	if hc.cfg == nil {
		return nil, errors.New("hammerhead config missing")
	}
	secret := hc.cfg.JWTSecret()
	if len(secret) == 0 {
		return nil, errors.New("empty oauth state signing secret")
	}
	h := sha256.New()
	_, _ = h.Write([]byte("hammerhead-oauth-state:"))
	_, _ = h.Write(secret)
	return h.Sum(nil), nil
}

func (hc *hammerheadController) consumeNonce(nonce string, expiresAt time.Time) error {
	if strings.TrimSpace(nonce) == "" {
		return errors.New("missing state nonce")
	}
	now := time.Now().UTC()
	hc.nonceMu.Lock()
	defer hc.nonceMu.Unlock()

	if hc.usedNonces == nil {
		hc.usedNonces = make(map[string]time.Time)
	}
	if exp, seen := hc.usedNonces[nonce]; seen && now.Before(exp) {
		return errors.New("state nonce already consumed")
	}
	if len(hc.usedNonces) >= maxHammerheadUsedNonces {
		for k, exp := range hc.usedNonces {
			if !now.Before(exp) {
				delete(hc.usedNonces, k)
			}
		}
		for len(hc.usedNonces) >= maxHammerheadUsedNonces {
			for k := range hc.usedNonces {
				delete(hc.usedNonces, k)
				break
			}
		}
	}
	hc.usedNonces[nonce] = expiresAt
	return nil
}

func (hc *hammerheadController) signOAuthState(userID uint64, returnTo string) (string, error) {
	key, err := hc.oauthStateKey()
	if err != nil {
		return "", err
	}
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return "", err
	}
	payload := hammerheadOAuthStatePayload{
		UserID:    userID,
		ExpiresAt: time.Now().UTC().Add(hammerheadOAuthStateTTL).Unix(),
		Nonce:     base64.RawURLEncoding.EncodeToString(nonceBytes),
		ReturnTo:  returnTo,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func (hc *hammerheadController) verifyOAuthState(state string) (*hammerheadOAuthStatePayload, error) {
	key, err := hc.oauthStateKey()
	if err != nil {
		return nil, err
	}
	parts := strings.Split(state, ".")
	if len(parts) != 2 {
		return nil, errors.New("invalid state format")
	}
	encoded, sig := parts[0], parts[1]
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(encoded))
	expectedSig := mac.Sum(nil)
	gotSig, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(gotSig, expectedSig) {
		return nil, errors.New("invalid state signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	var payload hammerheadOAuthStatePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	expiresAt := time.Unix(payload.ExpiresAt, 0).UTC()
	if payload.UserID == 0 || time.Now().UTC().After(expiresAt) {
		return nil, errors.New("state expired")
	}
	if err := hc.consumeNonce(payload.Nonce, expiresAt); err != nil {
		return nil, err
	}
	return &payload, nil
}

func (hc *hammerheadController) saveHammerheadConnection(ctx context.Context, user *model.User, tokenResp *hammerheadTokenResponse) string {
	exists, err := hc.hammerheadRepo.ExistsOtherUserWithHammerheadID(ctx, tokenResp.UserID, user.ID)
	if err != nil {
		return "save_failed"
	}
	if exists {
		return "already_connected"
	}

	expiresAt := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
	if tokenResp.ExpiresIn <= 0 {
		expiresAt = time.Now().Add(6 * time.Hour)
	}

	conn := &model.HammerheadConnection{
		UserID:           user.ID,
		HammerheadUserID: tokenResp.UserID,
		AccessToken:      tokenResp.AccessToken,
		RefreshToken:     tokenResp.RefreshToken,
		Scope:            hammerheadOAuthScope,
		ExpiresAt:        expiresAt,
	}

	if err := hc.hammerheadRepo.Save(ctx, conn); err != nil {
		hc.logger.Warn("Failed to save Hammerhead connection", "error", err)
		return "save_failed"
	}

	return "connected"
}

func (hc *hammerheadController) Disconnect(c *echo.Context) error {
	user := currentUser(c)
	ctx := c.Request().Context()

	conn, err := hc.hammerheadRepo.GetByUserID(ctx, user.ID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return c.JSON(http.StatusOK, dto.Response[map[string]string]{
				Results: map[string]string{"message": "Hammerhead was not connected"},
			})
		}

		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if cfg := hc.cfg; cfg.HammerheadClientID != "" && cfg.HammerheadSecret != "" {
		if err := hc.deauthorize(ctx, conn.AccessToken); err != nil {
			hc.logger.Warn("Hammerhead deauthorize failed", "error", err)
		}
	}

	if err := hc.hammerheadRepo.DeleteByUserID(ctx, user.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "Hammerhead disconnected"},
	})
}

func (hc *hammerheadController) Webhook(c *echo.Context) error {
	payloadRaw, err := io.ReadAll(io.LimitReader(c.Request().Body, maxHammerheadWebhookBytes+1))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if len(payloadRaw) > maxHammerheadWebhookBytes {
		return renderApiError(c, http.StatusRequestEntityTooLarge, errors.New("webhook payload too large"))
	}

	if !hc.validWebhookSignature(payloadRaw, c.Request().Header.Get("X-Hmac-Signature")) {
		return renderApiError(c, http.StatusUnauthorized, errors.New("invalid webhook signature"))
	}

	var payload dto.HammerheadWebhookPayload
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if err := c.Validate(&payload); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	ctx := c.Request().Context()
	conn, err := hc.hammerheadRepo.GetByHammerheadUserID(ctx, payload.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return c.JSON(http.StatusOK, dto.Response[map[string]string]{
				Results: map[string]string{"message": "ignored: no connection"},
			})
		}

		return renderApiError(c, http.StatusInternalServerError, err)
	}

	user, err := hc.userRepo.GetByID(ctx, conn.UserID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	fitData, err := hc.getActivityFile(ctx, conn, payload.ActivityID)
	if err != nil {
		hc.logger.Warn("Hammerhead activity fetch failed", "activity_id", payload.ActivityID, "error", err)
		return c.JSON(http.StatusOK, dto.Response[map[string]string]{
			Results: map[string]string{"message": "ignored: activity fetch failed"},
		})
	}

	user.Profile.User = user
	workouts, addErr := hc.workoutSvc.AddWorkoutsFromFile(ctx, &user.Profile, model.WorkoutTypeAutoDetect, "", payload.ActivityID+".fit", fitData)
	if len(addErr) > 0 {
		allDuplicates := true
		for _, itemErr := range addErr {
			if !errors.Is(itemErr, model.ErrWorkoutAlreadyExists) {
				allDuplicates = false
				hc.logger.Warn("Hammerhead workout import failed", "error", itemErr)
			}
		}

		if !allDuplicates {
			return c.JSON(http.StatusOK, dto.Response[map[string]string]{
				Results: map[string]string{"message": "ignored: workout import failed"},
			})
		}
	}

	for _, workout := range workouts {
		if err := worker.EnqueueWorkoutUpdate(c.Request().Context(), hc.workerClient, workout.ID); err != nil {
			hc.logger.Warn("Failed to enqueue workout update", "workout_id", workout.ID, "error", err)
		}
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "ok"},
	})
}

func (hc *hammerheadController) exchangeCodeForToken(ctx context.Context, code, redirectURI string) (*hammerheadTokenResponse, error) {
	cfg := hc.cfg
	if cfg.HammerheadClientID == "" || cfg.HammerheadSecret == "" {
		return nil, ErrHammerheadNotConfigured
	}

	values := url.Values{}
	values.Set("client_id", cfg.HammerheadClientID)
	values.Set("client_secret", cfg.HammerheadSecret)
	values.Set("grant_type", "authorization_code")
	values.Set("code", code)
	values.Set("redirect_uri", redirectURI)

	return hc.requestToken(ctx, values)
}

func (hc *hammerheadController) refreshToken(ctx context.Context, conn *model.HammerheadConnection) error {
	cfg := hc.cfg
	if cfg.HammerheadClientID == "" || cfg.HammerheadSecret == "" {
		return ErrHammerheadNotConfigured
	}

	values := url.Values{}
	values.Set("client_id", cfg.HammerheadClientID)
	values.Set("client_secret", cfg.HammerheadSecret)
	values.Set("grant_type", "refresh_token")
	values.Set("refresh_token", conn.RefreshToken)

	tokenResp, err := hc.requestToken(ctx, values)
	if err != nil {
		return err
	}

	if tokenResp.AccessToken == "" || tokenResp.RefreshToken == "" {
		return errors.New("invalid refresh response")
	}

	conn.AccessToken = tokenResp.AccessToken
	conn.RefreshToken = tokenResp.RefreshToken
	if tokenResp.UserID != "" {
		conn.HammerheadUserID = tokenResp.UserID
	}
	if tokenResp.ExpiresIn > 0 {
		conn.ExpiresAt = time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)
	} else {
		conn.ExpiresAt = time.Now().Add(6 * time.Hour)
	}

	return hc.hammerheadRepo.Save(ctx, conn)
}

func (hc *hammerheadController) requestToken(ctx context.Context, values url.Values) (*hammerheadTokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hammerheadAuthBaseURL+"/oauth/token", strings.NewReader(values.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)

	resp, err := hc.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxHammerheadTokenBytes+1))
	if err != nil {
		return nil, err
	}
	if len(respBody) > maxHammerheadTokenBytes {
		return nil, errors.New("token response too large")
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("token request failed with status %d", resp.StatusCode)
	}

	var tokenResp hammerheadTokenResponse
	if err := json.Unmarshal(respBody, &tokenResp); err != nil {
		return nil, err
	}

	return &tokenResp, nil
}

func (hc *hammerheadController) getActivityFile(ctx context.Context, conn *model.HammerheadConnection, activityID string) ([]byte, error) {
	body, statusCode, err := hc.fetchActivityFile(ctx, conn.AccessToken, activityID)
	if err == nil {
		return body, nil
	}

	if statusCode != http.StatusUnauthorized && statusCode != http.StatusForbidden {
		return nil, err
	}

	if refreshErr := hc.refreshToken(ctx, conn); refreshErr != nil {
		return nil, refreshErr
	}

	body, _, err = hc.fetchActivityFile(ctx, conn.AccessToken, activityID)
	if err != nil {
		return nil, err
	}

	return body, nil
}

func (hc *hammerheadController) fetchActivityFile(ctx context.Context, accessToken, activityID string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hammerheadAPIBaseURL+"/activities/"+url.PathEscape(activityID)+"/file", nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set(echo.HeaderAuthorization, "Bearer "+accessToken)

	resp, err := hc.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHammerheadActivityBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if len(body) > maxHammerheadActivityBytes {
		return nil, resp.StatusCode, errors.New("activity file exceeds maximum size")
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, resp.StatusCode, fmt.Errorf("activity file request failed with status %d", resp.StatusCode)
	}

	return body, resp.StatusCode, nil
}

func (hc *hammerheadController) deauthorize(ctx context.Context, accessToken string) error {
	cfg := hc.cfg
	values := url.Values{}
	values.Set("client_id", cfg.HammerheadClientID)
	values.Set("client_secret", cfg.HammerheadSecret)
	values.Set("token", accessToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hammerheadAuthBaseURL+"/oauth/deauthorize", strings.NewReader(values.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)

	resp, err := hc.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("deauthorize request failed with status %d", resp.StatusCode)
	}

	return nil
}

func (hc *hammerheadController) validWebhookSignature(payload []byte, signature string) bool {
	secret := hc.cfg.HammerheadWebhook
	if secret == "" {
		return false
	}

	if signature == "" {
		return false
	}

	rawSignature := strings.TrimSpace(signature)
	if strings.Contains(rawSignature, "=") {
		parts := strings.SplitN(rawSignature, "=", 2)
		rawSignature = parts[1]
	}

	provided, err := hex.DecodeString(rawSignature)
	if err != nil {
		return false
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := mac.Sum(nil)

	return hmac.Equal(expected, provided)
}

func (hc *hammerheadController) redirectURI(c *echo.Context) string {
	if configured := hc.cfg.HammerheadRedirect; configured != "" {
		return configured
	}

	scheme := c.Scheme()
	host := c.Request().Host
	if scheme == "" {
		scheme = "https"
	}

	path := joinWithWebRoot(hc.cfg.WebRoot, "/api/v2/profile/apps/hammerhead/callback")

	return scheme + "://" + host + path
}

func (hc *hammerheadController) redirectToAppsPage(c *echo.Context, returnTo string, status string) error {
	target := joinWithWebRoot(hc.cfg.WebRoot, "/profile/settings/apps")
	if returnTo == hammerheadMobileReturnDeepLink {
		target = hammerheadMobileReturnDeepLink
	}
	if status != "" {
		target = target + "?hammerhead=" + url.QueryEscape(status)
	}

	return c.Redirect(http.StatusFound, target)
}

func joinWithWebRoot(webRoot string, path string) string {
	if path == "" {
		return "/"
	}

	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	root := strings.TrimSpace(webRoot)
	if root == "" || root == "/" {
		return path
	}

	return strings.TrimRight(root, "/") + path
}
