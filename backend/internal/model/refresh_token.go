package model

import (
	"time"

	"github.com/google/uuid"
)

type RefreshToken struct {
	SessionID uuid.UUID `json:"-"`
	Device    string    `json:"-"`
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	TokenHash string    `json:"-"`
	ExpiresAt time.Time `json:"expires_at"`
	IsRevoked bool      `json:"is_revoked"`
	CreatedAt time.Time `json:"created_at"`
}

type LoginSession struct {
	ID              uuid.UUID `json:"id"`
	Device          string    `json:"device"`
	CreatedAt       time.Time `json:"created_at"`
	LastRefreshedAt time.Time `json:"last_refreshed_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	IsCurrent       bool      `json:"is_current"`
}
