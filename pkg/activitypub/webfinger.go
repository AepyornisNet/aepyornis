package activitypub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

type webFingerResponse struct {
	Subject string   `json:"subject"`
	Aliases []string `json:"aliases,omitempty"`
	Links   []struct {
		Rel  string `json:"rel"`
		Type string `json:"type"`
		Href string `json:"href"`
	} `json:"links"`
}

// FetchWebFinger queries a remote instance's WebFinger endpoint and returns the ActivityPub actor IRI.
func FetchWebFinger(ctx context.Context, client *HTTPClient, username, domain string) (string, error) {
	if client == nil {
		return "", errors.New("http client is required")
	}
	u := strings.TrimSpace(username)
	d := strings.ToLower(strings.TrimSpace(domain))
	if u == "" || d == "" {
		return "", ErrInvalidActorHandle
	}

	scheme := "https"
	if strings.HasPrefix(d, "localhost") || strings.HasPrefix(d, "127.0.0.1") || strings.HasPrefix(d, "[::1]") {
		scheme = "http"
	}
	resource := url.QueryEscape(fmt.Sprintf("acct:%s@%s", u, d))
	wfURL := fmt.Sprintf("%s://%s/.well-known/webfinger?resource=%s", scheme, d, resource)

	body, status, _, err := client.GetJSON(ctx, wfURL, "application/jrd+json, application/json", DefaultMaxJSONBytes, nil)
	if err != nil {
		return "", err
	}
	if status < 200 || status >= 300 {
		return "", fmt.Errorf("webfinger %s returned status %d", wfURL, status)
	}

	var wf webFingerResponse
	if err := json.Unmarshal(body, &wf); err != nil {
		return "", fmt.Errorf("parse webfinger response: %w", err)
	}

	for _, l := range wf.Links {
		if l.Rel != "self" {
			continue
		}
		if strings.Contains(l.Type, "activity+json") || strings.Contains(l.Type, "ld+json") {
			if href := strings.TrimSpace(l.Href); href != "" {
				return href, nil
			}
		}
	}

	return "", fmt.Errorf("no ActivityPub self link found in webfinger for %s@%s", u, d)
}
