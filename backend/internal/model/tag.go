package model

import (
	"time"

	"github.com/google/uuid"
)

type Tag struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"-"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SmartFilter struct {
	ID                uuid.UUID  `json:"id"`
	UserID            uuid.UUID  `json:"-"`
	Name              string     `json:"name"`
	Query             string     `json:"q"`
	Type              string     `json:"type"`
	Category          string     `json:"category"`
	SizeMin           *int64     `json:"size_min"`
	SizeMax           *int64     `json:"size_max"`
	UpdatedWithinDays *int       `json:"updated_within_days"`
	Sort              string     `json:"sort"`
	Order             string     `json:"order"`
	TagID             *uuid.UUID `json:"tag_id"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}
