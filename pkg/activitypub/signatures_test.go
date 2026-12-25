package activitypub

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/dadrus/httpsig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubKeyResolver struct {
	keysByID map[string]crypto.PublicKey
	profile  *model.Profile
	fn       func(ctx context.Context, keyID string, forceRefresh bool) (crypto.PublicKey, *model.Profile, error)
}

func (s *stubKeyResolver) ResolveKey(ctx context.Context, keyID string, forceRefresh bool) (crypto.PublicKey, *model.Profile, error) {
	if s.fn != nil {
		return s.fn(ctx, keyID, forceRefresh)
	}
	pub, ok := s.keysByID[keyID]
	if !ok {
		return nil, nil, errors.New("unknown key")
	}
	return pub, s.profile, nil
}

func generateRSAPair(t *testing.T, bits int) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, bits)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	require.NoError(t, err)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	return priv, string(pemBytes)
}

func TestSignatures_DraftCavageRSARoundTripAndErrors(t *testing.T) {
	for _, bits := range []int{2048, 4096} {
		t.Run(fmt.Sprintf("RSA-%d", bits), func(t *testing.T) {
			priv, privPEM := generateRSAPair(t, bits)
			actorURL := "https://remote.example/ap/users/alice"
			keyID := actorURL + "#main-key"
			resolver := &stubKeyResolver{
				keysByID: map[string]crypto.PublicKey{keyID: &priv.PublicKey},
				profile:  &model.Profile{URL: &actorURL},
			}

			body := []byte(`{"type":"Follow","actor":"https://remote.example/ap/users/alice"}`)
			req := httptest.NewRequest(http.MethodPost, "https://local.example/ap/inbox", bytes.NewReader(body))
			req.Host = "local.example"
			require.NoError(t, SignRequest(req, body, SignerParams{KeyID: keyID, PrivateKeyPEM: privPEM}))

			actor, err := VerifyRequest(req, resolver, NewNonceStore())
			require.NoError(t, err)
			require.NotNil(t, actor)
			assert.Equal(t, actorURL, actor.ActorIRI)
		})
	}
}

func TestSignatures_TamperedBodyAndStaleDateAndMissingHeaders(t *testing.T) {
	priv, privPEM := generateRSAPair(t, 2048)
	actorURL := "https://remote.example/ap/users/alice"
	keyID := actorURL + "#main-key"
	resolver := &stubKeyResolver{
		keysByID: map[string]crypto.PublicKey{keyID: &priv.PublicKey},
		profile:  &model.Profile{URL: &actorURL},
	}

	body := []byte(`{"type":"Create"}`)

	// 1. Tampered POST body -> ErrInvalidDigest
	req := httptest.NewRequest(http.MethodPost, "https://local.example/ap/inbox", bytes.NewReader(body))
	req.Host = "local.example"
	require.NoError(t, SignRequest(req, body, SignerParams{KeyID: keyID, PrivateKeyPEM: privPEM}))
	req.Body = http.NoBody
	req = httptest.NewRequest(http.MethodPost, "https://local.example/ap/inbox", strings.NewReader(`{"type":"Tampered"}`))
	req.Host = "local.example"
	req.Header = req.Header.Clone()
	// Re-apply signed headers from original request:
	orig := httptest.NewRequest(http.MethodPost, "https://local.example/ap/inbox", bytes.NewReader(body))
	orig.Host = "local.example"
	require.NoError(t, SignRequest(orig, body, SignerParams{KeyID: keyID, PrivateKeyPEM: privPEM}))
	tampered := httptest.NewRequest(http.MethodPost, "https://local.example/ap/inbox", strings.NewReader(`{"type":"Tampered"}`))
	tampered.Host = "local.example"
	tampered.Header = orig.Header.Clone()
	_, err := VerifyRequest(tampered, resolver, NewNonceStore())
	require.ErrorIs(t, err, ErrInvalidDigest)

	// 2. Stale Date (> 5 min old) -> ErrSignatureExpired
	stale := httptest.NewRequest(http.MethodGet, "https://local.example/ap/users/bob", nil)
	stale.Host = "local.example"
	stale.Header.Set("Date", time.Now().UTC().Add(-6*time.Minute).Format(http.TimeFormat))
	require.NoError(t, SignRequest(stale, nil, SignerParams{KeyID: keyID, PrivateKeyPEM: privPEM}))
	_, err = VerifyRequest(stale, resolver, NewNonceStore())
	require.ErrorIs(t, err, ErrSignatureExpired)

	// 3. Future Date (> 5 min ahead) -> ErrSignatureExpired
	future := httptest.NewRequest(http.MethodGet, "https://local.example/ap/users/bob", nil)
	future.Host = "local.example"
	future.Header.Set("Date", time.Now().UTC().Add(6*time.Minute).Format(http.TimeFormat))
	require.NoError(t, SignRequest(future, nil, SignerParams{KeyID: keyID, PrivateKeyPEM: privPEM}))
	_, err = VerifyRequest(future, resolver, NewNonceStore())
	require.ErrorIs(t, err, ErrSignatureExpired)

	// 4. POST omitting digest from signed headers -> ErrInvalidDigest
	noDigest := httptest.NewRequest(http.MethodPost, "https://local.example/ap/inbox", bytes.NewReader(body))
	noDigest.Host = "local.example"
	noDigest.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	signingStr, err := buildSigningString(noDigest, []string{"(request-target)", "host", "date"})
	require.NoError(t, err)
	sum := sha256.Sum256([]byte(signingStr))
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	require.NoError(t, err)
	noDigest.Header.Set("Signature", fmt.Sprintf(`keyId="%s",algorithm="rsa-sha256",headers="(request-target) host date",signature="%s"`, keyID, base64.StdEncoding.EncodeToString(sigBytes)))
	_, err = VerifyRequest(noDigest, resolver, NewNonceStore())
	require.ErrorIs(t, err, ErrInvalidDigest)
}

func TestSignatures_ECDSACurvesIncludingP521(t *testing.T) {
	curves := []struct {
		name  string
		curve elliptic.Curve
		hash  crypto.Hash
		alg   string
	}{
		{"P-256", elliptic.P256(), crypto.SHA256, "hs2019"},
		{"P-384", elliptic.P384(), crypto.SHA384, "hs2019"},
		{"P-521", elliptic.P521(), crypto.SHA512, "hs2019"},
	}

	for _, tc := range curves {
		t.Run(tc.name, func(t *testing.T) {
			priv, err := ecdsa.GenerateKey(tc.curve, rand.Reader)
			require.NoError(t, err)
			actorURL := "https://remote.example/ap/users/ec"
			keyID := actorURL + "#main-key"
			resolver := &stubKeyResolver{
				keysByID: map[string]crypto.PublicKey{keyID: &priv.PublicKey},
				profile:  &model.Profile{URL: &actorURL},
			}

			req := httptest.NewRequest(http.MethodGet, "https://local.example/ap/users/bob", nil)
			req.Host = "local.example"
			req.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
			signingStr, err := buildSigningString(req, []string{"(request-target)", "host", "date"})
			require.NoError(t, err)
			digest := computeHash(tc.hash, []byte(signingStr))
			sig, err := ecdsa.SignASN1(rand.Reader, priv, digest)
			require.NoError(t, err)
			req.Header.Set("Signature", fmt.Sprintf(`keyId="%s",algorithm="%s",headers="(request-target) host date",signature="%s"`, keyID, tc.alg, base64.StdEncoding.EncodeToString(sig)))

			actor, err := VerifyRequest(req, resolver, NewNonceStore())
			require.NoError(t, err)
			assert.Equal(t, actorURL, actor.ActorIRI)
		})
	}
}

func TestSignatures_KeyRotationRefresh(t *testing.T) {
	oldPriv, _ := generateRSAPair(t, 2048)
	newPriv, newPrivPEM := generateRSAPair(t, 2048)

	actorURL := "https://remote.example/ap/users/rot"
	keyID := actorURL + "#main-key"
	staleTime := time.Now().UTC().Add(-10 * time.Minute)
	prof := &model.Profile{URL: &actorURL, PublicKeyFetchedAt: &staleTime}

	var refreshed atomic.Bool
	resolver := &stubKeyResolver{
		fn: func(_ context.Context, _ string, forceRefresh bool) (crypto.PublicKey, *model.Profile, error) {
			if forceRefresh {
				refreshed.Store(true)
				return &newPriv.PublicKey, prof, nil
			}
			return &oldPriv.PublicKey, prof, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "https://local.example/ap/users/bob", nil)
	req.Host = "local.example"
	require.NoError(t, SignRequest(req, nil, SignerParams{KeyID: keyID, PrivateKeyPEM: newPrivPEM}))

	actor, err := VerifyRequest(req, resolver, NewNonceStore())
	require.NoError(t, err)
	assert.True(t, refreshed.Load(), "expected forceRefresh=true on stale cached key mismatch")
	assert.Equal(t, actorURL, actor.ActorIRI)
}

func TestNonceStore_ReplayAndBoundedEviction(t *testing.T) {
	store := NewNonceStore()
	now := time.Now().UTC()

	require.NoError(t, store.CheckAndStore("nonce-1", now))
	require.ErrorIs(t, store.CheckAndStore("nonce-1", now.Add(time.Minute)), ErrReplayNonce)
	require.NoError(t, store.CheckAndStore("nonce-1", now.Add(NonceTTL+time.Second)))

	for i := 0; i < MaxNonceEntries+50; i++ {
		require.NoError(t, store.CheckAndStore(fmt.Sprintf("n-%d", i), now))
	}
	assert.LessOrEqual(t, len(store.entries), MaxNonceEntries)
}

func TestSignatures_RFC9421RequiresCoveredComponents(t *testing.T) {
	priv, _ := generateRSAPair(t, 2048)
	actorURL := "https://remote.example/ap/users/alice"
	keyID := actorURL + "#main-key"
	resolver := &stubKeyResolver{
		keysByID: map[string]crypto.PublicKey{keyID: &priv.PublicKey},
		profile:  &model.Profile{URL: &actorURL},
	}

	body := []byte(`{"type":"Create"}`)
	sum := sha256.Sum256(body)
	digestHdr := "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"

	// Signature that covers NO request components must be rejected even with a valid Content-Digest header.
	weakSigner, err := httpsig.NewSigner(
		httpsig.Key{Algorithm: httpsig.RsaPkcs1v15Sha256, Material: priv},
		httpsig.WithKeyID(keyID),
		httpsig.WithComponents(),
	)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "https://local.example/ap/inbox", bytes.NewReader(body))
	req.Host = "local.example"
	req.Header.Set("Content-Digest", digestHdr)
	sigHeaders, err := weakSigner.Sign(httpsig.MessageFromRequest(req))
	require.NoError(t, err)
	for k, vals := range sigHeaders {
		req.Header.Del(k)
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}

	_, err = VerifyRequest(req, resolver, NewNonceStore())
	require.ErrorIs(t, err, ErrInvalidSignature)

	// Signature covering @method, @authority, @path, and content-digest must succeed.
	strongSigner, err := httpsig.NewSigner(
		httpsig.Key{Algorithm: httpsig.RsaPkcs1v15Sha256, Material: priv},
		httpsig.WithKeyID(keyID),
		httpsig.WithComponents(`"@method"`, `"@authority"`, `"@path"`, `"content-digest"`),
	)
	require.NoError(t, err)

	req2 := httptest.NewRequest(http.MethodPost, "https://local.example/ap/inbox", bytes.NewReader(body))
	req2.Host = "local.example"
	req2.Header.Set("Content-Digest", digestHdr)
	sigHeaders2, err := strongSigner.Sign(httpsig.MessageFromRequest(req2))
	require.NoError(t, err)
	for k, vals := range sigHeaders2 {
		req2.Header.Del(k)
		for _, v := range vals {
			req2.Header.Add(k, v)
		}
	}

	actor, err := VerifyRequest(req2, resolver, NewNonceStore())
	require.NoError(t, err)
	assert.Equal(t, actorURL, actor.ActorIRI)
}
