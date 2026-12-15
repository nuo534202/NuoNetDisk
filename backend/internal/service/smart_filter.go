package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/nuonuo/nuonetdisk/internal/model"
	"github.com/nuonuo/nuonetdisk/internal/repository"
)

type SmartFilterService struct {
	repo    *repository.SmartFilterRepository
	tagRepo *repository.TagRepository
}

func NewSmartFilterService(repo *repository.SmartFilterRepository, tagRepo *repository.TagRepository) *SmartFilterService {
	return &SmartFilterService{repo: repo, tagRepo: tagRepo}
}

type SmartFilterInput struct {
	Name              string
	Query             string
	Type              string
	Category          string
	SizeMin           *int64
	SizeMax           *int64
	UpdatedWithinDays *int
	Sort              string
	Order             string
	TagID             *uuid.UUID
}

func (s *SmartFilterService) List(ctx context.Context, userID uuid.UUID) ([]*model.SmartFilter, error) {
	return s.repo.List(ctx, userID)
}

func (s *SmartFilterService) Create(ctx context.Context, userID uuid.UUID, input SmartFilterInput) (*model.SmartFilter, error) {
	filter, err := s.buildFilter(ctx, userID, uuid.Nil, input)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, filter); err != nil {
		return nil, err
	}
	return filter, nil
}

func (s *SmartFilterService) Update(ctx context.Context, userID, filterID uuid.UUID, input SmartFilterInput) (*model.SmartFilter, error) {
	filter, err := s.buildFilter(ctx, userID, filterID, input)
	if err != nil {
		return nil, err
	}
	if err := s.repo.Update(ctx, filter); err != nil {
		return nil, err
	}
	return filter, nil
}

func (s *SmartFilterService) Delete(ctx context.Context, userID, filterID uuid.UUID) error {
	return s.repo.Delete(ctx, userID, filterID)
}

func (s *SmartFilterService) buildFilter(ctx context.Context, userID, filterID uuid.UUID, input SmartFilterInput) (*model.SmartFilter, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 100 {
		return nil, model.ErrInvalidInput
	}
	query := strings.TrimSpace(input.Query)
	if len(query) > 200 {
		return nil, model.ErrInvalidInput
	}
	if input.Type == "" {
		input.Type = "all"
	}
	if input.Type != "all" && input.Type != "file" && input.Type != "folder" {
		return nil, model.ErrInvalidInput
	}
	switch input.Category {
	case "", "image", "video", "audio", "document", "archive", "other":
	default:
		return nil, model.ErrInvalidInput
	}
	if input.SizeMin != nil && *input.SizeMin < 0 {
		return nil, model.ErrInvalidInput
	}
	if input.SizeMax != nil && *input.SizeMax < 0 {
		return nil, model.ErrInvalidInput
	}
	if input.SizeMin != nil && input.SizeMax != nil && *input.SizeMin > *input.SizeMax {
		return nil, model.ErrInvalidInput
	}
	if input.UpdatedWithinDays != nil && (*input.UpdatedWithinDays < 1 || *input.UpdatedWithinDays > 3650) {
		return nil, model.ErrInvalidInput
	}
	if input.Sort == "" {
		input.Sort = "name"
	}
	if input.Sort != "name" && input.Sort != "size" && input.Sort != "created_at" && input.Sort != "updated_at" {
		return nil, model.ErrInvalidInput
	}
	if input.Order == "" {
		input.Order = "asc"
	}
	if input.Order != "asc" && input.Order != "desc" {
		return nil, model.ErrInvalidInput
	}
	if input.TagID != nil {
		if _, err := s.tagRepo.GetByID(ctx, userID, *input.TagID); err != nil {
			return nil, err
		}
	}
	return &model.SmartFilter{
		ID: filterID, UserID: userID, Name: name, Query: query, Type: input.Type,
		Category: input.Category, SizeMin: input.SizeMin, SizeMax: input.SizeMax,
		UpdatedWithinDays: input.UpdatedWithinDays, Sort: input.Sort, Order: input.Order,
		TagID: input.TagID,
	}, nil
}
