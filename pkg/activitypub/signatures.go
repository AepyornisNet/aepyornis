package activitypub

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/dadrus/httpsig"
)

var (
	ErrUnsignedRequest  = errors.New("unsigned ActivityPub request")
	ErrSignatureExpired = errors.New("request signature timestamp expired or too far in future")
	ErrInvalidDigest    = errors.New("invalid or missing request Digest")
	ErrInvalidSignature = errors.New("invalid HTTP signature")
	ErrReplayNonce      = errors.New("signature nonce already seen")
)

const (
	MaxSignatureBodyBytes = 1 << 20 // 1 MiB
	MaxClockSkew          = 5 * time.Minute
	NonceTTL              = 10 * time.Minute
	MaxNonceEntries       = 10000
)

// SignerParams holds the key material for signing outbound ActivityPub HTTP requests.
type SignerParams struct {
	KeyID         string
	PrivateKeyPEM string
}

// NonceStore tracks seen RFC 9421 nonces with bounded size and TTL eviction.
type NonceStore struct {
	mu      sync.Mutex
	entries map[string]time.Time
}

func NewNonceStore() *NonceStore {
	return &NonceStore{
		entries: make(map[string]time.Time),
	}
}

// CheckAndStore returns ErrReplayNonce if nonce was seen within NonceTTL.
func (s *NonceStore) CheckAndStore(nonce string, now time.Time) error {
	if s == nil || nonce == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if exp, ok := s.entries[nonce]; ok && now.Before(exp) {
		return ErrReplayNonce
	}

	// Evict expired entries if approaching capacity.
	if len(s.entries) >= MaxNonceEntries {
		for k, exp := range s.entries {
			if !now.Before(exp) {
				delete(s.entries, k)
			}
		}
		// If still at capacity, clear oldest arbitrarily to keep bounded memory.
		for len(s.entries) >= MaxNonceEntries {
			for k := range s.entries {
				delete(s.entries, k)
				break
			}
		}
	}

	s.entries[nonce] = now.Add(NonceTTL)
	return nil
}

// SignRequest signs an outbound HTTP request using draft-cavage rsa-sha256.
// For POST/PUT/PATCH requests, it sets the SHA-256 Digest header and includes it in the signature.
func SignRequest(req *http.Request, body []byte, params SignerParams) error {
	if req == nil {
		return errors.New("request is nil")
	}
	if strings.TrimSpace(params.KeyID) == "" || strings.TrimSpace(params.PrivateKeyPEM) == "" {
		return errors.New("signer keyId and privateKeyPEM are required")
	}

	privKey, err := parseRSAPrivateKey(params.PrivateKeyPEM)
	if err != nil {
		return err
	}

	if req.Header.Get("Date") == "" {
		req.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	}
	if req.Host == "" && req.URL != nil {
		req.Host = req.URL.Host
	}
	if req.Header.Get("Host") == "" && req.Host != "" {
		req.Header.Set("Host", req.Host)
	}

	headers := []string{"(request-target)", "host", "date"}
	method := strings.ToUpper(req.Method)
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
		sum := sha256.Sum256(body)
		digest := "SHA-256=" + base64.StdEncoding.EncodeToString(sum[:])
		req.Header.Set("Digest", digest)
		if req.Header.Get("Content-Type") == "" {
			req.Header.Set("Content-Type", "application/activity+json")
		}
		headers = append(headers, "digest")
	}

	signingString, err := buildSigningString(req, headers)
	if err != nil {
		return err
	}

	sum := sha256.Sum256([]byte(signingString))
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, privKey, crypto.SHA256, sum[:])
	if err != nil {
		return fmt.Errorf("sign request: %w", err)
	}

	sigHeader := fmt.Sprintf(
		`keyId="%s",algorithm="rsa-sha256",headers="%s",signature="%s"`,
		strings.TrimSpace(params.KeyID),
		strings.Join(headers, " "),
		base64.StdEncoding.EncodeToString(sigBytes),
	)
	req.Header.Set("Signature", sigHeader)
	return nil
}

// VerifyRequest reads up to MaxSignatureBodyBytes, restores r.Body, and verifies
// RFC 9421 or draft-cavage HTTP Signatures.
func VerifyRequest(r *http.Request, resolver KeyResolver, nonceStore *NonceStore) (*AuthenticatedActor, error) {
	if r == nil {
		return nil, ErrUnsignedRequest
	}
	if resolver == nil {
		return nil, errors.New("key resolver is required")
	}

	var rawBody []byte
	if r.Body != nil {
		var err error
		rawBody, err = readLimited(r.Body, MaxSignatureBodyBytes)
		_ = r.Body.Close()
		if err != nil {
			return nil, err
		}
		r.Body = io.NopCloser(bytes.NewReader(rawBody))
	}

	sigInput := strings.TrimSpace(r.Header.Get("Signature-Input"))
	sigHeader := strings.TrimSpace(r.Header.Get("Signature"))

	if sigInput != "" && sigHeader != "" {
		actor, err := verifyRFC9421(r, rawBody, resolver, nonceStore)
		if err == nil {
			return actor, nil
		}
		if errors.Is(err, ErrDomainSuspended) || errors.Is(err, ErrReplayNonce) || errors.Is(err, ErrInvalidDigest) {
			return nil, err
		}
		// Fall back to draft-cavage only if Signature header also looks like draft-cavage.
		if !strings.Contains(sigHeader, "keyId=") {
			return nil, err
		}
	}

	if sigHeader == "" || !strings.Contains(sigHeader, "keyId=") {
		return nil, ErrUnsignedRequest
	}

	return verifyDraftCavage(r, rawBody, resolver)
}

func verifyDraftCavage(r *http.Request, rawBody []byte, resolver KeyResolver) (*AuthenticatedActor, error) {
	params, err := parseDraftSignatureHeader(r.Header.Get("Signature"))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}

	if err := checkDateFreshness(r.Header.Get("Date"), time.Now().UTC()); err != nil {
		return nil, err
	}

	if err := checkRequiredDraftHeaders(r, rawBody, params.headers); err != nil {
		return nil, err
	}

	signingString, err := buildSigningString(r, params.headers)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}

	pubKey, prof, err := resolver.ResolveKey(r.Context(), params.keyID, false)
	if err != nil {
		return nil, err
	}

	if vErr := verifyCryptographicSignature(pubKey, params.algorithm, []byte(signingString), params.signature); vErr != nil {
		// Key-rotation retry if cached key is > 5 minutes old (or PublicKeyFetchedAt is nil).
		if prof == nil || prof.PublicKeyFetchedAt == nil || time.Since(*prof.PublicKeyFetchedAt) > MaxClockSkew {
			refreshedKey, refreshedProf, rErr := resolver.ResolveKey(r.Context(), params.keyID, true)
			if rErr == nil {
				if vErr2 := verifyCryptographicSignature(refreshedKey, params.algorithm, []byte(signingString), params.signature); vErr2 == nil {
					prof = refreshedProf
					vErr = nil
				}
			}
		}
		if vErr != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidSignature, vErr)
		}
	}

	actorIRI := ""
	if prof != nil {
		actorIRI = prof.ActorURL()
	}
	return &AuthenticatedActor{
		ActorIRI: actorIRI,
		KeyID:    params.keyID,
		Profile:  prof,
	}, nil
}

type draftSigParams struct {
	keyID     string
	algorithm string
	headers   []string
	signature []byte
}

func parseDraftSignatureHeader(header string) (*draftSigParams, error) {
	parts := splitSignatureParams(header)
	kv := make(map[string]string, len(parts))
	for _, p := range parts {
		idx := strings.IndexByte(p, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(p[:idx])
		v := strings.TrimSpace(p[idx+1:])
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		kv[k] = v
	}

	keyID := strings.TrimSpace(kv["keyId"])
	sigB64 := strings.TrimSpace(kv["signature"])
	if keyID == "" || sigB64 == "" {
		return nil, errors.New("missing keyId or signature")
	}

	sigBytes, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		return nil, fmt.Errorf("invalid base64 signature: %w", err)
	}

	hdrStr := strings.TrimSpace(kv["headers"])
	var hdrs []string
	if hdrStr == "" {
		hdrs = []string{"date"}
	} else {
		for _, h := range strings.Fields(strings.ToLower(hdrStr)) {
			hdrs = append(hdrs, h)
		}
	}

	return &draftSigParams{
		keyID:     keyID,
		algorithm: strings.ToLower(strings.TrimSpace(kv["algorithm"])),
		headers:   hdrs,
		signature: sigBytes,
	}, nil
}

func splitSignatureParams(s string) []string {
	var out []string
	var cur strings.Builder
	inQuotes := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '"' {
			inQuotes = !inQuotes
			cur.WriteByte(ch)
			continue
		}
		if ch == ',' && !inQuotes {
			out = append(out, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func checkDateFreshness(dateHeader string, now time.Time) error {
	trimmed := strings.TrimSpace(dateHeader)
	if trimmed == "" {
		return ErrSignatureExpired
	}
	parsed, err := http.ParseTime(trimmed)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSignatureExpired, err)
	}
	diff := now.Sub(parsed)
	if diff < 0 {
		diff = -diff
	}
	if diff > MaxClockSkew {
		return ErrSignatureExpired
	}
	return nil
}

func checkRequiredDraftHeaders(r *http.Request, rawBody []byte, signedHeaders []string) error {
	has := make(map[string]bool, len(signedHeaders))
	for _, h := range signedHeaders {
		has[strings.ToLower(h)] = true
	}
	if !has["(request-target)"] || !has["host"] || !has["date"] {
		return fmt.Errorf("%w: signature must cover (request-target), host, and date", ErrInvalidSignature)
	}
	method := strings.ToUpper(r.Method)
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
		if !has["digest"] {
			return fmt.Errorf("%w: POST signature must cover digest", ErrInvalidDigest)
		}
		if err := verifySHA256DigestHeader(r.Header.Get("Digest"), rawBody); err != nil {
			return err
		}
	}
	return nil
}

func verifySHA256DigestHeader(digestHeader string, rawBody []byte) error {
	trimmed := strings.TrimSpace(digestHeader)
	if trimmed == "" {
		return ErrInvalidDigest
	}
	sum := sha256.Sum256(rawBody)
	expected := base64.StdEncoding.EncodeToString(sum[:])

	for _, part := range strings.Split(trimmed, ",") {
		part = strings.TrimSpace(part)
		idx := strings.IndexByte(part, '=')
		if idx <= 0 {
			continue
		}
		alg := strings.ToLower(strings.TrimSpace(part[:idx]))
		val := strings.TrimSpace(part[idx+1:])
		if alg == "sha-256" {
			if subtle.ConstantTimeCompare([]byte(val), []byte(expected)) == 1 {
				return nil
			}
			return ErrInvalidDigest
		}
	}
	return ErrInvalidDigest
}

func buildSigningString(r *http.Request, headers []string) (string, error) {
	lines := make([]string, 0, len(headers))
	for _, h := range headers {
		name := strings.ToLower(strings.TrimSpace(h))
		switch name {
		case "(request-target)":
			target := "/"
			if r.URL != nil {
				target = r.URL.RequestURI()
				if target == "" {
					target = "/"
				}
			}
			lines = append(lines, fmt.Sprintf("(request-target): %s %s", strings.ToLower(r.Method), target))
		case "host":
			host := r.Host
			if host == "" {
				host = r.Header.Get("Host")
			}
			if host == "" && r.URL != nil {
				host = r.URL.Host
			}
			lines = append(lines, "host: "+host)
		default:
			vals := r.Header.Values(name)
			if len(vals) == 0 {
				return "", fmt.Errorf("missing signed header %q", name)
			}
			lines = append(lines, name+": "+strings.Join(vals, ", "))
		}
	}
	return strings.Join(lines, "\n"), nil
}

func verifyCryptographicSignature(pubKey crypto.PublicKey, algorithm string, message, sig []byte) error {
	switch k := pubKey.(type) {
	case *rsa.PublicKey:
		hashAlg, err := rsaHashForAlgorithm(algorithm)
		if err != nil {
			return err
		}
		digest := computeHash(hashAlg, message)
		return rsa.VerifyPKCS1v15(k, hashAlg, digest, sig)
	case *ecdsa.PublicKey:
		hashAlg, err := ecdsaHashForAlgorithm(k, algorithm)
		if err != nil {
			return err
		}
		digest := computeHash(hashAlg, message)
		if !ecdsa.VerifyASN1(k, digest, sig) {
			return errors.New("ecdsa signature mismatch")
		}
		return nil
	case ed25519.PublicKey:
		if algorithm != "" && algorithm != "ed25519" && algorithm != "hs2019" {
			return fmt.Errorf("incompatible algorithm %q for ed25519 key", algorithm)
		}
		if !ed25519.Verify(k, message, sig) {
			return errors.New("ed25519 signature mismatch")
		}
		return nil
	default:
		return fmt.Errorf("unsupported public key type %T", pubKey)
	}
}

func rsaHashForAlgorithm(algorithm string) (crypto.Hash, error) {
	switch algorithm {
	case "", "hs2019", "rsa-sha256":
		return crypto.SHA256, nil
	case "rsa-sha512":
		return crypto.SHA512, nil
	default:
		return 0, fmt.Errorf("unsupported RSA signature algorithm %q", algorithm)
	}
}

func ecdsaHashForAlgorithm(k *ecdsa.PublicKey, algorithm string) (crypto.Hash, error) {
	switch algorithm {
	case "ecdsa-sha256":
		return crypto.SHA256, nil
	case "ecdsa-sha384":
		return crypto.SHA384, nil
	case "ecdsa-sha512":
		return crypto.SHA512, nil
	case "", "hs2019":
		bits := k.Curve.Params().BitSize
		switch {
		case bits <= 256:
			return crypto.SHA256, nil
		case bits <= 384:
			return crypto.SHA384, nil
		default:
			return crypto.SHA512, nil
		}
	default:
		return 0, fmt.Errorf("unsupported ECDSA signature algorithm %q", algorithm)
	}
}

func computeHash(alg crypto.Hash, data []byte) []byte {
	var h hash.Hash
	switch alg {
	case crypto.SHA384:
		h = sha512.New384()
	case crypto.SHA512:
		h = sha512.New()
	default:
		h = sha256.New()
	}
	_, _ = h.Write(data)
	return h.Sum(nil)
}

func parseRSAPrivateKey(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemStr)))
	if block == nil {
		return nil, errors.New("invalid PEM private key")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("expected RSA private key, got %T", parsed)
	}
	return rsaKey, nil
}

// --- RFC 9421 adapter using github.com/dadrus/httpsig ---

type rfc9421KeyResolverAdapter struct {
	inner   KeyResolver
	profile *model.Profile
	keyID   string
}

func (a *rfc9421KeyResolverAdapter) ResolveKey(ctx context.Context, info httpsig.SignatureInfo) (httpsig.KeyInfo, error) {
	kid, ok := info.Parameters.KeyID()
	if !ok || strings.TrimSpace(kid) == "" {
		return httpsig.KeyInfo{}, errors.New("missing keyid parameter")
	}
	pub, prof, err := a.inner.ResolveKey(ctx, kid, false)
	if err != nil {
		return httpsig.KeyInfo{}, err
	}
	a.profile = prof
	a.keyID = kid

	alg, err := selectRFCAlgorithm(pub, "")
	if err != nil {
		return httpsig.KeyInfo{}, err
	}
	return httpsig.KeyInfo{Key: httpsig.Key{Algorithm: alg, Material: pub}}, nil
}

func selectRFCAlgorithm(pub crypto.PublicKey, hint httpsig.SignatureAlgorithm) (httpsig.SignatureAlgorithm, error) {
	if hint != "" {
		return hint, nil
	}
	switch k := pub.(type) {
	case *rsa.PublicKey:
		return httpsig.RsaPkcs1v15Sha256, nil
	case *ecdsa.PublicKey:
		bits := k.Curve.Params().BitSize
		switch {
		case bits <= 256:
			return httpsig.EcdsaP256Sha256, nil
		case bits <= 384:
			return httpsig.EcdsaP384Sha384, nil
		default:
			return httpsig.EcdsaP521Sha512, nil
		}
	case ed25519.PublicKey:
		return httpsig.Ed25519, nil
	default:
		return "", fmt.Errorf("unsupported key type %T", pub)
	}
}

func verifyRFC9421(r *http.Request, rawBody []byte, resolver KeyResolver, nonceStore *NonceStore) (*AuthenticatedActor, error) {
	method := strings.ToUpper(r.Method)
	requiredComponents := []string{`"@method"`}
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
		if err := verifyRFCContentDigest(r.Header.Get("Content-Digest"), rawBody); err != nil {
			return nil, err
		}
		requiredComponents = append(requiredComponents, `"content-digest"`)
	}

	adapter := &rfc9421KeyResolverAdapter{inner: resolver}
	verifier, err := httpsig.NewVerifier(
		adapter,
		httpsig.WithComponents(requiredComponents...),
		httpsig.WithValidityTolerance(MaxClockSkew),
		httpsig.WithMaxAge(MaxClockSkew),
		httpsig.WithCreatedTimestamp(true),
		httpsig.WithExpiresTimestamp(false),
		httpsig.WithValidateAllSignatures(),
	)
	if err != nil {
		return nil, err
	}

	result, err := verifier.Verify(httpsig.MessageFromRequest(r))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	if len(result) == 0 {
		return nil, ErrInvalidSignature
	}

	now := time.Now().UTC()
	for _, sig := range result {
		_, hasTargetURI := sig.Components[`"@target-uri"`]
		_, hasAuthority := sig.Components[`"@authority"`]
		_, hasPath := sig.Components[`"@path"`]
		if !hasTargetURI && (!hasAuthority || !hasPath) {
			return nil, fmt.Errorf("%w: RFC 9421 signature must cover @target-uri or both @authority and @path", ErrInvalidSignature)
		}
		if nonce, ok := sig.Parameters.Nonce(); ok {
			if err := nonceStore.CheckAndStore(nonce, now); err != nil {
				return nil, err
			}
		}
	}

	actorIRI := ""
	if adapter.profile != nil {
		actorIRI = adapter.profile.ActorURL()
	}
	return &AuthenticatedActor{
		ActorIRI: actorIRI,
		KeyID:    adapter.keyID,
		Profile:  adapter.profile,
	}, nil
}

func verifyRFCContentDigest(header string, rawBody []byte) error {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return ErrInvalidDigest
	}
	sum := sha256.Sum256(rawBody)
	expected := base64.StdEncoding.EncodeToString(sum[:])

	for _, part := range strings.Split(trimmed, ",") {
		part = strings.TrimSpace(part)
		idx := strings.IndexByte(part, '=')
		if idx <= 0 {
			continue
		}
		alg := strings.ToLower(strings.TrimSpace(part[:idx]))
		val := strings.TrimSpace(part[idx+1:])
		if strings.HasPrefix(val, ":") && strings.HasSuffix(val, ":") && len(val) >= 2 {
			val = val[1 : len(val)-1]
		}
		if alg == "sha-256" {
			if subtle.ConstantTimeCompare([]byte(val), []byte(expected)) == 1 {
				return nil
			}
			return ErrInvalidDigest
		}
	}
	return ErrInvalidDigest
}
