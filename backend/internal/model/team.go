package model

import (
	"time"

	"github.com/google/uuid"
)

type TeamRole string

const (
	TeamRoleOwner  TeamRole = "owner"
	TeamRoleEditor TeamRole = "editor"
	TeamRoleViewer TeamRole = "viewer"
)

func (role TeamRole) AtLeast(required TeamRole) bool {
	rank := map[TeamRole]int{TeamRoleViewer: 1, TeamRoleEditor: 2, TeamRoleOwner: 3}
	return rank[role] >= rank[required]
}

type TeamSpace struct {
	ID           uuid.UUID  `json:"id"`
	OwnerUserID  uuid.UUID  `json:"owner_user_id"`
	Name         string     `json:"name"`
	Description  string     `json:"description"`
	RootFolderID *uuid.UUID `json:"root_folder_id"`
	IsDeleted    bool       `json:"is_deleted"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type TeamMembership struct {
	SpaceID   uuid.UUID
	UserID    uuid.UUID
	Role      TeamRole
	CreatedAt time.Time
	UpdatedAt time.Time
}

type TeamFolderPermission struct {
	FolderID  uuid.UUID
	UserID    uuid.UUID
	Role      TeamRole
	CreatedAt time.Time
	UpdatedAt time.Time
}

type TeamFolderNode struct {
	ID                 uuid.UUID
	Name               string
	ParentFolderID     *uuid.UUID
	InheritPermissions bool
}

type TeamMember struct {
	UserID      uuid.UUID `json:"user_id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Role        TeamRole  `json:"role"`
	IsOwner     bool      `json:"is_owner"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
