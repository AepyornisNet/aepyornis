package migrations

import (
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"gorm.io/gorm"
)

func init() {
	model.RegisterMigration(
		202612061230,
		"add spatial and filter indexes to route_segments",
		nil,
		postAutoMigrateRouteSegmentsIndexes,
		nil,
		nil,
	)
}

func postAutoMigrateRouteSegmentsIndexes(db *gorm.DB) error {
	if !db.Migrator().HasTable("route_segments") {
		return nil
	}

	if db.Name() == "postgres" {
		if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_route_segments_points_gist ON route_segments USING GIST (points)`).Error; err != nil {
			return err
		}
	}

	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_route_segments_visibility ON route_segments (visibility)`,
		`CREATE INDEX IF NOT EXISTS idx_route_segments_category ON route_segments (category)`,
		`CREATE INDEX IF NOT EXISTS idx_route_segments_difficulty ON route_segments (difficulty)`,
		`CREATE INDEX IF NOT EXISTS idx_route_segments_total_distance ON route_segments (total_distance)`,
		`CREATE INDEX IF NOT EXISTS idx_route_segments_total_up ON route_segments (total_up)`,
	}

	for _, stmt := range indexes {
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}

	return nil
}
