package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
	"golang.org/x/oauth2"
)

const (
	DefaultAccessTokenTTLMinutes = 15
	DefaultRefreshTokenTTLDays   = 90
)

var (
	ErrInvalidAccessToken = errors.New("invalid access token")
	ErrSessionInactive    = errors.New("session is revoked or expired")
)

type CreateSessionOptions struct {
	ClientID   *string
	ClientName string
	DeviceName string
	UserAgent  string
	IPAddress  string
	Scope      string
}

type SessionTokenPair struct {
	SessionID        string
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
	ExpiresIn        int64
	Scope            string
}

type AccessTokenClaims struct {
	SessionID string `json:"sid"`
	Scope     string `json:"scope,omitempty"`
	jwt.RegisteredClaims
}

type TokenService interface {
	AccessTokenTTL() time.Duration
	RefreshTokenTTL() time.Duration
	Issuer() string
	CreateSessionAndTokens(ctx context.Context, user *model.User, opts CreateSessionOptions) (*SessionTokenPair, error)
	RefreshTokens(ctx context.Context, rawRefreshToken string) (*SessionTokenPair, *model.AuthSession, error)
	ValidateAccessToken(ctx context.Context, rawToken string) (*AccessTokenClaims, *model.AuthSession, error)
	RevokeByRefreshToken(ctx context.Context, rawRefreshToken string) error
	GenerateOpaqueToken(numBytes int) (string, error)
	HashToken(raw string) string
	VerifyPKCE(codeVerifier, codeChallenge, method string) bool
}

type tokenService struct {
	cfg         *config.Config
	sessionRepo repository.AuthSession
}

func NewTokenService(injector do.Injector) (TokenService, error) {
	return &tokenService{
		cfg:         do.MustInvoke[*config.Config](injector),
		sessionRepo: do.MustInvoke[repository.AuthSession](injector),
	}, nil
}

func (s *tokenService) AccessTokenTTL() time.Duration {
	mins := s.cfg.AccessTokenTTLMinutes
	if mins <= 0 {
		mins = DefaultAccessTokenTTLMinutes
	}
	return time.Duration(mins) * time.Minute
}

func (s *tokenService) RefreshTokenTTL() time.Duration {
	days := s.cfg.RefreshTokenTTLDays
	if days <= 0 {
		days = DefaultRefreshTokenTTLDays
	}
	return time.Duration(days) * 24 * time.Hour
}

func (s *tokenService) Issuer() string {
	host := strings.TrimSpace(s.cfg.Host)
	if host == "" {
		return "aepyornis"
	}
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		return strings.TrimRight(host, "/")
	}
	return "https://" + strings.TrimRight(host, "/")
}

func (s *tokenService) CreateSessionAndTokens(ctx context.Context, user *model.User, opts CreateSessionOptions) (*SessionTokenPair, error) {
	now := time.Now().UTC()
	sessionID := uuid.NewString()
	familyID := uuid.NewString()

	rawRefresh, err := s.GenerateOpaqueToken(32)
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	scope := strings.TrimSpace(opts.Scope)
	if scope == "" {
		scope = "read write"
	}
	clientName := strings.TrimSpace(opts.ClientName)
	if clientName == "" {
		clientName = "Web Browser"
	}

	refreshExp := now.Add(s.RefreshTokenTTL())
	session := &model.AuthSession{
		ID:                 sessionID,
		UserID:             user.ID,
		ClientID:           opts.ClientID,
		ClientName:         clientName,
		DeviceName:         opts.DeviceName,
		UserAgent:          opts.UserAgent,
		IPAddress:          opts.IPAddress,
		RefreshTokenHash:   s.HashToken(rawRefresh),
		RefreshTokenFamily: familyID,
		Scope:              scope,
		LastUsedAt:         now,
		ExpiresAt:          refreshExp,
	}

	if err := s.sessionRepo.CreateSession(ctx, session); err != nil {
		return nil, err
	}

	accessToken, accessExp, err := s.signAccessToken(user.ID, sessionID, scope, now)
	if err != nil {
		return nil, err
	}

	return &SessionTokenPair{
		SessionID:        sessionID,
		AccessToken:      accessToken,
		RefreshToken:     rawRefresh,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: refreshExp,
		ExpiresIn:        int64(s.AccessTokenTTL().Seconds()),
		Scope:            scope,
	}, nil
}

func (s *tokenService) RefreshTokens(ctx context.Context, rawRefreshToken string) (*SessionTokenPair, *model.AuthSession, error) {
	rawRefreshToken = strings.TrimSpace(rawRefreshToken)
	if rawRefreshToken == "" {
		return nil, nil, repository.ErrSessionNotFound
	}

	now := time.Now().UTC()
	newRawRefresh, err := s.GenerateOpaqueToken(32)
	if err != nil {
		return nil, nil, fmt.Errorf("generate refresh token: %w", err)
	}

	newRefreshExp := now.Add(s.RefreshTokenTTL())
	session, err := s.sessionRepo.RotateSessionRefreshToken(
		ctx,
		s.HashToken(rawRefreshToken),
		s.HashToken(newRawRefresh),
		newRefreshExp,
		now,
	)
	if err != nil {
		return nil, nil, err
	}

	accessToken, accessExp, err := s.signAccessToken(session.UserID, session.ID, session.Scope, now)
	if err != nil {
		return nil, nil, err
	}

	return &SessionTokenPair{
		SessionID:        session.ID,
		AccessToken:      accessToken,
		RefreshToken:     newRawRefresh,
		AccessExpiresAt:  accessExp,
		RefreshExpiresAt: newRefreshExp,
		ExpiresIn:        int64(s.AccessTokenTTL().Seconds()),
		Scope:            session.Scope,
	}, session, nil
}

func (s *tokenService) ValidateAccessToken(ctx context.Context, rawToken string) (*AccessTokenClaims, *model.AuthSession, error) {
	claims := &AccessTokenClaims{}
	parsed, err := jwt.ParseWithClaims(rawToken, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.cfg.JWTSecret(), nil
	})
	if err != nil || parsed == nil || !parsed.Valid {
		return nil, nil, ErrInvalidAccessToken
	}

	if claims.SessionID == "" || claims.Subject == "" {
		return nil, nil, ErrInvalidAccessToken
	}

	session, err := s.sessionRepo.GetSessionByID(ctx, claims.SessionID)
	if err != nil {
		return nil, nil, ErrSessionInactive
	}

	if !session.IsActive(time.Now().UTC()) {
		return nil, nil, ErrSessionInactive
	}

	return claims, session, nil
}

func (s *tokenService) RevokeByRefreshToken(ctx context.Context, rawRefreshToken string) error {
	rawRefreshToken = strings.TrimSpace(rawRefreshToken)
	if rawRefreshToken == "" {
		return nil
	}
	return s.sessionRepo.RevokeSessionByRefreshHash(ctx, s.HashToken(rawRefreshToken), time.Now().UTC())
}

func (s *tokenService) signAccessToken(userID uint64, sessionID, scope string, now time.Time) (string, time.Time, error) {
	exp := now.Add(s.AccessTokenTTL())
	claims := AccessTokenClaims{
		SessionID: sessionID,
		Scope:     scope,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.Issuer(),
			Subject:   strconv.FormatUint(userID, 10),
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        uuid.NewString(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.cfg.JWTSecret())
	if err != nil {
		return "", time.Time{}, err
	}
	return signed, exp, nil
}

func (s *tokenService) GenerateOpaqueToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *tokenService) HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *tokenService) VerifyPKCE(codeVerifier, codeChallenge, method string) bool {
	if method != "S256" || len(codeVerifier) < 43 || len(codeVerifier) > 128 {
		return false
	}
	computed := oauth2.S256ChallengeFromVerifier(codeVerifier)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(codeChallenge)) == 1
}
