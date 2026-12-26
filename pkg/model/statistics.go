package model

import "errors"

const postgresDialect = "postgres"

var ErrAnonymousUser = errors.New("no statistics available for anonymous user")

type StatConfig struct {
	Since       string `query:"since"`
	Per         string `query:"per"`
	WorkoutType string `query:"workout_type"`
}

func (sc *StatConfig) GetTruncUnit() string {
	switch sc.Per {
	case "day", "week", "month", "year":
		return sc.Per
	default:
		return "month"
	}
}

func (sc *StatConfig) GetBucketString(sqlDialect string) string {
	switch sqlDialect {
	case postgresDialect:
		switch sc.Per {
		case "year":
			return "YYYY"
		case "week":
			return "YYYY-WW"
		case "day":
			return "YYYY-MM-DD"
		default:
			return "YYYY-MM"
		}
	default:
		switch sc.Per {
		case "year":
			return "%Y"
		case "week":
			return "%Y-%W"
		case "day":
			return "%Y-%m-%d"
		default:
			return "%Y-%m"
		}
	}
}

func (sc *StatConfig) GetSince() string {
	s := sc.Since
	if s == "" {
		s = "1 year"
	}

	return s
}
