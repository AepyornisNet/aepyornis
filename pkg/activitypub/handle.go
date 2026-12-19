package activitypub

import (
	"errors"
	"net/url"
	"strings"
)

var ErrInvalidActorHandle = errors.New("invalid actor handle")

// ParseActorHandle parses Fediverse handles and actor IRIs into (username, domain).
// Supported inputs:
//   - alice@example.com
//   - @alice@example.com
//   - acct:alice@example.com
//   - alice (returns domain="")
//   - https://example.com/ap/users/alice
//   - https://example.com/users/alice
//   - https://example.com/@alice
//   - https://example.com/api/v1/activitypub/user/alice
func ParseActorHandle(input string) (string, string, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return "", "", ErrInvalidActorHandle
	}

	raw = strings.TrimPrefix(raw, "acct:")
	raw = strings.TrimPrefix(raw, "@")

	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		parsed, err := url.Parse(raw)
		if err != nil || strings.TrimSpace(parsed.Host) == "" {
			return "", "", ErrInvalidActorHandle
		}
		username := extractUsernameFromPath(parsed.Path)
		if username == "" {
			return "", "", ErrInvalidActorHandle
		}
		return username, strings.ToLower(strings.TrimSpace(parsed.Host)), nil
	}

	if strings.Contains(raw, "@") {
		parts := strings.Split(raw, "@")
		if len(parts) != 2 {
			return "", "", ErrInvalidActorHandle
		}
		username := strings.TrimSpace(parts[0])
		domain := strings.ToLower(strings.TrimSpace(parts[1]))
		if username == "" || domain == "" {
			return "", "", ErrInvalidActorHandle
		}
		return username, domain, nil
	}

	if strings.ContainsAny(raw, "/\\ \t\n") {
		return "", "", ErrInvalidActorHandle
	}
	return raw, "", nil
}

func extractUsernameFromPath(p string) string {
	trimmed := strings.Trim(strings.TrimSpace(p), "/")
	if trimmed == "" {
		return ""
	}
	segs := strings.Split(trimmed, "/")
	// Check known path shapes:
	// /ap/users/<name>, /users/<name>, /api/v1/activitypub/user/<name>, /api/v1/user/<name>, /@<name>
	last := strings.TrimPrefix(segs[len(segs)-1], "@")
	return strings.TrimSpace(last)
}
