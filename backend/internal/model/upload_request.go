package model

import (
	"time"

	"github.com/google/uuid"
)

type UploadRequest struct {
	ID                  uuid.UUID  `json:"id"`
	UserID              uuid.UUID  `json:"user_id"`
	DestinationFolderID *uuid.UUID `json:"destination_folder_id"`
	Title               string     `json:"title"`
	Description         string     `json:"description"`
	Token               string     `json:"-"`
	PasswordHash        *string    `json:"-"`
	ExpiresAt           *time.Time `json:"expires_at,omitempty"`
	MaxUses             *int       `json:"max_uses,omitempty"`
	UseCount            int        `json:"use_count"`
	MaxFileSize         int64      `json:"max_file_size"`
	IsRevoked           bool       `json:"is_revoked"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type UploadRequestPublic struct {
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	RequiresPassword bool       `json:"requires_password"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
	RemainingUses    *int       `json:"remaining_uses,omitempty"`
	MaxFileSize      int64      `json:"max_file_size"`
}
