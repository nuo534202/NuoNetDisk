package model

import (
	"time"

	"github.com/google/uuid"
)

type DriveShortcut struct {
	ID           uuid.UUID  `json:"id"`
	ResourceType string     `json:"resource_type"`
	Name         string     `json:"name"`
	ParentID     *uuid.UUID `json:"-"`
	Location     string     `json:"location"`
	RecordedAt   time.Time  `json:"recorded_at"`
}

type DriveActivity struct {
	ID           string     `json:"id"`
	UserID       uuid.UUID  `json:"-"`
	Action       string     `json:"action"`
	ResourceType string     `json:"resource_type"`
	ResourceID   *uuid.UUID `json:"resource_id,omitempty"`
	ResourceName string     `json:"resource_name,omitempty"`
	OwnerEmail   string     `json:"owner_email,omitempty"`
	ViaShare     bool       `json:"via_share"`
	RecordedAt   time.Time  `json:"recorded_at"`
}
