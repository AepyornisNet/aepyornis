package activitypub

import (
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

func CategoryToWanderer(aepyCategory string) string {
	switch strings.ToLower(strings.TrimSpace(aepyCategory)) {
	case "running":
		return "Running"
	case "cycling", "e-biking":
		return "Biking"
	case "hiking":
		return "Hiking"
	case "walking":
		return "Walking"
	case "alpine-skiing", "cross-country-skiing":
		return "Skiing"
	case "canoeing", "kayaking":
		return "Paddling"
	case "":
		return "Hiking"
	default:
		s := strings.TrimSpace(aepyCategory)
		return strings.ToUpper(s[:1]) + s[1:]
	}
}

func CategoryFromWanderer(wandererCategory string) string {
	switch strings.ToLower(strings.TrimSpace(wandererCategory)) {
	case "biking", "cycling", "mtb":
		return "cycling"
	case "hiking", "mountaineering", "trekking":
		return "hiking"
	case "running", "trail running":
		return "running"
	case "walking":
		return "walking"
	case "skiing":
		return "alpine-skiing"
	case "paddling", "kayaking":
		return "canoeing"
	default:
		return strings.ToLower(strings.TrimSpace(wandererCategory))
	}
}

func DifficultyFromWanderer(diff string) model.RouteSegmentDifficulty {
	switch strings.ToLower(strings.TrimSpace(diff)) {
	case "easy":
		return model.RouteSegmentDifficultyEasy
	case "moderate", "medium":
		return model.RouteSegmentDifficultyModerate
	case "difficult", "hard", "expert":
		return model.RouteSegmentDifficultyDifficult
	default:
		return ""
	}
}
