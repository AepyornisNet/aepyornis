package model

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"math"
	"path/filepath"
	"strings"

	"github.com/codingsince1985/geo-golang"
	"github.com/google/uuid"
	"github.com/restayway/gogis"
	"github.com/tkrajina/gpxgo/gpx"
)

type RouteSegmentDifficulty string

const (
	RouteSegmentDifficultyEasy      RouteSegmentDifficulty = "easy"
	RouteSegmentDifficultyModerate  RouteSegmentDifficulty = "moderate"
	RouteSegmentDifficultyDifficult RouteSegmentDifficulty = "difficult"
)

func (d RouteSegmentDifficulty) IsValid() bool {
	switch d {
	case "", RouteSegmentDifficultyEasy, RouteSegmentDifficultyModerate, RouteSegmentDifficultyDifficult:
		return true
	}
	return false
}

type RoutSegmentCreationParams struct {
	Name          string                 `form:"name" json:"name"`
	Start         int                    `form:"start" json:"start"`
	End           int                    `form:"end" json:"end"`
	Category      string                 `form:"category" json:"category"`
	Visibility    WorkoutVisibility      `form:"visibility" json:"visibility"`
	Description   string                 `form:"description" json:"description"`
	Difficulty    RouteSegmentDifficulty `form:"difficulty" json:"difficulty"`
	Bidirectional bool                   `form:"bidirectional" json:"bidirectional"`
	Circular      bool                   `form:"circular" json:"circular"`
}

func (rscp *RoutSegmentCreationParams) Filename() string {
	if rscp.Name == "" {
		return "noname.gpx"
	}

	if strings.HasSuffix(rscp.Name, ".gpx") {
		return rscp.Name
	}

	return rscp.Name + ".gpx"
}

type RouteSegment struct {
	Model
	ProfileID   uint64                 `gorm:"not null;index" json:"profile_id"` // Owner of the route segment
	Profile     *Profile               `json:"profile,omitempty"`
	Category    string                 `json:"category"`                                    // Workout type this is intended for
	Visibility  WorkoutVisibility      `gorm:"not null;default:'public'" json:"visibility"` // Public, followers, private
	Description string                 `json:"description"`                                 // Description of the route segment
	Difficulty  RouteSegmentDifficulty `json:"difficulty"`                                  // easy, moderate, difficult

	GeoAddress    *geo.Address `gorm:"serializer:json" json:"geoAddress"` // The address of the workout
	Name          string       `gorm:"not null" json:"name"`              // The name of the workout
	Notes         string       `json:"notes"`                             // The notes associated with the workout, in markdown
	AddressString string       `json:"addressString"`                     // The generic location of the workout
	Filename      string       `json:"filename"`                          // The filename of the file

	Points gogis.LineString `gorm:"type:geometry(LineString,4326)" json:"points"` // The GPS points of the route segment

	Content             []byte               `gorm:"type:bytes" json:"content"`            // The file content
	Checksum            []byte               `gorm:"not null;uniqueIndex" json:"checksum"` // The checksum of the content
	RouteSegmentMatches []*RouteSegmentMatch `json:"routeSegmentMatches"`                  // The matches of the route segment
	Center              MapCenter            `gorm:"serializer:json" json:"center"`        // The center of the workout (in coordinates)

	TotalDistance float64 `json:"totalDistance"` // The total distance of the workout
	MinElevation  float64 `json:"minElevation"`  // The minimum elevation of the workout
	MaxElevation  float64 `json:"maxElevation"`  // The maximum elevation of the workout
	TotalUp       float64 `json:"totalUp"`       // The total distance up of the workout
	TotalDown     float64 `json:"totalDown"`     // The total distance down of the workout
	Bidirectional bool    `json:"bidirectional"` // Whether the route segment is bidirectional
	Circular      bool    `json:"circular"`      // Whether the route segment is circular

	Dirty bool `json:"dirty"` // Whether the route segment should be recalculated

	PublicUUID            uuid.UUID `json:"public_uuid"`
	IsRemote              bool      `json:"is_remote"`
	RemoteIRI             string    `json:"remote_iri,omitempty"`
	RemoteURL             string    `json:"remote_url,omitempty"`
	APStatusID            *uint64   `json:"ap_status_id,omitempty"`
	Subcategory           string    `json:"subcategory"`
	EstimatedDuration     float64   `json:"estimated_duration"`
	Tags                  []string  `json:"tags"`
	CoverImage            []byte    `json:"-"`
	CoverImageContentType string    `json:"cover_image_content_type,omitempty"`
}

func (rs *RouteSegment) HasFile() bool {
	return rs.Filename != "" && rs.Content != nil
}

func NewRouteSegment(notes string, filename string, content []byte) (*RouteSegment, error) {
	filename = filepath.Base(filename)
	name := strings.TrimSuffix(filename, ".gpx")

	h := sha256.New()
	h.Write(content)

	rs := &RouteSegment{
		Name:       name,
		Notes:      notes,
		Visibility: WorkoutVisibilityPublic,
		Dirty:      true,
		PublicUUID: uuid.New(),

		Content:  content,
		Checksum: h.Sum(nil),
		Filename: filename,
	}

	if err := rs.UpdateFromContent(); err != nil {
		return nil, err
	}

	return rs, nil
}

func RouteSegmentFromPoints(workout *Workout, start int, end int) ([]byte, error) {
	validRecords := make([]WorkoutRecord, 0, len(workout.Records))
	for _, p := range workout.Records {
		if p.HasValidCoordinates() {
			validRecords = append(validRecords, p)
		}
	}

	if start < 1 || end > len(validRecords) || start >= end {
		return nil, ErrInvalidData
	}
	points := validRecords[start-1 : end]

	s := gpx.GPXTrackSegment{}

	for _, p := range points {
		gpxPoint := gpx.Point{
			Latitude:  p.Lat(),
			Longitude: p.Lng(),
			Elevation: *gpx.NewNullableFloat64(p.ExtraMetrics.Get("elevation")),
		}

		pt := gpx.GPXPoint{Point: gpxPoint}
		s.AppendPoint(&pt)
	}

	newFile := &gpx.GPX{
		Creator: "Workout Tracker",
		Tracks:  []gpx.GPXTrack{{Segments: []gpx.GPXTrackSegment{s}}},
	}

	content, err := newFile.ToXml(gpx.ToXmlParams{Version: "1.1", Indent: true})
	if err != nil {
		return nil, err
	}

	return content, nil
}

func (rs *RouteSegment) UpdateFromContent() error {
	if WorkoutParser == nil {
		return ErrWorkoutParserMissing
	}

	parsed, err := WorkoutParser(rs.Filename, rs.Content)
	if err != nil {
		return err
	}

	if len(parsed) == 0 || parsed[0] == nil || parsed[0].Data == nil {
		return errors.New("route segment parse returned no data")
	}

	stats := parsed[0].Stats
	if stats == nil {
		stats = &WorkoutStats{}
	}

	rs.TotalDistance = parsed[0].TotalDistance
	rs.MinElevation = stats.MinElevation
	rs.MaxElevation = stats.MaxElevation
	rs.TotalUp = stats.TotalUp
	rs.TotalDown = stats.TotalDown

	records := parsed[0].Records
	pts := make([]gogis.Point, 0, len(records))
	for _, r := range records {
		if r.Point != nil && (r.Point.Lat != 0 || r.Point.Lng != 0) {
			pts = append(pts, *r.Point)
		}
	}
	rs.Points = gogis.LineString{Points: pts}

	// Detect whether the route is circular so matching can wrap around the end of the track.
	if len(rs.Points.Points) > 1 {
		first := rs.Points.Points[0]
		last := rs.Points.Points[len(rs.Points.Points)-1]
		rs.Circular = PointDistance(first, last) <= MaxDeltaMeter
	}

	if rs.PublicUUID == uuid.Nil {
		rs.PublicUUID = uuid.New()
	}

	if rs.EstimatedDuration <= 0 {
		rs.EstimatedDuration = EstimateDurationMinutes(rs, rs.Content)
	}

	return nil
}

type RouteSegmentProfilePoint struct {
	Lat       float64
	Lng       float64
	Elevation float64
	Distance  float64
}

// ExtractElevationProfile parses GPX content into per-point lat/lng/elevation/cumulative distance (meters).
func ExtractElevationProfile(content []byte) []RouteSegmentProfilePoint {
	if len(content) == 0 {
		return nil
	}
	parsed, err := gpx.Parse(bytes.NewReader(content))
	if err != nil || parsed == nil {
		return nil
	}

	var rawPts []gpx.GPXPoint
	for _, tr := range parsed.Tracks {
		for _, seg := range tr.Segments {
			rawPts = append(rawPts, seg.Points...)
		}
	}
	if len(rawPts) == 0 {
		for _, rt := range parsed.Routes {
			rawPts = append(rawPts, rt.Points...)
		}
	}
	if len(rawPts) == 0 {
		return nil
	}

	out := make([]RouteSegmentProfilePoint, 0, len(rawPts))
	cumDist := 0.0
	for i, pt := range rawPts {
		if i > 0 {
			cumDist += PointDistance(
				gogis.Point{Lat: rawPts[i-1].Latitude, Lng: rawPts[i-1].Longitude},
				gogis.Point{Lat: pt.Latitude, Lng: pt.Longitude},
			)
		}
		ele := 0.0
		if pt.Elevation.NotNull() {
			ele = pt.Elevation.Value()
		}
		out = append(out, RouteSegmentProfilePoint{
			Lat:       pt.Latitude,
			Lng:       pt.Longitude,
			Elevation: ele,
			Distance:  math.Round(cumDist*100) / 100,
		})
	}
	return out
}

// EstimateDurationMinutes estimates route segment duration in minutes from GPX timestamps or Naismith's rule.
func EstimateDurationMinutes(rs *RouteSegment, content []byte) float64 {
	if len(content) > 0 {
		if parsed, err := gpx.Parse(bytes.NewReader(content)); err == nil && parsed != nil {
			tb := parsed.TimeBounds()
			if !tb.StartTime.IsZero() && tb.EndTime.After(tb.StartTime) {
				return math.Round(tb.EndTime.Sub(tb.StartTime).Minutes()*10) / 10
			}
		}
	}
	if rs == nil || rs.TotalDistance <= 0 {
		return 0
	}
	speedKmh := 4.5
	switch strings.ToLower(strings.TrimSpace(rs.Category)) {
	case "running":
		speedKmh = 9.0
	case "cycling", "e-biking":
		speedKmh = 18.0
	}
	// Naismith-style climbing penalty: +1 minute per 10m of ascent
	mins := (rs.TotalDistance/1000.0)/speedKmh*60.0 + rs.TotalUp/10.0
	return math.Round(mins*10) / 10
}

func (rs *RouteSegment) Address() string {
	if rs.AddressString != "" && rs.AddressString != UnknownLocation {
		return rs.AddressString
	}

	if rs.GeoAddress != nil {
		return rs.GeoAddress.FormattedAddress
	}

	return ""
}
