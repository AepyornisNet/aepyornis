package activitypub

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var extraBlockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // "This" network (RFC 1122)
	netip.MustParsePrefix("100.64.0.0/10"),   // Carrier-grade NAT / Tailscale / VPCs (RFC 6598)
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF Protocol Assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
	netip.MustParsePrefix("198.18.0.0/15"),   // Benchmarking (RFC 2544)
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / broadcast
	netip.MustParsePrefix("100::/64"),        // Discard-Only (RFC 6666)
	netip.MustParsePrefix("2001:db8::/32"),   // Documentation
}

var (
	ErrBodyTooLarge     = errors.New("response body exceeds maximum allowed size")
	ErrPrivateIPBlocked = errors.New("target resolves to a private or loopback IP address")
	ErrInvalidURL       = errors.New("invalid or unsupported URL")
)

const (
	DefaultRequestTimeout = 15 * time.Second
	DefaultMaxJSONBytes   = 2 << 20  // 2 MiB
	DefaultMaxMediaBytes  = 25 << 20 // 25 MiB
	maxRedirects          = 5
)

// HTTPClient is an SSRF-safe HTTP client for ActivityPub fetching and delivery.
type HTTPClient struct {
	allowPrivateIPs bool
	userAgent       string
	httpClient      *http.Client
}

// NewHTTPClient creates an HTTPClient that validates schemes, blocks private/loopback IPs
// (unless allowPrivateIPs is true), and pins dialed IPs to prevent DNS rebinding.
func NewHTTPClient(allowPrivateIPs bool, userAgent string) *HTTPClient {
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "Aepyornis/1.0 (+https://joinaepyornis.org)"
	}

	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	c := &HTTPClient{
		allowPrivateIPs: allowPrivateIPs,
		userAgent:       userAgent,
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          50,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return c.dialValidated(ctx, dialer, network, addr)
		},
	}

	c.httpClient = &http.Client{
		Timeout:   DefaultRequestTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			if len(via) > 0 && !strings.EqualFold(via[len(via)-1].URL.Host, req.URL.Host) {
				req.Header.Del("Authorization")
				req.Header.Del("Signature")
				req.Header.Del("Signature-Input")
			}
			return c.validateTargetURL(req.Context(), req.URL)
		},
	}

	return c
}

// StandardClient returns the underlying SSRF-safe *http.Client (with IP-pinning DialContext,
// redirect validation, and timeout) for reuse by other outbound HTTP integrations.
func (c *HTTPClient) StandardClient() *http.Client {
	return c.httpClient
}

func (c *HTTPClient) dialValidated(ctx context.Context, dialer *net.Dialer, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("invalid address %q: %w", addr, err)
	}

	if ip := net.ParseIP(host); ip != nil {
		if !c.allowPrivateIPs && isBlockedIP(ip) {
			return nil, fmt.Errorf("%w: %s", ErrPrivateIPBlocked, ip.String())
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no IP addresses resolved for %q", host)
	}

	var allowedIPs []net.IP
	for _, ipAddr := range ips {
		if !c.allowPrivateIPs && isBlockedIP(ipAddr.IP) {
			return nil, fmt.Errorf("%w: %s (%s)", ErrPrivateIPBlocked, host, ipAddr.IP.String())
		}
		allowedIPs = append(allowedIPs, ipAddr.IP)
	}

	var lastErr error
	for _, ip := range allowedIPs {
		conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	return nil, lastErr
}

func (c *HTTPClient) validateTargetURL(ctx context.Context, u *url.URL) error {
	if u == nil {
		return ErrInvalidURL
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("%w: unsupported scheme %q", ErrInvalidURL, u.Scheme)
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return fmt.Errorf("%w: missing host", ErrInvalidURL)
	}
	if c.allowPrivateIPs {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return fmt.Errorf("%w: %s", ErrPrivateIPBlocked, ip.String())
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return err
	}
	for _, ipAddr := range ips {
		if isBlockedIP(ipAddr.IP) {
			return fmt.Errorf("%w: %s (%s)", ErrPrivateIPBlocked, host, ipAddr.IP.String())
		}
	}
	return nil
}

// ValidatePublicURL validates that rawURL uses an allowed scheme (https only when requireHTTPS
// is true, otherwise http/https) and does not resolve to a blocked private/internal IP.
func ValidatePublicURL(ctx context.Context, rawURL string, allowPrivateIPs bool, requireHTTPS bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed == nil {
		return nil, ErrInvalidURL
	}
	if err := validateURLScheme(parsed.Scheme, requireHTTPS); err != nil {
		return nil, err
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return nil, fmt.Errorf("%w: missing host", ErrInvalidURL)
	}
	if !allowPrivateIPs {
		if err := validatePublicHost(ctx, host); err != nil {
			return nil, err
		}
	}
	return parsed, nil
}

func validateURLScheme(rawScheme string, requireHTTPS bool) error {
	scheme := strings.ToLower(strings.TrimSpace(rawScheme))
	if requireHTTPS {
		if scheme != "https" {
			return fmt.Errorf("%w: https scheme required", ErrInvalidURL)
		}
		return nil
	}
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("%w: unsupported scheme %q", ErrInvalidURL, rawScheme)
	}
	return nil
}

func validatePublicHost(ctx context.Context, host string) error {
	lowerHost := strings.ToLower(host)
	if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
		return fmt.Errorf("%w: %s", ErrPrivateIPBlocked, host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if IsBlockedIP(ip) {
			return fmt.Errorf("%w: %s", ErrPrivateIPBlocked, ip.String())
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return err
	}
	if len(ips) == 0 {
		return fmt.Errorf("no IP addresses resolved for %q", host)
	}
	for _, ipAddr := range ips {
		if IsBlockedIP(ipAddr.IP) {
			return fmt.Errorf("%w: %s (%s)", ErrPrivateIPBlocked, host, ipAddr.IP.String())
		}
	}
	return nil
}

// IsBlockedIP reports whether ip belongs to loopback, private, link-local, multicast,
// CGNAT (100.64.0.0/10), or other non-public/reserved address spaces.
func IsBlockedIP(ip net.IP) bool {
	return isBlockedIP(ip)
}

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() {
		return true
	}
	for _, prefix := range extraBlockedPrefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// GetJSON fetches JSON/ActivityPub content with a strict maximum body size.
func (c *HTTPClient) GetJSON(ctx context.Context, rawURL, acceptHeader string, maxBytes int64, signer *SignerParams) ([]byte, int, http.Header, error) {
	if acceptHeader == "" {
		acceptHeader = `application/activity+json, application/ld+json; profile="https://www.w3.org/ns/activitystreams", application/json`
	}
	body, _, status, hdrs, err := c.doGet(ctx, rawURL, acceptHeader, maxBytes, signer)
	return body, status, hdrs, err
}

// GetBytes fetches arbitrary bytes (e.g. FIT/GPX enclosures) with a strict maximum body size.
func (c *HTTPClient) GetBytes(ctx context.Context, rawURL, acceptHeader string, maxBytes int64, signer *SignerParams) ([]byte, string, int, error) {
	if acceptHeader == "" {
		acceptHeader = "*/*"
	}
	body, contentType, status, _, err := c.doGet(ctx, rawURL, acceptHeader, maxBytes, signer)
	return body, contentType, status, err
}

func (c *HTTPClient) doGet(ctx context.Context, rawURL, acceptHeader string, maxBytes int64, signer *SignerParams) ([]byte, string, int, http.Header, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, "", 0, nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if err := c.validateTargetURL(ctx, parsed); err != nil {
		return nil, "", 0, nil, err
	}

	//nolint:gosec // URL validated by c.validateTargetURL SSRF-safe checks above
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, "", 0, nil, err
	}
	req.Header.Set("Accept", acceptHeader)
	req.Header.Set("User-Agent", c.userAgent)

	if signer != nil && signer.PrivateKeyPEM != "" && signer.KeyID != "" {
		if err := SignRequest(req, nil, *signer); err != nil {
			return nil, "", 0, nil, err
		}
	}

	//nolint:gosec // HTTP client uses SSRF-safe dialer configured on NewHTTPClient
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if maxBytes <= 0 {
		maxBytes = DefaultMaxJSONBytes
	}
	data, err := readLimited(resp.Body, maxBytes)
	if err != nil {
		return nil, resp.Header.Get("Content-Type"), resp.StatusCode, resp.Header, err
	}
	return data, resp.Header.Get("Content-Type"), resp.StatusCode, resp.Header, nil
}

// PostSignedActivity sends a signed ActivityPub POST to a remote inbox.
func (c *HTTPClient) PostSignedActivity(ctx context.Context, inboxURL string, body []byte, signer SignerParams) (int, []byte, error) {
	parsed, err := url.Parse(strings.TrimSpace(inboxURL))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if err := c.validateTargetURL(ctx, parsed); err != nil {
		return 0, nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, parsed.String(), bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/activity+json")
	req.Header.Set("Accept", "application/activity+json, application/json")
	req.Header.Set("User-Agent", c.userAgent)

	if err := SignRequest(req, body, signer); err != nil {
		return 0, nil, err
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, _ := readLimited(resp.Body, 4096)
	return resp.StatusCode, respBody, nil
}

func readLimited(r io.Reader, maxBytes int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrBodyTooLarge
	}
	return data, nil
}
