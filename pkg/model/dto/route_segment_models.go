package dto

import (
	"fmt"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

type CourseRecordInfo struct {
	WorkoutID   uint64  `json:"workout_id"`
	WorkoutName string  `json:"workout_name"`
	ProfileID   uint64  `json:"profile_id"`
	ProfileName string  `json:"profile_name"`
	Duration    int     `json:"duration"`
	Speed       float64 `json:"speed"`
}

type RouteSegmentStatsResponse struct {
	TotalEfforts   int64             `json:"total_efforts"`
	UniqueAthletes int64             `json:"unique_athletes"`
	AvgDuration    float64           `json:"avg_duration"`
	AvgSpeed       float64           `json:"avg_speed"`
	CourseRecord   *CourseRecordInfo `json:"course_record,omitempty"`
}

// RouteSegmentUpdateRequest represents update payload for route segment
type RouteSegmentUpdateRequest struct {
	Name              string                       `json:"name" validate:"required"`
	Notes             string                       `json:"notes"`
	Category          string                       `json:"category"`
	Subcategory       string                       `json:"subcategory"`
	Tags              []string                     `json:"tags"`
	EstimatedDuration *float64                     `json:"estimated_duration"`
	Visibility        model.WorkoutVisibility      `json:"visibility" validate:"omitempty,oneof=public followers private"`
	Description       string                       `json:"description"`
	Difficulty        model.RouteSegmentDifficulty `json:"difficulty" validate:"omitempty,oneof=easy moderate difficult"`
	Bidirectional     bool                         `json:"bidirectional"`
	Circular          bool                         `json:"circular"`
}

// RouteSegmentFromWorkoutRequest represents parameters to create a route segment from a workout
type RouteSegmentFromWorkoutRequest struct {
	Name          string                       `json:"name" validate:"required"`
	Start         int                          `json:"start" validate:"required,min=1"`
	End           int                          `json:"end" validate:"required,gtfield=Start"`
	Category      string                       `json:"category"`
	Subcategory   string                       `json:"subcategory"`
	Tags          []string                     `json:"tags"`
	Visibility    model.WorkoutVisibility      `json:"visibility" validate:"omitempty,oneof=public followers private"`
	Description   string                       `json:"description"`
	Difficulty    model.RouteSegmentDifficulty `json:"difficulty" validate:"omitempty,oneof=easy moderate difficult"`
	Notes         string                       `json:"notes"`
	Bidirectional bool                         `json:"bidirectional"`
	Circular      bool                         `json:"circular"`
}

func (r *RouteSegmentFromWorkoutRequest) Filename() string {
	return r.Name + ".gpx"
}

// RouteSegmentMatchesQuery represents query parameters for route segment matches
type RouteSegmentMatchesQuery struct {
	PaginationParams
	Sort string `query:"sort"`
}

// RouteSegmentResponse represents a route segment in API v2 responses
type RouteSegmentResponse struct {
	ID                uint64                       `json:"id"`
	PublicUUID        string                       `json:"public_uuid,omitempty"`
	ProfileID         uint64                       `json:"profile_id"`
	ProfileName       string                       `json:"profile_name,omitempty"`
	ProfileUsername   string                       `json:"profile_username,omitempty"`
	ProfileHandle     string                       `json:"profile_handle,omitempty"`
	ProfileAvatarURL  string                       `json:"profile_avatar_url,omitempty"`
	Name              string                       `json:"name"`
	Notes             string                       `json:"notes,omitempty"`
	Category          string                       `json:"category,omitempty"`
	Subcategory       string                       `json:"subcategory,omitempty"`
	Tags              []string                     `json:"tags,omitempty"`
	EstimatedDuration float64                      `json:"estimated_duration"`
	Visibility        model.WorkoutVisibility      `json:"visibility"`
	Description       string                       `json:"description,omitempty"`
	Difficulty        model.RouteSegmentDifficulty `json:"difficulty,omitempty"`
	AddressString     string                       `json:"address_string,omitempty"`
	Filename          string                       `json:"filename"`
	TotalDistance     float64                      `json:"total_distance"`
	MinElevation      float64                      `json:"min_elevation"`
	MaxElevation      float64                      `json:"max_elevation"`
	TotalUp           float64                      `json:"total_up"`
	TotalDown         float64                      `json:"total_down"`
	Bidirectional     bool                         `json:"bidirectional"`
	Circular          bool                         `json:"circular"`
	IsRemote          bool                         `json:"is_remote"`
	RemoteIRI         string                       `json:"remote_iri,omitempty"`
	RemoteURL         string                       `json:"remote_url,omitempty"`
	PreviewImageURL   string                       `json:"preview_image_url,omitempty"`
	MatchCount        int                          `json:"match_count"`
	LikeCount         int64                        `json:"like_count"`
	RepliesCount      int64                        `json:"replies_count"`
	HasLiked          bool                         `json:"has_liked"`
	CanEdit           bool                         `json:"can_edit"`
	CanDelete         bool                         `json:"can_delete"`
	CreatedAt         time.Time                    `json:"created_at"`
	UpdatedAt         time.Time                    `json:"updated_at"`
}

// NewRouteSegmentResponse converts a database route segment to API response
func NewRouteSegmentResponse(rs *model.RouteSegment) RouteSegmentResponse {
	matchCount := len(rs.RouteSegmentMatches)

	profileName := ""
	profileUsername := ""
	profileHandle := ""
	profileAvatarURL := ""
	if rs.Profile != nil {
		profileName = rs.Profile.DisplayName
		profileUsername = rs.Profile.Username
		profileAvatarURL = rs.Profile.EffectiveAvatarURL()
		if rs.Profile.Domain != nil && strings.TrimSpace(*rs.Profile.Domain) != "" {
			profileHandle = "@" + rs.Profile.Username + "@" + strings.TrimSpace(*rs.Profile.Domain)
		} else if rs.Profile.Username != "" {
			profileHandle = "@" + rs.Profile.Username
		}
	}

	previewURL := ""
	if len(rs.CoverImage) > 0 || rs.CoverImageContentType != "" {
		previewURL = fmt.Sprintf("/api/v2/route-segments/%d/preview", rs.ID)
		if !rs.UpdatedAt.IsZero() {
			previewURL += fmt.Sprintf("?v=%d", rs.UpdatedAt.UTC().Unix())
		}
	}

	visibility := rs.Visibility
	if visibility == "" {
		visibility = model.WorkoutVisibilityPublic
	}

	return RouteSegmentResponse{
		ID:                rs.ID,
		PublicUUID:        rs.PublicUUID.String(),
		ProfileID:         rs.ProfileID,
		ProfileName:       profileName,
		ProfileUsername:   profileUsername,
		ProfileHandle:     profileHandle,
		ProfileAvatarURL:  profileAvatarURL,
		Name:              rs.Name,
		Notes:             rs.Notes,
		Category:          rs.Category,
		Subcategory:       rs.Subcategory,
		Tags:              rs.Tags,
		EstimatedDuration: rs.EstimatedDuration,
		Visibility:        visibility,
		Description:       rs.Description,
		Difficulty:        rs.Difficulty,
		AddressString:     rs.Address(),
		Filename:          rs.Filename,
		TotalDistance:     rs.TotalDistance,
		MinElevation:      rs.MinElevation,
		MaxElevation:      rs.MaxElevation,
		TotalUp:           rs.TotalUp,
		TotalDown:         rs.TotalDown,
		Bidirectional:     rs.Bidirectional,
		Circular:          rs.Circular,
		IsRemote:          rs.IsRemote,
		RemoteIRI:         rs.RemoteIRI,
		RemoteURL:         rs.RemoteURL,
		PreviewImageURL:   previewURL,
		MatchCount:        matchCount,
		CreatedAt:         rs.CreatedAt,
		UpdatedAt:         rs.UpdatedAt,
	}
}

// NewRouteSegmentsResponse converts database route segments to API responses
func NewRouteSegmentsResponse(rss []*model.RouteSegment) []RouteSegmentResponse {
	results := make([]RouteSegmentResponse, len(rss))
	for i, rs := range rss {
		results[i] = NewRouteSegmentResponse(rs)
	}
	return results
}

// MapPoint represents a GPS point on a route segment
type MapPoint struct {
	Lat           float64 `json:"lat"`
	Lng           float64 `json:"lng"`
	Elevation     float64 `json:"elevation,omitempty"`
	TotalDistance float64 `json:"total_distance,omitempty"`
}

// RouteSegmentMatch represents a match of a route segment in a workout
type RouteSegmentMatch struct {
	ID           uint64    `json:"id"`
	WorkoutID    uint64    `json:"workout_id"`
	WorkoutName  string    `json:"workout_name"`
	WorkoutDate  time.Time `json:"workout_date"`
	UserID       uint64    `json:"user_id,omitempty"`
	UserName     string    `json:"user_name,omitempty"`
	ProfileID    uint64    `json:"profile_id,omitempty"`
	ProfileName  string    `json:"profile_name,omitempty"`
	Distance     float64   `json:"distance"`
	Duration     int       `json:"duration"`
	AverageSpeed float64   `json:"average_speed"`
}

// RouteSegmentDetailResponse represents a detailed route segment with map data and matches
type RouteSegmentDetailResponse struct {
	RouteSegmentResponse
	Points  []MapPoint                 `json:"points"`
	Matches []RouteSegmentMatch        `json:"matches"`
	Stats   *RouteSegmentStatsResponse `json:"stats,omitempty"`
	Center  struct {
		Lat float64 `json:"lat"`
		Lng float64 `json:"lng"`
	} `json:"center"`
	AddressString *string `json:"address_string"`
}

type RouteSegmentsDetailResponse []*RouteSegmentResponse

// NewRouteSegmentDetailResponse converts a database route segment to detailed API response
func NewRouteSegmentDetailResponse(rs *model.RouteSegment) RouteSegmentDetailResponse {
	var addressString *string
	if addr := rs.Address(); addr != "" && addr != model.UnknownLocation {
		addressString = &addr
	}

	response := RouteSegmentDetailResponse{
		RouteSegmentResponse: NewRouteSegmentResponse(rs),
		AddressString:        addressString,
	}

	// Convert points with elevation & cumulative distance when GPX content is available.
	if profilePts := model.ExtractElevationProfile(rs.Content); len(profilePts) > 0 {
		response.Points = make([]MapPoint, len(profilePts))
		for i, p := range profilePts {
			response.Points[i] = MapPoint{
				Lat:           p.Lat,
				Lng:           p.Lng,
				Elevation:     p.Elevation,
				TotalDistance: p.Distance,
			}
		}
	} else {
		response.Points = make([]MapPoint, len(rs.Points.Points))
		for i, p := range rs.Points.Points {
			response.Points[i] = MapPoint{
				Lat: p.Lat,
				Lng: p.Lng,
			}
		}
	}

	// Set center
	response.Center.Lat = rs.Center.Lat
	response.Center.Lng = rs.Center.Lng

	// Convert matches
	response.Matches = make([]RouteSegmentMatch, len(rs.RouteSegmentMatches))
	for i, m := range rs.RouteSegmentMatches {
		response.Matches[i] = NewRouteSegmentMatchResponse(m)
	}

	return response
}

func NewRouteSegmentMatchResponse(m *model.RouteSegmentMatch) RouteSegmentMatch {
	if m == nil {
		return RouteSegmentMatch{}
	}

	var userID uint64
	var profileID uint64
	userName := ""
	profileName := ""
	workoutName := ""
	var workoutDate time.Time

	if m.Workout != nil {
		workoutName = m.Workout.Name
		workoutDate = m.Workout.GetDate()
		if m.Workout.Profile != nil {
			profileID = m.Workout.Profile.ID
			profileName = m.Workout.Profile.DisplayName
			if m.Workout.Profile.UserID != nil {
				userID = *m.Workout.Profile.UserID
			}
			userName = m.Workout.Profile.DisplayName
		}
	}

	return RouteSegmentMatch{
		ID:           m.ID,
		WorkoutID:    m.WorkoutID,
		WorkoutName:  workoutName,
		WorkoutDate:  workoutDate,
		UserID:       userID,
		UserName:     userName,
		ProfileID:    profileID,
		ProfileName:  profileName,
		Distance:     m.Distance,
		Duration:     int(m.Duration.Seconds()),
		AverageSpeed: m.AverageSpeed(),
	}
}
