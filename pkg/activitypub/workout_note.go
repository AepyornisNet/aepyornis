package activitypub

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/google/uuid"
)

// AudienceForWorkout returns the ActivityStreams `to` and `cc` lists for a workout visibility.
func AudienceForWorkout(actorIRI string, vis model.WorkoutVisibility) (to []string, cc []string) {
	followersIRI := strings.TrimRight(actorIRI, "/") + "/followers"
	switch vis {
	case model.WorkoutVisibilityPublic:
		return []string{PublicCollectionIRI}, []string{followersIRI}
	case model.WorkoutVisibilityFollowers:
		return []string{followersIRI}, []string{}
	default:
		return []string{}, []string{}
	}
}

// BuildWorkoutNote constructs a metric-redacted ActivityPub Note representing a workout.
//
//nolint:gocyclo // builds redacted ActivityPub Note payload with attachments and metric metadata
func BuildWorkoutNote(
	cfg OriginConfig,
	user *model.User,
	w *model.Workout,
	publicUUID uuid.UUID,
	audience model.WorkoutVisibility,
	hasRouteImage bool,
) map[string]any {
	actorIRI := cfg.LocalActorIRI(user.Profile.Username)
	itemIRI := cfg.LocalOutboxItemIRI(user.Profile.Username, publicUUID)
	workoutURL := fmt.Sprintf("%s/workouts/%d", cfg.Origin(), w.ID)
	if w.PublicUUID != uuid.Nil {
		workoutURL = fmt.Sprintf("%s/workouts/%s", cfg.Origin(), w.PublicUUID.String())
	}
	to, cc := AudienceForWorkout(actorIRI, audience)

	textSummary := WorkoutNoteContentForAudience(w, audience)
	contentHTML := fmt.Sprintf("<p>%s</p>", strings.ReplaceAll(html.EscapeString(textSummary), "\n", "<br>"))
	contentHTML += fmt.Sprintf(`<p><a href="%s">%s</a></p>`, html.EscapeString(workoutURL), html.EscapeString(workoutURL))

	var attachments AttachmentArray
	if hasRouteImage {
		attachments = append(attachments, Attachment{
			Type:      "Image",
			MediaType: "image/png",
			URL:       itemIRI + "/route-image",
			Name:      w.Name + " route preview",
		})
	}
	for _, att := range w.Attachments {
		if att.Kind != model.WorkoutAttachmentKindImage || att.ID == 0 {
			continue
		}
		ct := strings.TrimSpace(att.ContentType)
		if ct == "" {
			ct = "image/jpeg"
		}
		name := strings.TrimSpace(att.Filename)
		if name == "" {
			name = w.Name + " photo"
		}
		attachments = append(attachments, Attachment{
			Type:      "Image",
			MediaType: ct,
			URL:       fmt.Sprintf("%s/attachments/%d", itemIRI, att.ID),
			Name:      name,
		})
	}

	fitURL := ""
	if w.Data != nil || len(w.Records) > 0 || w.Stats != nil {
		fitURL = itemIRI + "/fit"
		attachments = append(attachments, Attachment{
			Type:      "Document",
			MediaType: FitMIMEType,
			URL:       fitURL,
			Name:      WorkoutFITFilename(w),
		})
	}

	published := w.Date.UTC()
	if published.IsZero() {
		published = time.Now().UTC()
	}

	note := map[string]any{
		"@context":     WorkoutNoteContext(),
		"id":           itemIRI,
		"type":         "Note",
		"attributedTo": actorIRI,
		"published":    published.Format(time.RFC3339),
		"url":          workoutURL,
		"name":         w.Name,
		"content":      contentHTML,
		"to":           to,
		"cc":           cc,
		"attachment":   attachments,
		"replies": map[string]any{
			"id":    itemIRI + "/replies",
			"type":  "OrderedCollection",
			"first": itemIRI + "/replies?page=1",
		},
		"aepy:workoutType":   string(w.Type),
		"aepy:totalDistance": w.TotalDistance,
		"aepy:totalDuration": w.TotalDuration.Seconds(),
	}

	if fitURL != "" {
		note["workoutFitFile"] = fitURL
	}
	if notes := strings.TrimSpace(w.Notes); notes != "" {
		note["aepy:notes"] = notes
	}
	if w.SubType != "" {
		note["aepy:workoutSubType"] = w.SubType
	}
	if !w.DateEnd.IsZero() {
		note["aepy:dateEnd"] = w.DateEnd.UTC().Format(time.RFC3339)
	}

	prefs := w.EffectiveMetricPreferences()
	if prefs.VisibleForAudience(model.MetricSpeed, audience) && w.Stats != nil {
		note["aepy:averageSpeed"] = w.Stats.AverageSpeed
		note["aepy:maxSpeed"] = w.Stats.MaxSpeed
	}
	if prefs.VisibleForAudience(model.MetricElevation, audience) && w.Stats != nil {
		note["aepy:totalUp"] = w.Stats.TotalUp
		note["aepy:totalDown"] = w.Stats.TotalDown
		note["aepy:minElevation"] = w.Stats.MinElevation
		note["aepy:maxElevation"] = w.Stats.MaxElevation
	}
	if prefs.VisibleForAudience(model.MetricHeartRate, audience) && w.Stats != nil {
		note["aepy:averageHeartRate"] = w.Stats.AverageHeartRate
		note["aepy:maxHeartRate"] = w.Stats.MaxHeartRate
	}
	if prefs.VisibleForAudience(model.MetricCadence, audience) && w.Stats != nil {
		note["aepy:averageCadence"] = w.Stats.AverageCadence
		note["aepy:maxCadence"] = w.Stats.MaxCadence
	}
	if prefs.VisibleForAudience(model.MetricPower, audience) && w.Stats != nil {
		note["aepy:averagePower"] = w.Stats.AveragePower
		note["aepy:maxPower"] = w.Stats.MaxPower
	}
	if w.Data != nil && strings.TrimSpace(w.Data.AddressString) != "" {
		note["aepy:location"] = w.Data.AddressString
	}

	return note
}

// RemoteWorkoutMeta holds parsed metadata from an inbound ActivityPub Workout Note.
type RemoteWorkoutMeta struct {
	ObjectID      string
	AttributedTo  string
	URL           string
	Name          string
	Content       string
	Notes         string
	Published     time.Time
	FitURL        string
	RouteImageURL string
	ImageURLs     []string
	WorkoutType   string
	TotalDistance float64
	TotalDuration time.Duration
	Location      string
	To            []string
	CC            []string
}

// ParseRemoteWorkoutNote parses a Note JSON payload and returns (meta, true) ONLY if
// it explicitly represents a workout (FIT attachment, workoutFitFile, or aepy:workoutType).
func ParseRemoteWorkoutNote(rawJSON []byte) (*RemoteWorkoutMeta, bool) { //nolint:gocyclo // parses workout note metadata, FIT attachment, route image, and user photos
	var raw struct {
		ID             string          `json:"id"`
		Type           string          `json:"type"`
		AttributedTo   json.RawMessage `json:"attributedTo"`
		URL            string          `json:"url"`
		Name           string          `json:"name"`
		Content        string          `json:"content"`
		Published      string          `json:"published"`
		Attachment     json.RawMessage `json:"attachment"`
		WorkoutFitFile string          `json:"workoutFitFile"`
		To             []string        `json:"to"`
		CC             []string        `json:"cc"`
		WorkoutType    string          `json:"aepy:workoutType"`
		Notes          string          `json:"aepy:notes"`
		TotalDistance  float64         `json:"aepy:totalDistance"`
		TotalDuration  float64         `json:"aepy:totalDuration"`
		Location       string          `json:"aepy:location"`
	}
	if err := json.Unmarshal(rawJSON, &raw); err != nil {
		return nil, false
	}
	if strings.TrimSpace(raw.ID) == "" || (raw.Type != "" && raw.Type != "Note") {
		return nil, false
	}

	fitURL := strings.TrimSpace(raw.WorkoutFitFile)
	routeImageURL := ""
	var imageURLs []string
	atts, _ := ParseAttachments(raw.Attachment)
	for _, att := range atts {
		mediaType := strings.ToLower(strings.TrimSpace(att.MediaType))
		attURL := strings.TrimSpace(att.URL)
		if attURL == "" {
			continue
		}
		if strings.EqualFold(mediaType, FitMIMEType) {
			if fitURL == "" {
				fitURL = attURL
			}
			continue
		}
		if strings.EqualFold(strings.TrimSpace(att.Type), "Image") || strings.HasPrefix(mediaType, "image/") {
			attName := strings.ToLower(strings.TrimSpace(att.Name))
			if routeImageURL == "" && (strings.HasSuffix(strings.ToLower(attURL), "/route-image") || strings.HasSuffix(attName, "route preview")) {
				routeImageURL = attURL
				continue
			}
			if len(imageURLs) < 10 {
				imageURLs = append(imageURLs, attURL)
			}
		}
	}
	if routeImageURL == "" && len(imageURLs) > 0 && strings.Contains(strings.ToLower(imageURLs[0]), "route") {
		routeImageURL = imageURLs[0]
		imageURLs = imageURLs[1:]
	}

	isWorkout := fitURL != "" || strings.TrimSpace(raw.WorkoutType) != ""
	if !isWorkout {
		return nil, false
	}

	pub := time.Now().UTC()
	if strings.TrimSpace(raw.Published) != "" {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.Published)); err == nil {
			pub = t.UTC()
		}
	}

	return &RemoteWorkoutMeta{
		ObjectID:      strings.TrimSpace(raw.ID),
		AttributedTo:  extractAttributedTo(raw.AttributedTo),
		URL:           strings.TrimSpace(raw.URL),
		Name:          strings.TrimSpace(raw.Name),
		Content:       raw.Content,
		Notes:         strings.TrimSpace(raw.Notes),
		Published:     pub,
		FitURL:        fitURL,
		RouteImageURL: routeImageURL,
		ImageURLs:     imageURLs,
		WorkoutType:   strings.TrimSpace(raw.WorkoutType),
		TotalDistance: raw.TotalDistance,
		TotalDuration: time.Duration(raw.TotalDuration * float64(time.Second)),
		Location:      strings.TrimSpace(raw.Location),
		To:            raw.To,
		CC:            raw.CC,
	}, true
}

func extractAttributedTo(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return strings.TrimSpace(s)
		}
		return ""
	}
	var obj struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.ID)
	}
	return ""
}
