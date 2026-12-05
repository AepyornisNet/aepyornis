package model

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	slogGorm "github.com/orandin/slog-gorm"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Threshold at which point queries are logged as slow
const thresholdSlowQueries = 100 * time.Millisecond

var ErrUnsuportedDriver = errors.New("unsupported driver")

type Model struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"update_at"`
	ID        uint64    `gorm:"primaryKey" json:"id"`
}

func Connect(driver, dsn string, debug bool, logger *slog.Logger) (*gorm.DB, error) {
	loggerOptions := []slogGorm.Option{
		slogGorm.WithHandler(logger.With("module", "database").Handler()),
		slogGorm.WithSlowThreshold(thresholdSlowQueries),
	}

	if debug {
		loggerOptions = append(loggerOptions, slogGorm.WithTraceAll())
	}

	gormLogger := slogGorm.New(
		loggerOptions...,
	)

	d, err := dialectorFor(driver, dsn)
	if err != nil {
		return nil, err
	}

	db, err := gorm.Open(d, &gorm.Config{
		Logger:         gormLogger,
		TranslateError: true,
	})
	if err != nil {
		return nil, err
	}

	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS postgis").Error; err != nil {
		return nil, fmt.Errorf("enable postgis extension: %w", err)
	}

	if err := RunMigrations(db, func(db *gorm.DB) error {
		return db.AutoMigrate(
			&Config{},

			&Equipment{}, &Measurement{},

			&User{}, &Profile{}, &UserIdentity{}, &OAuthClient{}, &OAuthAuthorizationCode{}, &AuthSession{}, &FederatedProviderApp{}, &Notification{}, &UserNotificationSettings{}, &UserWebpushSubscription{},

			&Workout{}, &WorkoutStats{}, &WorkoutFile{}, &WorkoutGeoMeta{}, &WorkoutIntervalBest{},
			&WorkoutLap{}, &WorkoutClimb{}, &WorkoutRecord{}, &WorkoutEvent{}, &WorkoutAttachment{},

			&RouteSegment{}, &RouteSegmentMatch{},

			&Follower{}, &APStatusWorkout{}, &APStatusDelivery{}, &APStatus{}, &APStatusLike{},

			&HammerheadConnection{},
		)
	}); err != nil {
		return nil, err
	}

	if err := setUserAPIKeys(db); err != nil {
		return nil, err
	}

	return db, nil
}

func setUserAPIKeys(db *gorm.DB) error {
	users := make([]*User, 0)
	if err := db.Find(&users).Error; err != nil {
		return err
	}

	for _, u := range users {
		if u.APIKey != "" {
			continue
		}

		if err := u.Save(db); err != nil {
			return err
		}
	}

	return nil
}

func dialectorFor(driver, dsn string) (gorm.Dialector, error) {
	switch driver {
	case "postgres", "postgis", "postgresql":
		return postgres.Open(dsn), nil
	default:
		return nil, fmt.Errorf("%w: %s (postgis is the only supported database)", ErrUnsuportedDriver, driver)
	}
}
