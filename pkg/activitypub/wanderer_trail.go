package activitypub

import (
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/templatehelpers"
)

const WandererGPXMimeType = "application/xml+gpx"

var mentionPattern = regexp.MustCompile(`@([a-zA-Z0-9._-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,})`)

type TrailLocation struct {
	Type      string  `json:"type"`
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type TrailTag struct {
	Type    string `json:"type"`
	Name    string `json:"name,omitempty"`
	Content string `json:"content,omitempty"`
	Href    string `json:"href,omitempty"`
}

// BuildWandererTrailNote builds a Wanderer-compatible ActivityPub Note for a RouteSegment.
//
//nolint:gocyclo // maps RouteSegment fields to Wanderer-compatible ActivityPub Note attachments and tags
func BuildWandererTrailNote(cfg OriginConfig, owner *model.User, rs *model.RouteSegment, to, cc []string) map[string]any {
	actorIRI := cfg.LocalActorIRI(owner.Profile.Username)
	trailIRI := cfg.LocalTrailIRI(rs.PublicUUID)
	webURL := fmt.Sprintf("%s/route-segments/%d", cfg.Origin(), rs.ID)

	desc := strings.TrimSpace(rs.Description)
	if desc == "" {
		desc = strings.TrimSpace(rs.Notes)
	}
	contentHTML := fmt.Sprintf("<h1>%s</h1>", html.EscapeString(rs.Name))
	if desc != "" {
		contentHTML += fmt.Sprintf("<p>%s</p>", strings.ReplaceAll(html.EscapeString(desc), "\n", "<br>"))
	}
	contentHTML += fmt.Sprintf(`<p><a href="%s">%s</a></p>`, html.EscapeString(webURL), html.EscapeString(webURL))

	lat, lng := rs.Center.Lat, rs.Center.Lng
	if lat == 0 && lng == 0 && len(rs.Points.Points) > 0 {
		lat = rs.Points.Points[0].Lat
		lng = rs.Points.Points[0].Lng
	}
	placeName := strings.TrimSpace(rs.AddressString)
	if placeName == "" {
		placeName = rs.Name
	}

	var attachments AttachmentArray
	if len(rs.CoverImage) > 0 {
		ct := rs.CoverImageContentType
		if ct == "" {
			ct = "image/png"
		}
		attachments = append(attachments, Attachment{
			Type:      "Image",
			MediaType: ct,
			URL:       cfg.LocalTrailFileURL(rs.PublicUUID, "preview.png"),
		})
	}
	if len(rs.Content) > 0 {
		attachments = append(attachments, Attachment{
			Type:      "Document",
			MediaType: WandererGPXMimeType,
			URL:       cfg.LocalTrailFileURL(rs.PublicUUID, safeGPXFilename(rs)),
			Name:      safeGPXFilename(rs),
		})
	}

	tags := []TrailTag{
		{Type: "Note", Name: "category", Content: CategoryToWanderer(rs.Category)},
	}
	if strings.TrimSpace(rs.Subcategory) != "" {
		tags = append(tags, TrailTag{Type: "Note", Name: "subcategory", Content: strings.TrimSpace(rs.Subcategory)})
	}
	if rs.Difficulty != "" {
		tags = append(tags, TrailTag{Type: "Note", Name: "difficulty", Content: string(rs.Difficulty)})
	}
	tags = append(tags,
		TrailTag{Type: "Note", Name: "elevation_gain", Content: fmt.Sprintf("%.2fm", rs.TotalUp)},
		TrailTag{Type: "Note", Name: "elevation_loss", Content: fmt.Sprintf("%.2fm", rs.TotalDown)},
		TrailTag{Type: "Note", Name: "distance", Content: fmt.Sprintf("%.2fm", rs.TotalDistance)},
		TrailTag{Type: "Note", Name: "duration", Content: fmt.Sprintf("%.1fm", rs.EstimatedDuration)},
	)
	for _, t := range rs.Tags {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			tags = append(tags, TrailTag{Type: "Note", Name: "tag", Content: trimmed})
		}
	}

	for _, m := range mentionPattern.FindAllStringSubmatch(rs.Description+"\n"+rs.Notes, -1) {
		if len(m) >= 2 {
			tags = append(tags, TrailTag{Type: "Mention", Name: "@" + m[1], Href: "acct:" + m[1]})
		}
	}

	published := rs.CreatedAt.UTC()
	if published.IsZero() {
		published = time.Now().UTC()
	}
	if to == nil {
		to = []string{}
	}
	if cc == nil {
		cc = []string{}
	}

	return map[string]any{
		"@context":     []string{ActivityStreamsContextURI},
		"id":           trailIRI,
		"type":         "Note",
		"name":         rs.Name,
		"content":      contentHTML,
		"attributedTo": actorIRI,
		"url":          webURL,
		"published":    published.Format(time.RFC3339),
		"startTime":    published.Format(time.RFC3339),
		"to":           to,
		"cc":           cc,
		"location": TrailLocation{
			Type:      "Place",
			Name:      placeName,
			Latitude:  lat,
			Longitude: lng,
		},
		"attachment": attachments,
		"tag":        tags,
	}
}

func safeGPXFilename(rs *model.RouteSegment) string {
	fn := strings.TrimSpace(rs.Filename)
	if fn == "" {
		fn = rs.PublicUUID.String() + ".gpx"
	}
	fn = strings.ReplaceAll(fn, "/", "_")
	fn = strings.ReplaceAll(fn, " ", "_")
	if !strings.HasSuffix(strings.ToLower(fn), ".gpx") {
		fn += ".gpx"
	}
	return fn
}

// RemoteTrailMeta holds parsed fields from an inbound Wanderer-compatible Trail Note.
type RemoteTrailMeta struct {
	ObjectID      string
	AttributedTo  string
	Name          string
	Content       string
	URL           string
	Published     time.Time
	StartTime     time.Time
	Location      *TrailLocation
	GPXURL        string
	ImageURL      string
	Category      string
	Subcategory   string
	Difficulty    string
	ElevationGain float64
	ElevationLoss float64
	Distance      float64
	Duration      float64
	Tags          []string
	To            []string
	CC            []string
}

// ParseWandererTrailNote parses a Trail Note JSON payload, returning (_, false) for non-trail Notes or replies.
//
//nolint:gocyclo // parses Wanderer-compatible ActivityPub Note attachments, tags, and location fields
func ParseWandererTrailNote(rawJSON []byte) (*RemoteTrailMeta, bool) {
	var raw struct {
		ID           string          `json:"id"`
		Type         string          `json:"type"`
		AttributedTo json.RawMessage `json:"attributedTo"`
		InReplyTo    json.RawMessage `json:"inReplyTo"`
		Name         string          `json:"name"`
		Content      string          `json:"content"`
		URL          string          `json:"url"`
		Published    string          `json:"published"`
		StartTime    string          `json:"startTime"`
		To           []string        `json:"to"`
		CC           []string        `json:"cc"`
		Location     *TrailLocation  `json:"location"`
		Attachment   json.RawMessage `json:"attachment"`
		Tag          []TrailTag      `json:"tag"`
	}
	if err := json.Unmarshal(rawJSON, &raw); err != nil {
		return nil, false
	}
	if strings.TrimSpace(raw.ID) == "" || (raw.Type != "" && raw.Type != "Note") {
		return nil, false
	}
	if strings.TrimSpace(extractAttributedTo(raw.InReplyTo)) != "" {
		return nil, false
	}

	atts, _ := ParseAttachments(raw.Attachment)
	var gpxURL, imgURL string
	for _, att := range atts {
		mt := strings.ToLower(strings.TrimSpace(att.MediaType))
		if (mt == WandererGPXMimeType || mt == "application/gpx+xml") && strings.TrimSpace(att.URL) != "" {
			if gpxURL == "" {
				gpxURL = strings.TrimSpace(att.URL)
			}
		} else if (strings.EqualFold(att.Type, "Image") || strings.HasPrefix(mt, "image/")) && strings.TrimSpace(att.URL) != "" {
			if imgURL == "" {
				imgURL = strings.TrimSpace(att.URL)
			}
		}
	}

	isTrailPath := false
	if parsedURL, err := url.Parse(strings.TrimSpace(raw.ID)); err == nil {
		isTrailPath = strings.Contains(parsedURL.Path, "/api/v1/trail/")
	}
	hasPlace := raw.Location != nil && strings.EqualFold(raw.Location.Type, "Place")

	if gpxURL == "" && !(isTrailPath && hasPlace) {
		return nil, false
	}

	meta := &RemoteTrailMeta{
		ObjectID:     strings.TrimSpace(raw.ID),
		AttributedTo: extractAttributedTo(raw.AttributedTo),
		Name:         strings.TrimSpace(raw.Name),
		Content:      templatehelpers.SanitizeReplyHTML(raw.Content),
		URL:          strings.TrimSpace(raw.URL),
		Location:     raw.Location,
		GPXURL:       gpxURL,
		ImageURL:     imgURL,
		To:           raw.To,
		CC:           raw.CC,
	}
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.Published)); err == nil {
		meta.Published = t.UTC()
	} else {
		meta.Published = time.Now().UTC()
	}
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.StartTime)); err == nil {
		meta.StartTime = t.UTC()
	}

	for _, tg := range raw.Tag {
		switch strings.ToLower(strings.TrimSpace(tg.Name)) {
		case "category":
			meta.Category = strings.TrimSpace(tg.Content)
		case "subcategory":
			meta.Subcategory = strings.TrimSpace(tg.Content)
		case "difficulty":
			meta.Difficulty = strings.TrimSpace(tg.Content)
		case "elevation_gain":
			meta.ElevationGain = parseTagMeasure(tg.Content)
		case "elevation_loss":
			meta.ElevationLoss = parseTagMeasure(tg.Content)
		case "distance":
			meta.Distance = parseTagMeasure(tg.Content)
		case "duration":
			meta.Duration = parseTagMeasure(tg.Content)
		case "tag":
			if val := strings.TrimSpace(tg.Content); val != "" {
				meta.Tags = append(meta.Tags, val)
			}
		}
	}

	return meta, true
}

func parseTagMeasure(raw string) float64 {
	s := strings.TrimSpace(raw)
	s = strings.TrimSuffix(s, "m")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}
