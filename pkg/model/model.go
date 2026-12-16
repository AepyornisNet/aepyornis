package model

import (
	"errors"
	"time"
)

var ErrUnsuportedDriver = errors.New("unsupported driver")

type Model struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"update_at"`
	ID        uint64    `gorm:"primaryKey" json:"id"`
}
