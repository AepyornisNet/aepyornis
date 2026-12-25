package model

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"time"

	"github.com/invopop/ctxi18n"
	"github.com/invopop/ctxi18n/i18n"
	"golang.org/x/crypto/bcrypt"
)

const (
	PasswordMinimumLength = 8
	PasswordMaximumLength = 64

	alnumCharset = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

var (
	ErrPasswordInvalidLength = errors.New("password has invalid length")
	ErrEmailInvalid          = errors.New("email is not valid")
	ErrNoUser                = errors.New("no user attached")
)

type UserSecrets struct {
	Email    string `gorm:"type:varchar" json:"email"` // The user's email (optional for federated accounts)
	Password string `gorm:"type:varchar(128)"`         // The user's password as bcrypt hash (optional for federated accounts)
	Salt     string `gorm:"type:varchar(16);not null"` // The salt used to hash the user's password
	APIKey   string `gorm:"type:varchar(32)"`          // The user's API key
}

type UserData struct {
	Model
	LastVersion string `gorm:"last_version" json:"lastVersion"` // Which version of the app the user has last seen and acknowledged

	PreferredUnits UserPreferredUnits `gorm:"serializer:json" json:"preferredUnits"` // The user's preferred units

	Language                 string            `json:"language"`                   // The user's preferred language
	Theme                    string            `json:"theme"`                      // The user's preferred color scheme
	MapStyle                 string            `json:"map_style"`                  // The user's preferred default map style
	TotalsShow               WorkoutType       `json:"totals_show"`                // What workout type of totals to show
	TZ                       string            `json:"timezone"`                   // The user's preferred timezone
	AutoImportDirectory      string            `json:"auto_import_directory"`      // The user's preferred directory for auto-import
	DefaultWorkoutVisibility WorkoutVisibility `json:"default_workout_visibility"` // Default visibility for newly created workouts
	StoreOriginalFile        bool              `gorm:"default:true" json:"store_original_file"`
	DefaultMetricPreferences MetricPreferences `gorm:"type:jsonb" json:"default_metric_preferences"`
	PreferFullDate           bool              `json:"prefer_full_date"` // Whether to show full dates in the workout details
	APIActive                bool              `json:"api_active"`       // Whether the user's API key is active

	ActivityPub               bool   `json:"activity_pub"`                // Whether the user has enabled ActivityPub federation
	ManuallyApprovesFollowers bool   `json:"manually_approves_followers"` // Whether follow requests require manual approval
	Bio                       string `json:"bio"`                         // User's public ActivityPub bio/summary
	Active                    bool   `json:"active"`                      // Whether the user is active
	Admin                     bool   `json:"admin"`                       // Whether the user is an admin
}

type User struct {
	context context.Context

	UserData
	UserSecrets `swaggerignore:"true"`

	Measurements []Measurement `gorm:"constraint:OnDelete:CASCADE" json:"-"` // The user's measurements

	Profile Profile `gorm:"constraint:OnDelete:CASCADE" json:"profile"` // The user's profile settings

	NotificationSettings  []UserNotificationSettings `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Notifications         []Notification             `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	HammerheadConnections []HammerheadConnection     `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Identities            []UserIdentity             `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	AuthSessions          []AuthSession              `gorm:"constraint:OnDelete:CASCADE" json:"-"`

	anonymous bool // Whether we have an actual user or not
}

func (u *User) GetContext() context.Context {
	return u.context
}

func (u *User) SetContext(ctx context.Context) {
	u.context = ctx
}

func (u *User) I18n(message string, vars ...any) string {
	return u.GetTranslator().T(message, vars...)
}

func (u *User) GetTranslator() *i18n.Locale {
	return ctxi18n.Locale(u.context)
}

func AnonymousUser() *User {
	return &User{anonymous: true}
}

func (u *User) ActivityPubEnabled() bool {
	if u == nil {
		return false
	}

	return u.Active && u.ActivityPub
}

func (u *User) IsAnonymous() bool {
	if u == nil {
		return true
	}

	return u.anonymous
}

func (u *User) ShowFullDate() bool {
	if u == nil {
		return false
	}

	return u.PreferFullDate
}

func (u *User) Timezone() *time.Location {
	if u == nil || u.TZ == "" {
		return time.UTC
	}

	loc, err := time.LoadLocation(u.TZ)
	if err != nil {
		return time.UTC
	}

	return loc
}

// MeasurementSnapshot holds the latest known biometric values for a user at a given date.
type MeasurementSnapshot struct {
	Weight           float64
	Height           float64
	FTP              float64
	RestingHeartRate float64
	MaxHeartRate     float64
}

func (s MeasurementSnapshot) WeightOrDefault() float64 {
	if s.Weight <= 0 {
		return 70
	}
	return s.Weight
}

func (s MeasurementSnapshot) HeightOrDefault() float64 {
	if s.Height <= 0 {
		return 165
	}
	return s.Height
}

func (s MeasurementSnapshot) FTPOrDefault() float64 {
	if s.FTP <= 0 {
		return 200
	}
	return s.FTP
}

func (s MeasurementSnapshot) RestingHeartRateOrDefault() float64 {
	if s.RestingHeartRate <= 0 {
		return 60
	}
	return s.RestingHeartRate
}

func (s MeasurementSnapshot) MaxHeartRateOrDefault(birthdate *Date, at time.Time) float64 {
	if s.MaxHeartRate > 0 {
		return s.MaxHeartRate
	}
	if birthdate == nil || birthdate.IsZero() {
		return 200
	}
	return calculateMaxHeartRate(birthdate.Time(), at)
}

// PrepareForSave ensures generated fields (API key, salt) are populated and validates the user.
func (u *User) PrepareForSave() error {
	u.GenerateAPIKey(false)
	u.GenerateSalt()

	return u.IsValid()
}

// DefaultNotificationSettings returns the default notification settings for a newly created user.
func (u *User) DefaultNotificationSettings() *UserNotificationSettings {
	return &UserNotificationSettings{
		UserID:        u.ID,
		Method:        "database",
		FollowRequest: true,
		WorkoutLike:   true,
		WorkoutReply:  true,
	}
}

func (u *User) IsActive() bool {
	if u == nil {
		return false
	}

	return u.Active
}

func (u *User) ValidLogin(password string) bool {
	if !u.IsActive() || u.Password == "" || u.Email == "" {
		return false
	}

	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(u.AddSalt(password))) == nil
}

func (u *User) AddSalt(password string) string {
	return u.Salt + password
}

func (u *User) IsValid() error {
	if u.Email != "" {
		if _, err := mail.ParseAddress(u.Email); err != nil {
			return ErrEmailInvalid
		}
	}

	return nil
}

func (u *User) SetPassword(password string) error {
	if len(password) < PasswordMinimumLength || len(password) > PasswordMaximumLength {
		return ErrPasswordInvalidLength
	}

	u.GenerateSalt()

	cryptedPassword, err := bcrypt.GenerateFromPassword([]byte(u.AddSalt(password)), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	u.Password = string(cryptedPassword)

	return nil
}

func cryptoRandAlnum(length int) string {
	const charsetLen = byte(len(alnumCharset))
	// Reject values >= maxUnbiased so modulo has zero bias.
	const maxUnbiased = 256 - (256 % len(alnumCharset))

	out := make([]byte, 0, length)
	buf := make([]byte, length*2)
	for len(out) < length {
		if _, err := rand.Read(buf); err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		for _, b := range buf {
			if int(b) >= maxUnbiased {
				continue
			}
			out = append(out, alnumCharset[b%charsetLen])
			if len(out) == length {
				break
			}
		}
	}
	return string(out)
}

func (u *User) GenerateAPIKey(force bool) {
	if !force && u.APIKey != "" {
		return
	}

	u.APIKey = cryptoRandAlnum(32)
}

func (u *User) GenerateSalt() {
	if u.Salt != "" {
		return
	}

	u.Salt = cryptoRandAlnum(8)
}

func (u *User) ResetDefaults() {
	u.Language = DefaultProfileLanguage
	u.Theme = DefaultProfileTheme
	u.MapStyle = DefaultProfileMapStyle
	u.TotalsShow = WorkoutTypeRunning
	u.PreferredUnits.SpeedRaw = "km/h"
	u.PreferredUnits.DistanceRaw = "km"
	u.PreferredUnits.ElevationRaw = "m"
	u.PreferredUnits.WeightRaw = "kg"
	u.PreferredUnits.HeightRaw = "cm"
	u.DefaultWorkoutVisibility = WorkoutVisibilityFollowers
	u.StoreOriginalFile = true
	u.DefaultMetricPreferences = DefaultMetricPreferences()
	u.ManuallyApprovesFollowers = true
	u.Profile.ManuallyApprovesFollowers = true
}

func (u *User) EffectiveDefaultMetricPreferences() MetricPreferences {
	if u == nil {
		return DefaultMetricPreferences()
	}
	return u.DefaultMetricPreferences.Normalize()
}

func (u *User) EffectiveDefaultWorkoutVisibility() WorkoutVisibility {
	if u == nil || !u.DefaultWorkoutVisibility.IsValid() {
		return WorkoutVisibilityFollowers
	}

	return u.DefaultWorkoutVisibility
}

func (u *User) CanImportFromDirectory() (bool, error) {
	if u == nil {
		return false, nil
	}

	if u.AutoImportDirectory == "" {
		return false, nil
	}

	info, err := os.Stat(u.AutoImportDirectory)
	if err != nil {
		return false, err
	}

	if !info.IsDir() {
		return false, fmt.Errorf("%v is not a directory", u.AutoImportDirectory)
	}

	return true, nil
}

func calculateMaxHeartRate(birthdate time.Time, at time.Time) float64 {
	age := at.Year() - birthdate.Year()
	if at.Month() < birthdate.Month() || (at.Month() == birthdate.Month() && at.Day() < birthdate.Day()) {
		age--
	}

	if age < 0 {
		age = 0
	}

	maxHR := 220 - age
	if maxHR <= 0 {
		return 200
	}

	return float64(maxHR)
}

type UserPreferredUnits struct {
	SpeedRaw     string `form:"speed" json:"speed"`         // The user's preferred speed unit
	DistanceRaw  string `form:"distance" json:"distance"`   // The user's preferred distance unit
	ElevationRaw string `form:"elevation" json:"elevation"` // The user's preferred elevation unit
	WeightRaw    string `form:"weight" json:"weight"`       // The user's preferred weight unit
	HeightRaw    string `form:"height" json:"height"`       // The user's preferred height unit
}

func (u UserPreferredUnits) Tempo() string {
	return "min/" + u.Distance()
}

func (u UserPreferredUnits) HeartRate() string {
	return "bpm"
}

func (u UserPreferredUnits) Height() string {
	switch u.HeightRaw {
	case "in":
		return "in"
	default:
		return "cm"
	}
}

func (u UserPreferredUnits) Temperature() string {
	return "°C"
}

func (u UserPreferredUnits) Cadence() string {
	return "spm"
}

func (u UserPreferredUnits) Elevation() string {
	switch u.ElevationRaw {
	case "ft":
		return "ft"
	default:
		return "m"
	}
}

func (u UserPreferredUnits) Weight() string {
	switch u.WeightRaw {
	case "lbs":
		return "lbs"
	default:
		return "kg"
	}
}

func (u UserPreferredUnits) Distance() string {
	switch u.DistanceRaw {
	case "mi":
		return "mi"
	default:
		return "km"
	}
}

func (u UserPreferredUnits) Speed() string {
	switch u.SpeedRaw {
	case "mph":
		return "mph"
	default:
		return "km/h"
	}
}
