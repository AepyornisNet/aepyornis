package activitypub

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// OriginConfig holds the parameters needed to build canonical instance IRIs.
type OriginConfig struct {
	Host           string
	WebRoot        string
	FallbackHost   string
	FallbackScheme string
}

// Origin returns the canonical scheme + host + webRoot prefix without a trailing slash.
func (c OriginConfig) Origin() string {
	host := strings.TrimSpace(c.Host)
	scheme := "https"
	if host == "" {
		host = strings.TrimSpace(c.FallbackHost)
		if strings.TrimSpace(c.FallbackScheme) != "" {
			scheme = strings.TrimSpace(c.FallbackScheme)
		}
	}
	if strings.HasPrefix(host, "http://") || strings.HasPrefix(host, "https://") {
		base := strings.TrimRight(host, "/")
		return appendWebRoot(base, c.WebRoot)
	}
	if strings.HasPrefix(strings.ToLower(host), "localhost") || strings.HasPrefix(host, "127.0.0.1") || strings.HasPrefix(host, "[::1]") {
		if strings.TrimSpace(c.FallbackScheme) != "" {
			scheme = strings.TrimSpace(c.FallbackScheme)
		} else {
			scheme = "http"
		}
	}
	base := fmt.Sprintf("%s://%s", scheme, strings.TrimRight(host, "/"))
	return appendWebRoot(base, c.WebRoot)
}

func appendWebRoot(base, webRoot string) string {
	wr := strings.Trim(strings.TrimSpace(webRoot), "/")
	if wr == "" {
		return base
	}
	return base + "/" + wr
}

func (c OriginConfig) LocalActorIRI(username string) string {
	return fmt.Sprintf("%s/ap/users/%s", c.Origin(), strings.TrimSpace(username))
}

func (c OriginConfig) LocalSharedInboxIRI() string {
	return fmt.Sprintf("%s/ap/inbox", c.Origin())
}

func (c OriginConfig) LocalProfileURL(username string) string {
	return fmt.Sprintf("%s/profile/%s", c.Origin(), strings.TrimSpace(username))
}

func (c OriginConfig) LocalOutboxItemIRI(username string, publicUUID uuid.UUID) string {
	return fmt.Sprintf("%s/ap/users/%s/outbox/%s", c.Origin(), strings.TrimSpace(username), publicUUID.String())
}

func (c OriginConfig) LocalTrailIRI(publicUUID uuid.UUID) string {
	return fmt.Sprintf("%s/api/v1/trail/%s", c.Origin(), publicUUID.String())
}

func (c OriginConfig) LocalTrailAPIRI(publicUUID uuid.UUID) string {
	return fmt.Sprintf("%s/api/v1/activitypub/trail/%s", c.Origin(), publicUUID.String())
}

func (c OriginConfig) LocalTrailFileURL(publicUUID uuid.UUID, filename string) string {
	return fmt.Sprintf("%s/api/v1/files/trails/%s/%s", c.Origin(), publicUUID.String(), strings.TrimSpace(filename))
}
