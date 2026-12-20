package activitypub

import (
	"encoding/json"
	"strings"
)

// Attachment represents an ActivityStreams Document/Image attachment on a Note.
type Attachment struct {
	Type      string `json:"type"`
	MediaType string `json:"mediaType,omitempty"`
	URL       string `json:"url"`
	Name      string `json:"name,omitempty"`
}

// AttachmentArray always marshals as a JSON array [...] (never null or a single object),
// matching Wanderer's ActivityPubAttachmentArray expectation.
type AttachmentArray []Attachment

func (a AttachmentArray) MarshalJSON() ([]byte, error) {
	if a == nil {
		return []byte("[]"), nil
	}
	type alias []Attachment
	return json.Marshal(alias(a))
}

// ParseAttachments parses an ActivityStreams attachment field that may be either
// a JSON array of attachments or a single JSON attachment object.
func ParseAttachments(raw json.RawMessage) ([]Attachment, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []Attachment
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		return list, nil
	}
	var single Attachment
	if err := json.Unmarshal(raw, &single); err != nil {
		return nil, err
	}
	return []Attachment{single}, nil
}
