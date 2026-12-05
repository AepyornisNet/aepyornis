package migrations

import (
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"gorm.io/gorm"
)

func init() {
	model.RegisterMigration(
		202612051200,
		"rework auth: allow optional email/password on users and add partial unique email index",
		preAutoMigrateReworkAuth,
		postAutoMigrateReworkAuth,
		nil,
		nil,
	)
}

func preAutoMigrateReworkAuth(db *gorm.DB) error {
	if !db.Migrator().HasTable("users") {
		return nil
	}

	if db.Dialector.Name() == "postgres" {
		if err := db.Exec(`DROP INDEX IF EXISTS idx_users_email`).Error; err != nil {
			return err
		}
		if err := db.Exec(`ALTER TABLE users ALTER COLUMN email DROP NOT NULL`).Error; err != nil {
			return err
		}
		if err := db.Exec(`ALTER TABLE users ALTER COLUMN password DROP NOT NULL`).Error; err != nil {
			return err
		}
	} else {
		if err := db.Exec(`DROP INDEX IF EXISTS idx_users_email`).Error; err != nil {
			return err
		}
	}

	return nil
}

func postAutoMigrateReworkAuth(db *gorm.DB) error {
	if !db.Migrator().HasTable("users") {
		return nil
	}

	return db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_nonempty ON users (email) WHERE email IS NOT NULL AND email <> ''`).Error
}
