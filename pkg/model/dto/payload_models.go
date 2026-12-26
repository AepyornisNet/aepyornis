package dto

import (
	"errors"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/geocoder"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/templatehelpers"
)

const htmlDateFormat = "2006-01-02T15:04"

type ManualWorkout struct {
	Name              *string                  `form:"name" json:"name"`
	Date              *string                  `form:"date" json:"date"`
	Timezone          *string                  `form:"timezone" json:"timezone"`
	Visibility        *model.WorkoutVisibility `form:"visibility" json:"visibility"`
	Location          *string                  `form:"location" json:"location"`
	DurationHours     *int                     `form:"duration_hours" json:"duration_hours"`
	DurationMinutes   *int                     `form:"duration_minutes" json:"duration_minutes"`
	DurationSeconds   *int                     `form:"duration_seconds" json:"duration_seconds"`
	Distance          *float64                 `form:"distance" json:"distance"`
	Repetitions       *int                     `form:"repetitions" json:"repetitions"`
	Weight            *float64                 `form:"weight" json:"weight"`
	Notes             *string                  `form:"notes" json:"notes"`
	Type              *model.WorkoutType       `form:"type" json:"type"`
	CustomType        *string                  `form:"custom_type" json:"custom_type"`
	EquipmentIDs      []uint64                 `form:"equipment_ids" json:"equipment_ids"`
	StoreOriginalFile *bool                    `form:"store_original_file" json:"store_original_file"`
	MetricPreferences model.MetricPreferences  `form:"metric_preferences" json:"metric_preferences"`
	PurgeDisabledData *bool                    `form:"purge_disabled_data" json:"purge_disabled_data"`

	Units *model.UserPreferredUnits `json:"-" form:"-"`
}

func (m *ManualWorkout) ToDate() *time.Time {
	if m.Date == nil {
		return nil
	}

	d, err := time.Parse(htmlDateFormat, *m.Date)
	if err != nil {
		return nil
	}

	if m.Timezone == nil {
		return &d
	}

	tzLoc, err := time.LoadLocation(*m.Timezone)
	if err == nil {
		d = d.In(tzLoc)
	}

	_, zoneOffset := d.Zone()
	d = d.Add(-time.Duration(zoneOffset) * time.Second)

	if d.IsDST() {
		d = d.Add(1 * time.Hour)
	}

	return &d
}

func (m *ManualWorkout) ToWeight() *float64 {
	if m.Weight == nil || *m.Weight == 0 {
		return nil
	}

	unit := "kg"
	if m.Units != nil {
		unit = m.Units.Weight()
	}

	d := templatehelpers.WeightToDatabase(*m.Weight, unit)
	return &d
}

func (m *ManualWorkout) ToDistance() *float64 {
	if m.Distance == nil || *m.Distance == 0 {
		return nil
	}

	unit := "km"
	if m.Units != nil {
		unit = m.Units.Distance()
	}

	d := templatehelpers.DistanceToDatabase(*m.Distance, unit)
	return &d
}

func (m *ManualWorkout) ToDuration() *time.Duration {
	var totalDuration time.Duration

	if m.DurationHours != nil {
		totalDuration += time.Duration(*m.DurationHours) * time.Hour
	}

	if m.DurationMinutes != nil {
		totalDuration += time.Duration(*m.DurationMinutes) * time.Minute
	}

	if m.DurationSeconds != nil {
		totalDuration += time.Duration(*m.DurationSeconds) * time.Second
	}

	if totalDuration == 0 {
		return nil
	}

	return &totalDuration
}

func (m *ManualWorkout) Update(w *model.Workout) error {
	if w.Data == nil {
		w.Data = &model.WorkoutGeoMeta{}
	}

	if m.Visibility != nil && !m.Visibility.IsValid() {
		return errors.New("invalid workout visibility")
	}

	dDate := m.ToDate()

	setIfNotNil(&w.Name, m.Name)
	setIfNotNil(&w.Notes, m.Notes)
	setIfNotNil(&w.Date, dDate)
	setIfNotNil(&w.Visibility, m.Visibility)
	setIfNotNil(&w.Type, m.Type)
	setIfNotNil(&w.CustomType, m.CustomType)

	if m.Location != nil {
		if *m.Location == "" || *m.Location == model.UnknownLocation {
			w.Data.AddressString = ""
			if w.Data.Center.IsZero() {
				w.Data.Address = nil
			}
		} else {
			w.Data.AddressString = *m.Location
			if !w.HasAddress() {
				a, err := geocoder.Find(*m.Location)
				if err != nil {
					w.Data.Address = nil
				} else {
					w.Data.Address = a
				}
			}
		}
	}

	setIfNotNil(&w.TotalDistance, m.ToDistance())
	setIfNotNil(&w.TotalDuration, m.ToDuration())
	setIfNotNil(&w.TotalRepetitions, m.Repetitions)
	setIfNotNil(&w.TotalWeight, m.ToWeight())
	setIfNotNil(&w.StoreOriginalFile, m.StoreOriginalFile)
	if len(m.MetricPreferences) > 0 {
		w.MetricPreferences = m.MetricPreferences.Normalize()
	}

	w.UpdateExtraMetrics()

	return nil
}

type Measurement struct {
	Date       string  `form:"date" json:"date"`
	Steps      float64 `form:"steps" json:"steps"`
	WeightUnit string  `form:"weight_unit" json:"weight_unit"`
	HeightUnit string  `form:"height_unit" json:"height_unit"`

	Weight           float64 `form:"weight" json:"weight"`
	Height           float64 `form:"height" json:"height"`
	FTP              float64 `form:"ftp" json:"ftp"`
	RestingHeartRate float64 `form:"resting_heart_rate" json:"resting_heart_rate"`
	MaxHeartRate     float64 `form:"max_heart_rate" json:"max_heart_rate"`

	Units *model.UserPreferredUnits `json:"-" form:"-"`
}

func (m *Measurement) Time() time.Time {
	if m.Date == "" {
		return time.Now()
	}

	d, err := time.Parse("2006-01-02", m.Date)
	if err != nil {
		return time.Now()
	}

	return d
}

func (m *Measurement) ToSteps() *float64 {
	if m.Steps == 0 {
		return nil
	}

	d := m.Steps
	return &d
}

func (m *Measurement) ToFTP() *float64 {
	if m.FTP == 0 {
		return nil
	}

	d := m.FTP
	return &d
}

func (m *Measurement) ToRestingHeartRate() *float64 {
	if m.RestingHeartRate == 0 {
		return nil
	}

	d := m.RestingHeartRate
	return &d
}

func (m *Measurement) ToMaxHeartRate() *float64 {
	if m.MaxHeartRate == 0 {
		return nil
	}

	d := m.MaxHeartRate
	return &d
}

func (m *Measurement) ToHeight() *float64 {
	if m.Height == 0 {
		return nil
	}

	if m.HeightUnit == "" {
		if m.Units != nil {
			m.HeightUnit = m.Units.Height()
		} else {
			m.HeightUnit = "cm"
		}
	}

	d := templatehelpers.HeightToDatabase(m.Height, m.HeightUnit)
	return &d
}

func (m *Measurement) ToWeight() *float64 {
	if m.Weight == 0 {
		return nil
	}

	if m.WeightUnit == "" {
		if m.Units != nil {
			m.WeightUnit = m.Units.Weight()
		} else {
			m.WeightUnit = "kg"
		}
	}

	d := templatehelpers.WeightToDatabase(m.Weight, m.WeightUnit)
	return &d
}

func (m *Measurement) Update(measurement *model.Measurement) {
	setIfNotNil(&measurement.Weight, m.ToWeight())
	setIfNotNil(&measurement.Height, m.ToHeight())
	setIfNotNil(&measurement.Steps, m.ToSteps())
	setIfNotNil(&measurement.FTP, m.ToFTP())
	setIfNotNil(&measurement.RestingHeartRate, m.ToRestingHeartRate())
	setIfNotNil(&measurement.MaxHeartRate, m.ToMaxHeartRate())
}

func setIfNotNil[T any](dst *T, src *T) {
	if src == nil {
		return
	}

	*dst = *src
}

type SigninRequest struct {
	Email    string `json:"email" form:"email" validate:"required"`
	Password string `json:"password" form:"password" validate:"required"`
}

type RegisterRequest struct {
	Email    string `json:"email" form:"email" validate:"required,email"`
	Username string `json:"username,omitempty" form:"username" validate:"required,min=1"`
	Password string `json:"password" form:"password" validate:"required,min=8,max=64"`
	Name     string `json:"name" form:"name"`
	Language string `json:"language,omitempty" form:"language"`
}

type AdminUserUpdateData struct {
	Name        string `json:"name" validate:"required"`
	Email       string `json:"email" validate:"omitempty,email"`
	Username    string `json:"username,omitempty"`
	Admin       bool   `json:"admin"`
	Active      bool   `json:"active"`
	ActivityPub *bool  `json:"activity_pub,omitempty"`
	Password    string `json:"password,omitempty"`
}

type AdminUserCreateData struct {
	Username string `json:"username" validate:"required"`
	Name     string `json:"name"`
	Email    string `json:"email" validate:"omitempty,email"`
	Password string `json:"password" validate:"omitempty,min=8,max=64"`
	Admin    bool   `json:"admin"`
	Active   bool   `json:"active"`
}

type ProfileUpdateData struct {
	Name                     string                   `json:"name" validate:"required"`
	Birthdate                *string                  `json:"birthdate"`
	PreferredUnits           model.UserPreferredUnits `json:"preferred_units"`
	Language                 string                   `json:"language"`
	Theme                    string                   `json:"theme"`
	MapStyle                 string                   `json:"map_style"`
	TotalsShow               string                   `json:"totals_show"`
	Timezone                 string                   `json:"timezone"`
	AutoImportDirectory      string                   `json:"auto_import_directory"`
	DefaultWorkoutVisibility model.WorkoutVisibility  `json:"default_workout_visibility" validate:"omitempty,oneof=public followers"`
	StoreOriginalFile        *bool                    `json:"store_original_file"`
	DefaultMetricPreferences model.MetricPreferences  `json:"default_metric_preferences"`
	APIActive                bool                     `json:"api_active"`
	PreferFullDate           bool                     `json:"prefer_full_date"`
}

type ProfileChangePasswordData struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=8,max=64"`
}

type UserNotificationSettingsData struct {
	MethodSettings string `json:"method_settings"`

	FollowRequest bool `json:"follow_request"`
	WorkoutLike   bool `json:"workout_like"`
	WorkoutReply  bool `json:"workout_reply"`
}

type CalendarQueryParams struct {
	Start    *string `query:"start"`
	End      *string `query:"end"`
	TimeZone *string `query:"timeZone"`
}

type MarkNotificationsAsReadRequest struct {
	IDs []uint64 `json:"ids"`
}

type WebpushSubscriptionRequest struct {
	Endpoint string `json:"endpoint" validate:"required"`
	Keys     struct {
		Auth   string `json:"auth" validate:"required"`
		P256dh string `json:"p256dh" validate:"required"`
	} `json:"keys"`
	UserAgent string `json:"user_agent"`
}

type WebpushUnsubscribeRequest struct {
	Endpoint string `json:"endpoint" query:"endpoint"`
}

type LikeByObjectRequest struct {
	ObjectID string `json:"object_id" form:"object_id" query:"object_id" validate:"required"`
}

type WorkoutReplyCreateRequest struct {
	Content string `json:"content" validate:"required,min=1"`
}

type WorkoutBreakdownRequest struct {
	Count float64 `query:"count" validate:"omitempty,gt=0"`
	Mode  string  `query:"mode" validate:"omitempty,oneof=auto laps unit"`
}

type WorkoutRangeStatsRequest struct {
	StartIndex *int `query:"start_index" validate:"omitempty,gte=0"`
	EndIndex   *int `query:"end_index" validate:"omitempty,gte=0"`
}

type RecentWorkoutsRequest struct {
	Limit  int    `query:"limit" validate:"omitempty,gte=1,lte=100"`
	Offset int    `query:"offset" validate:"omitempty,gte=0"`
	Handle string `query:"handle"`
	Scope  string `query:"scope" validate:"omitempty,oneof=following global"`
}

type WorkoutsDownloadZipRequest struct {
	IDs []uint64 `json:"ids" query:"ids" form:"ids" validate:"required,min=1"`
}

type BulkAddEquipmentRequest struct {
	WorkoutIDs   []uint64 `json:"workout_ids" validate:"required,min=1"`
	EquipmentIDs []uint64 `json:"equipment_ids" validate:"required,min=1"`
}

type ProfileSearchRequest struct {
	Query string `query:"q"`
	PaginationParams
}

type TotalsRequest struct {
	Handle string `query:"handle"`
	Start  string `query:"start"`
	End    string `query:"end"`
}

type RecordsRequest struct {
	Handle string `query:"handle"`
	Start  string `query:"start"`
	End    string `query:"end"`
}

type RecordsRankingRequest struct {
	Handle      string `query:"handle"`
	WorkoutType string `query:"workout_type" validate:"required"`
	Label       string `query:"label" validate:"required"`
	Start       string `query:"start"`
	End         string `query:"end"`
	PaginationParams
}

type ClimbRecordsRankingRequest struct {
	Handle      string `query:"handle"`
	WorkoutType string `query:"workout_type" validate:"required"`
	Start       string `query:"start"`
	End         string `query:"end"`
	PaginationParams
}

type UserHandleRequest struct {
	Handle string `query:"handle" form:"handle" json:"handle"`
}

type DateRangeRequest struct {
	Start string `query:"start"`
	End   string `query:"end"`
}

type HeatmapCoordinatesRequest struct {
	CellSize *float64 `query:"cell_size" validate:"omitempty,gte=0.0001,lte=0.1"`
	MinLat   *float64 `query:"min_lat" validate:"omitempty,gte=-90,lte=90"`
	MinLng   *float64 `query:"min_lng" validate:"omitempty,gte=-180,lte=180"`
	MaxLat   *float64 `query:"max_lat" validate:"omitempty,gte=-90,lte=90"`
	MaxLng   *float64 `query:"max_lng" validate:"omitempty,gte=-180,lte=180"`
}

type StatisticsRequest struct {
	Since       string `query:"since"`
	Per         string `query:"per" validate:"omitempty,oneof=day week month year"`
	WorkoutType string `query:"workout_type"`
}

type HammerheadCallbackRequest struct {
	Error string `query:"error"`
	State string `query:"state"`
	Code  string `query:"code"`
}

type HammerheadWebhookPayload struct {
	ActivityID string `json:"activityId" validate:"required"`
	UserID     string `json:"userId" validate:"required"`
}

type WebFingerRequest struct {
	Resource string   `query:"resource" validate:"required"`
	Rel      []string `query:"rel"`
}

type ActivityPubPageQuery struct {
	Page int `query:"page" validate:"omitempty,min=1"`
}
