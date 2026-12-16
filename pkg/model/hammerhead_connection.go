package model

import "time"

type HammerheadConnection struct {
	Model
	UserID           uint64    `json:"user_id"`
	User             User      `json:"-"`
	HammerheadUserID string    `json:"hammerhead_user_id"`
	AccessToken      string    `json:"-"`
	RefreshToken     string    `json:"-"`
	Scope            string    `json:"-"`
	ExpiresAt        time.Time `json:"-"`
}

func (c *HammerheadConnection) AccessTokenExpired() bool {
	if c == nil {
		return true
	}

	return time.Now().After(c.ExpiresAt)
}
