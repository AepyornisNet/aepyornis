package dto

import (
	"fmt"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

type FollowRequestResponse struct {
	ID          uint64    `json:"id"`
	ProfileID   uint64    `json:"profile_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	Handle      string    `json:"handle"`
	ActorIRI    string    `json:"actor_iri"`
	AvatarURL   string    `json:"avatar_url"`
	IsExternal  bool      `json:"is_external"`
	CreatedAt   time.Time `json:"created_at"`
}

func NewFollowRequestResponse(f model.Follower, actorIRI string) FollowRequestResponse {
	resp := FollowRequestResponse{
		ID:        f.ID,
		ProfileID: f.ProfileID,
		ActorIRI:  actorIRI,
		CreatedAt: f.CreatedAt,
	}
	if f.Profile != nil {
		resp.ProfileID = f.Profile.ID
		resp.Username = f.Profile.Username
		resp.DisplayName = strings.TrimSpace(f.Profile.DisplayName)
		if resp.DisplayName == "" {
			resp.DisplayName = f.Profile.Username
		}
		resp.IsExternal = !f.Profile.Local || (f.Profile.Domain != nil && strings.TrimSpace(*f.Profile.Domain) != "")
		if f.Profile.Domain != nil && strings.TrimSpace(*f.Profile.Domain) != "" {
			resp.Handle = fmt.Sprintf("@%s@%s", f.Profile.Username, strings.TrimSpace(*f.Profile.Domain))
		} else {
			resp.Handle = f.Profile.Username
		}
		if f.Profile.AvatarRemoteURL != nil {
			resp.AvatarURL = *f.Profile.AvatarRemoteURL
		}
		if resp.ActorIRI == "" {
			resp.ActorIRI = f.Profile.ActorURL()
		}
	}
	return resp
}
