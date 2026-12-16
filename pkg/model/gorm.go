package model

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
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
	db, err := openGorm(driver, dsn, debug, logger)
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB from gorm: %w", err)
	}

	if err := dbpkg.RunMigrationsSQL(context.Background(), sqlDB, logger); err != nil {
		return nil, err
	}

	if err := setUserAPIKeys(db); err != nil {
		return nil, err
	}

	return db, nil
}

// ConnectExisting opens GORM against a database that has already been migrated by pkg/db.Connect.
func ConnectExisting(driver, dsn string, debug bool, logger *slog.Logger) (*gorm.DB, error) {
	db, err := openGorm(driver, dsn, debug, logger)
	if err != nil {
		return nil, err
	}

	if err := setUserAPIKeys(db); err != nil {
		return nil, err
	}

	return db, nil
}

func openGorm(driver, dsn string, debug bool, logger *slog.Logger) (*gorm.DB, error) {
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

	return gorm.Open(d, &gorm.Config{
		Logger:         gormLogger,
		TranslateError: true,
	})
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

		u.GenerateAPIKey(false)
		if err := db.Model(u).Update("api_key", u.APIKey).Error; err != nil {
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
