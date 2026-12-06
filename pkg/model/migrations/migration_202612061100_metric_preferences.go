package migrations

import (
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"gorm.io/gorm"
)

func init() {
	model.RegisterMigration(
		202612061100,
		"backfill store_original_file default to true on existing users and workouts",
		nil,
		postAutoMigrateMetricPreferences,
		nil,
		nil,
	)
}

func postAutoMigrateMetricPreferences(db *gorm.DB) error {
	if db.Migrator().HasTable("users") && db.Migrator().HasColumn(&model.User{}, "store_original_file") {
		if err := db.Exec(`UPDATE users SET store_original_file = TRUE WHERE store_original_file IS NULL`).Error; err != nil {
			return err
		}
	}
	if db.Migrator().HasTable("workouts") && db.Migrator().HasColumn(&model.Workout{}, "store_original_file") {
		if err := db.Exec(`UPDATE workouts SET store_original_file = TRUE WHERE store_original_file IS NULL`).Error; err != nil {
			return err
		}
	}
	return nil
}
